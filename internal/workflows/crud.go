package workflows

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/functions"
	"github.com/Sivan757/toolbay/internal/sandboxjs"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/secretbox"
)

// Service manages SQLite-backed durable workflows (CRUD, step journal replay, zero-RAM sleep/event resume).
type Service struct {
	app            core.App
	box            *secretbox.Box
	engine         *sandboxjs.Engine
	pool           *sandboxjs.Pool
	enabled        bool
	runtimeProfile string
	maxPerTool     int
	maxConcurrent  int
	maxTimeout     time.Duration
	maxMemoryMB    int
	maxScriptBytes int
	tickInterval   time.Duration
	access         functions.AccessChecker
	data           functions.DataAccessor
	connections    functions.ConnectionResolver
	emitEvent      func(toolID, slug, eventName string, data map[string]any)
	httpTransport  http.RoundTripper

	workerMu sync.Mutex
	cancel   context.CancelFunc
	wg       sync.WaitGroup

	runMu      sync.Mutex
	activeRuns map[string]struct{}
	clockFunc  func() time.Time
}

// NewService constructs a durable Workflows service with profile-aware safe defaults.
func NewService(app core.App, opts ServiceOptions) *Service {
	box, err := secretbox.New(opts.Secret)
	if err != nil {
		panic(fmt.Sprintf("workflows secretbox init: %v", err))
	}
	profile := functions.NormalizeRuntimeProfile(opts.RuntimeProfile)

	defPerTool := 5
	defConc := 2
	defTimeout := 30
	defMem := 32
	defScript := 32 * 1024
	if profile == "intranet" {
		defPerTool = 20
		defConc = 4
		defTimeout = 60
		defMem = 64
		defScript = 64 * 1024
	}

	maxPerTool := opts.MaxPerTool
	if maxPerTool <= 0 {
		maxPerTool = defPerTool
	}
	maxConc := opts.MaxConcurrent
	if maxConc <= 0 {
		maxConc = defConc
	}
	if maxConc > 16 {
		maxConc = 16
	}
	maxTimeoutSec := opts.MaxTimeoutSeconds
	if maxTimeoutSec < 5 {
		maxTimeoutSec = defTimeout
	}
	if maxTimeoutSec > 120 {
		maxTimeoutSec = 120
	}
	maxMem := opts.MaxMemoryMB
	if maxMem < 16 {
		maxMem = defMem
	}
	if maxMem > 256 {
		maxMem = 256
	}
	maxScript := opts.MaxScriptBytes
	if maxScript <= 0 {
		maxScript = defScript
	}
	tick := opts.TickInterval
	if tick <= 0 {
		tick = DefaultTickInterval
	}

	return &Service{
		app:            app,
		box:            box,
		engine:         sandboxjs.NewEngine(),
		pool:           sandboxjs.NewBackgroundPool(maxConc),
		enabled:        opts.Enabled,
		runtimeProfile: profile,
		maxPerTool:     maxPerTool,
		maxConcurrent:  maxConc,
		maxTimeout:     time.Duration(maxTimeoutSec) * time.Second,
		maxMemoryMB:    maxMem,
		maxScriptBytes: maxScript,
		tickInterval:   tick,
		access:         opts.Access,
		data:           opts.Data,
		connections:    opts.Connections,
		emitEvent:      opts.EventEmitter,
		httpTransport:  opts.HTTPTransport,
		activeRuns:     make(map[string]struct{}),
		clockFunc:      func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) now() time.Time {
	if s != nil && s.clockFunc != nil {
		return s.clockFunc().UTC()
	}
	return time.Now().UTC()
}

// Capabilities exposes active workflow quotas and policy limits.
func (s *Service) Capabilities() WorkflowCapabilitiesDTO {
	return WorkflowCapabilitiesDTO{
		Enabled:           s.enabled,
		RuntimeProfile:    s.runtimeProfile,
		MaxPerTool:        s.maxPerTool,
		MaxConcurrent:     s.maxConcurrent,
		MaxTimeoutSeconds: int(s.maxTimeout / time.Second),
		MaxMemoryMB:       s.maxMemoryMB,
		MaxScriptBytes:    s.maxScriptBytes,
		MaxStepsPerRun:    MaxStepsPerRun,
		MaxSleepDays:      MaxSleepDays,
	}
}

func (s *Service) requireToolView(slug string, actor *auth.Actor) (*core.Record, bool, error) {
	if actor == nil || s.access == nil {
		return nil, false, ErrForbidden
	}
	toolRec, err := s.access.FindToolRecord(slug)
	if err != nil || toolRec == nil {
		return nil, false, ErrNotFound
	}
	if !s.access.CanViewTool(actor, toolRec) {
		return nil, false, ErrForbidden
	}
	return toolRec, canManageByProfile(s.access, s.runtimeProfile, actor, toolRec), nil
}

func (s *Service) requireToolManage(slug string, actor *auth.Actor) (*core.Record, error) {
	if actor == nil || s.access == nil {
		return nil, ErrForbidden
	}
	toolRec, err := s.access.FindToolRecord(slug)
	if err != nil || toolRec == nil {
		return nil, ErrNotFound
	}
	if !canManageByProfile(s.access, s.runtimeProfile, actor, toolRec) {
		return nil, fmt.Errorf("%w: 当前环境（%s）需要工作空间管理员或平台管理员权限才可管理工作流", ErrForbidden, s.runtimeProfile)
	}
	return toolRec, nil
}

// ListWorkflows lists all durable workflows belonging to slug.
func (s *Service) ListWorkflows(slug string, actor *auth.Actor) ([]WorkflowDTO, bool, error) {
	toolRec, canManage, err := s.requireToolView(slug, actor)
	if err != nil {
		return nil, false, err
	}
	recs, err := s.app.FindRecordsByFilter(
		schema.ColWorkflows,
		"tool_id = {:tid}",
		"+name",
		200,
		0,
		dbx.Params{"tid": toolRec.Id},
	)
	if err != nil {
		return nil, false, err
	}
	out := make([]WorkflowDTO, 0, len(recs))
	for _, r := range recs {
		out = append(out, workflowRecordToDTO(r))
	}
	return out, canManage, nil
}

// GetWorkflow fetches one workflow definition by ID or name.
func (s *Service) GetWorkflow(slug, idOrName string, actor *auth.Actor) (*WorkflowDTO, error) {
	toolRec, _, err := s.requireToolView(slug, actor)
	if err != nil {
		return nil, err
	}
	rec, err := s.findWorkflowRecord(toolRec.Id, idOrName)
	if err != nil {
		return nil, err
	}
	dto := workflowRecordToDTO(rec)
	return &dto, nil
}

// CreateWorkflow validates and creates a new durable workflow definition.
func (s *Service) CreateWorkflow(slug string, in CreateWorkflowInput, actor *auth.Actor) (*WorkflowDTO, error) {
	if !s.enabled {
		return nil, fmt.Errorf("%w: 持久化工作流运行时已禁用", ErrForbidden)
	}
	toolRec, err := s.requireToolManage(slug, actor)
	if err != nil {
		return nil, err
	}
	count, err := s.app.CountRecords(schema.ColWorkflows, dbx.HashExp{"tool_id": toolRec.Id})
	if err != nil {
		return nil, err
	}
	if int(count) >= s.maxPerTool {
		return nil, fmt.Errorf("%w: 每个微应用最多创建 %d 个工作流", ErrQuotaExceeded, s.maxPerTool)
	}

	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 120 {
		return nil, fmt.Errorf("%w: workflow name must be 1-120 characters", ErrValidation)
	}
	desc := strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(desc) > 500 {
		return nil, fmt.Errorf("%w: workflow description cannot exceed 500 characters", ErrValidation)
	}
	if err := s.validateScript(in.Script); err != nil {
		return nil, err
	}
	allowedHosts, err := normalizeWorkflowAllowedHosts(in.AllowedHosts)
	if err != nil {
		return nil, err
	}
	if err := s.checkNameConflict(toolRec.Id, "", name); err != nil {
		return nil, err
	}
	secretsMap, secretKeys, err := normalizeWorkflowSecrets(in.Secrets)
	if err != nil {
		return nil, err
	}
	secretsEnc := ""
	if len(secretsMap) > 0 {
		secretsEnc, err = s.box.EncryptJSON(secretsMap)
		if err != nil {
			return nil, fmt.Errorf("encrypt workflow secrets: %w", err)
		}
	}

	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	col, err := s.app.FindCollectionByNameOrId(schema.ColWorkflows)
	if err != nil {
		return nil, err
	}
	rec := core.NewRecord(col)
	rec.Set("tool_id", toolRec.Id)
	rec.Set("tool_slug", toolRec.GetString("slug"))
	rec.Set("workspace_id", toolRec.GetString("workspace_id"))
	rec.Set("name", name)
	rec.Set("description", desc)
	rec.Set("enabled", enabled)
	rec.Set("script", in.Script)
	rec.Set("script_sha256", sha256Hex(in.Script))
	rec.Set("allowed_hosts", allowedHosts)
	rec.Set("secrets_enc", secretsEnc)
	rec.Set("secrets_preview", secretKeys)
	rec.Set("timeout_seconds", s.clampTimeoutSeconds(in.TimeoutSeconds))
	rec.Set("memory_limit_mb", s.clampMemoryMB(in.MemoryLimitMB))
	rec.Set("max_http_requests", clampMaxHTTP(in.MaxHTTPRequests))
	label := actorLabel(actor)
	rec.Set("created_by", label)
	rec.Set("updated_by", label)

	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	dto := workflowRecordToDTO(rec)
	return &dto, nil
}

// UpdateWorkflow partially updates an existing workflow definition.
func (s *Service) UpdateWorkflow(slug, idOrName string, in UpdateWorkflowInput, actor *auth.Actor) (*WorkflowDTO, error) {
	toolRec, err := s.requireToolManage(slug, actor)
	if err != nil {
		return nil, err
	}
	rec, err := s.findWorkflowRecord(toolRec.Id, idOrName)
	if err != nil {
		return nil, err
	}
	cur := workflowRecordToDTO(rec)

	name := cur.Name
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == "" || utf8.RuneCountInString(name) > 120 {
			return nil, fmt.Errorf("%w: workflow name must be 1-120 characters", ErrValidation)
		}
	}
	desc := cur.Description
	if in.Description != nil {
		desc = strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(desc) > 500 {
			return nil, fmt.Errorf("%w: workflow description cannot exceed 500 characters", ErrValidation)
		}
	}
	script := cur.Script
	if in.Script != nil {
		if err := s.validateScript(*in.Script); err != nil {
			return nil, err
		}
		script = *in.Script
	}
	allowedHosts := cur.AllowedHosts
	if in.AllowedHosts != nil {
		allowedHosts, err = normalizeWorkflowAllowedHosts(*in.AllowedHosts)
		if err != nil {
			return nil, err
		}
	}
	if err := s.checkNameConflict(toolRec.Id, rec.Id, name); err != nil {
		return nil, err
	}

	if in.Secrets != nil || len(in.DeleteSecrets) > 0 {
		existingSecrets, decErr := s.decryptSecrets(rec)
		if decErr != nil {
			existingSecrets = map[string]string{}
		}
		for _, delKey := range in.DeleteSecrets {
			delete(existingSecrets, strings.TrimSpace(delKey))
		}
		for k, v := range in.Secrets {
			ck := strings.TrimSpace(k)
			if ck == "" {
				continue
			}
			if v == "" {
				delete(existingSecrets, ck)
			} else {
				existingSecrets[ck] = v
			}
		}
		merged, keys, sErr := normalizeWorkflowSecrets(existingSecrets)
		if sErr != nil {
			return nil, sErr
		}
		enc := ""
		if len(merged) > 0 {
			enc, err = s.box.EncryptJSON(merged)
			if err != nil {
				return nil, fmt.Errorf("encrypt workflow secrets: %w", err)
			}
		}
		rec.Set("secrets_enc", enc)
		rec.Set("secrets_preview", keys)
	}

	if in.Enabled != nil {
		rec.Set("enabled", *in.Enabled)
	}
	if in.TimeoutSeconds != nil {
		rec.Set("timeout_seconds", s.clampTimeoutSeconds(*in.TimeoutSeconds))
	}
	if in.MemoryLimitMB != nil {
		rec.Set("memory_limit_mb", s.clampMemoryMB(*in.MemoryLimitMB))
	}
	if in.MaxHTTPRequests != nil {
		rec.Set("max_http_requests", clampMaxHTTP(*in.MaxHTTPRequests))
	}

	rec.Set("tool_slug", toolRec.GetString("slug"))
	rec.Set("name", name)
	rec.Set("description", desc)
	rec.Set("script", script)
	rec.Set("script_sha256", sha256Hex(script))
	rec.Set("allowed_hosts", allowedHosts)
	rec.Set("updated_by", actorLabel(actor))

	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	dto := workflowRecordToDTO(rec)
	return &dto, nil
}

// DeleteWorkflow removes a workflow along with all of its runs and step journals.
func (s *Service) DeleteWorkflow(slug, idOrName string, actor *auth.Actor) error {
	toolRec, err := s.requireToolManage(slug, actor)
	if err != nil {
		return err
	}
	rec, err := s.findWorkflowRecord(toolRec.Id, idOrName)
	if err != nil {
		return err
	}
	s.deleteRunsForWorkflow(rec.Id)
	return s.app.Delete(rec)
}

// DeleteToolWorkflows cascade-deletes all workflows, runs, and step journals for toolID.
func (s *Service) DeleteToolWorkflows(toolID string) {
	if s == nil || s.app == nil || strings.TrimSpace(toolID) == "" {
		return
	}
	runs, err := s.app.FindRecordsByFilter(schema.ColWorkflowRuns, "tool_id = {:tid}", "", 5000, 0, dbx.Params{"tid": toolID})
	if err == nil {
		for _, run := range runs {
			_, _ = s.app.DB().NewQuery(
				fmt.Sprintf("DELETE FROM %s WHERE run_id = {:rid}", schema.ColWorkflowSteps),
			).Bind(dbx.Params{"rid": run.Id}).Execute()
		}
	}
	_, _ = s.app.DB().NewQuery(
		fmt.Sprintf("DELETE FROM %s WHERE tool_id = {:tid}", schema.ColWorkflowRuns),
	).Bind(dbx.Params{"tid": toolID}).Execute()
	_, _ = s.app.DB().NewQuery(
		fmt.Sprintf("DELETE FROM %s WHERE tool_id = {:tid}", schema.ColWorkflows),
	).Bind(dbx.Params{"tid": toolID}).Execute()
}

func (s *Service) deleteRunsForWorkflow(workflowID string) {
	runs, err := s.app.FindRecordsByFilter(schema.ColWorkflowRuns, "workflow_id = {:wid}", "", 5000, 0, dbx.Params{"wid": workflowID})
	if err == nil {
		for _, run := range runs {
			_, _ = s.app.DB().NewQuery(
				fmt.Sprintf("DELETE FROM %s WHERE run_id = {:rid}", schema.ColWorkflowSteps),
			).Bind(dbx.Params{"rid": run.Id}).Execute()
		}
	}
	_, _ = s.app.DB().NewQuery(
		fmt.Sprintf("DELETE FROM %s WHERE workflow_id = {:wid}", schema.ColWorkflowRuns),
	).Bind(dbx.Params{"wid": workflowID}).Execute()
}

// ListRuns returns recent runs for one workflow.
func (s *Service) ListRuns(slug, idOrName string, limit int, actor *auth.Actor) ([]WorkflowRunDTO, error) {
	toolRec, _, err := s.requireToolView(slug, actor)
	if err != nil {
		return nil, err
	}
	wfRec, err := s.findWorkflowRecord(toolRec.Id, idOrName)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 30
	}
	if limit > 200 {
		limit = 200
	}
	recs, err := s.app.FindRecordsByFilter(
		schema.ColWorkflowRuns,
		"workflow_id = {:wid}",
		"-created",
		limit,
		0,
		dbx.Params{"wid": wfRec.Id},
	)
	if err != nil {
		return nil, err
	}
	out := make([]WorkflowRunDTO, 0, len(recs))
	for _, r := range recs {
		out = append(out, workflowRunRecordToDTO(r))
	}
	return out, nil
}

// GetRunWithSteps returns a run DTO and its full durable step journal.
func (s *Service) GetRunWithSteps(slug, wfIDOrName, runID string, actor *auth.Actor) (*WorkflowRunDTO, []WorkflowStepDTO, error) {
	toolRec, _, err := s.requireToolView(slug, actor)
	if err != nil {
		return nil, nil, err
	}
	wfRec, err := s.findWorkflowRecord(toolRec.Id, wfIDOrName)
	if err != nil {
		return nil, nil, err
	}
	runRec, err := s.app.FindRecordById(schema.ColWorkflowRuns, strings.TrimSpace(runID))
	if err != nil || runRec == nil || runRec.GetString("workflow_id") != wfRec.Id {
		return nil, nil, ErrNotFound
	}
	stepRecs, err := s.app.FindRecordsByFilter(
		schema.ColWorkflowSteps,
		"run_id = {:rid}",
		"+created",
		200,
		0,
		dbx.Params{"rid": runRec.Id},
	)
	if err != nil {
		return nil, nil, err
	}
	steps := make([]WorkflowStepDTO, 0, len(stepRecs))
	for _, sr := range stepRecs {
		steps = append(steps, workflowStepRecordToDTO(sr))
	}
	runDTO := workflowRunRecordToDTO(runRec)
	return &runDTO, steps, nil
}

// CancelRun marks an active/sleeping/waiting workflow run as cancelled.
func (s *Service) CancelRun(slug, wfIDOrName, runID string, actor *auth.Actor) (*WorkflowRunDTO, error) {
	toolRec, err := s.requireToolManage(slug, actor)
	if err != nil {
		return nil, err
	}
	wfRec, err := s.findWorkflowRecord(toolRec.Id, wfIDOrName)
	if err != nil {
		return nil, err
	}
	runRec, err := s.app.FindRecordById(schema.ColWorkflowRuns, strings.TrimSpace(runID))
	if err != nil || runRec == nil || runRec.GetString("workflow_id") != wfRec.Id {
		return nil, ErrNotFound
	}
	st := runRec.GetString("status")
	if st == RunStatusSucceeded || st == RunStatusFailed || st == RunStatusCancelled {
		dto := workflowRunRecordToDTO(runRec)
		return &dto, nil
	}
	nowStr := s.now().Format(time.RFC3339)
	runRec.Set("status", RunStatusCancelled)
	runRec.Set("wake_at", "")
	runRec.Set("waiting_event_key", "")
	runRec.Set("event_timeout_at", "")
	runRec.Set("completed_at", nowStr)
	if err := s.app.Save(runRec); err != nil {
		return nil, err
	}
	wfRec.Set("last_status", RunStatusCancelled)
	_ = s.app.Save(wfRec)
	dto := workflowRunRecordToDTO(runRec)
	return &dto, nil
}

func (s *Service) findWorkflowRecord(toolID, idOrName string) (*core.Record, error) {
	key := strings.TrimSpace(idOrName)
	if key == "" {
		return nil, ErrNotFound
	}
	if rec, err := s.app.FindRecordById(schema.ColWorkflows, key); err == nil && rec != nil && rec.GetString("tool_id") == toolID {
		return rec, nil
	}
	recs, err := s.app.FindRecordsByFilter(schema.ColWorkflows, "tool_id = {:tid}", "", 200, 0, dbx.Params{"tid": toolID})
	if err != nil {
		return nil, err
	}
	for _, r := range recs {
		if strings.EqualFold(strings.TrimSpace(r.GetString("name")), key) {
			return r, nil
		}
	}
	return nil, fmt.Errorf("%w: workflow %q not found", ErrNotFound, key)
}

func (s *Service) checkNameConflict(toolID, excludeID, name string) error {
	recs, err := s.app.FindRecordsByFilter(schema.ColWorkflows, "tool_id = {:tid}", "", 200, 0, dbx.Params{"tid": toolID})
	if err != nil {
		return err
	}
	for _, r := range recs {
		if r.Id == excludeID {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(r.GetString("name")), name) {
			return fmt.Errorf("%w: 工作流名称 %q 在当前应用中已存在", ErrConflict, name)
		}
	}
	return nil
}

func (s *Service) decryptSecrets(rec *core.Record) (map[string]string, error) {
	enc := strings.TrimSpace(rec.GetString("secrets_enc"))
	if enc == "" {
		return map[string]string{}, nil
	}
	var raw map[string]any
	if err := s.box.DecryptJSON(enc, &raw); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		if str, ok := v.(string); ok {
			out[k] = str
		}
	}
	return out, nil
}

func (s *Service) validateScript(script string) error {
	if strings.TrimSpace(script) == "" {
		return fmt.Errorf("%w: 脚本内容不能为空", ErrValidation)
	}
	if len(script) > s.maxScriptBytes {
		return fmt.Errorf("%w: 脚本大小不能超过 %d 字节", ErrValidation, s.maxScriptBytes)
	}
	return nil
}

func (s *Service) clampTimeoutSeconds(v int) int {
	maxSec := int(s.maxTimeout / time.Second)
	if v <= 0 {
		return maxSec
	}
	if v < 5 {
		return 5
	}
	if v > maxSec {
		return maxSec
	}
	return v
}

func (s *Service) clampMemoryMB(v int) int {
	if v <= 0 {
		if s.maxMemoryMB < 32 {
			return s.maxMemoryMB
		}
		return 32
	}
	if v < 16 {
		return 16
	}
	if v > s.maxMemoryMB {
		return s.maxMemoryMB
	}
	return v
}

func clampMaxHTTP(v int) int {
	if v <= 0 {
		return DefaultHTTPRequests
	}
	if v > MaxHTTPRequestsCap {
		return MaxHTTPRequestsCap
	}
	return v
}

func normalizeWorkflowAllowedHosts(raw []string) ([]string, error) {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		h := strings.ToLower(strings.TrimSpace(item))
		if h == "" {
			continue
		}
		if strings.Contains(h, "://") {
			u, err := url.Parse(h)
			if err != nil || u.Hostname() == "" {
				return nil, fmt.Errorf("%w: invalid allowed_hosts entry %q", ErrValidation, item)
			}
			h = strings.ToLower(u.Hostname())
		} else {
			h = strings.TrimRight(h, "/")
			if strings.ContainsAny(h, "/?#\\ \t") {
				return nil, fmt.Errorf("%w: allowed_hosts entry %q must be a bare hostname", ErrValidation, item)
			}
			if u, err := url.Parse("https://" + h); err == nil && u.Hostname() != "" {
				h = strings.ToLower(u.Hostname())
			}
		}
		h = strings.TrimRight(h, ".")
		if h == "" || strings.Contains(h, "*") {
			return nil, fmt.Errorf("%w: allowed_hosts entry %q cannot use wildcards", ErrValidation, item)
		}
		if _, dup := seen[h]; dup {
			continue
		}
		seen[h] = struct{}{}
		out = append(out, h)
	}
	if len(out) > MaxAllowedHosts {
		return nil, fmt.Errorf("%w: allowed_hosts cannot exceed %d entries", ErrValidation, MaxAllowedHosts)
	}
	sort.Strings(out)
	return out, nil
}

func normalizeWorkflowSecrets(in map[string]string) (map[string]string, []string, error) {
	out := make(map[string]string, len(in))
	for k, v := range in {
		ck := strings.TrimSpace(k)
		if ck == "" || v == "" {
			continue
		}
		if len(ck) > 80 {
			return nil, nil, fmt.Errorf("%w: secret name %q exceeds 80 chars", ErrValidation, ck)
		}
		if len(v) > 2048 {
			return nil, nil, fmt.Errorf("%w: secret %q exceeds 2048 chars", ErrValidation, ck)
		}
		out[ck] = v
	}
	if len(out) > MaxSecretsPerWorkflow {
		return nil, nil, fmt.Errorf("%w: 每个工作流最多配置 %d 个密钥", ErrValidation, MaxSecretsPerWorkflow)
	}
	keys := make([]string, 0, len(out))
	for k := range out {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return out, keys, nil
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func actorLabel(actor *auth.Actor) string {
	if actor == nil {
		return "system"
	}
	if s := strings.TrimSpace(actor.Name); s != "" {
		return s
	}
	if s := strings.TrimSpace(actor.Email); s != "" {
		return s
	}
	return actor.ID
}

func workflowRecordToDTO(r *core.Record) WorkflowDTO {
	var hosts []string
	_ = r.UnmarshalJSONField("allowed_hosts", &hosts)
	if hosts == nil {
		hosts = []string{}
	}
	var preview []string
	_ = r.UnmarshalJSONField("secrets_preview", &preview)
	if preview == nil {
		preview = []string{}
	}
	return WorkflowDTO{
		ID:              r.Id,
		ToolID:          r.GetString("tool_id"),
		ToolSlug:        r.GetString("tool_slug"),
		WorkspaceID:     r.GetString("workspace_id"),
		Name:            r.GetString("name"),
		Description:     r.GetString("description"),
		Enabled:         r.GetBool("enabled"),
		Script:          r.GetString("script"),
		ScriptSHA256:    r.GetString("script_sha256"),
		AllowedHosts:    hosts,
		SecretsPreview:  preview,
		TimeoutSeconds:  r.GetInt("timeout_seconds"),
		MemoryLimitMB:   r.GetInt("memory_limit_mb"),
		MaxHTTPRequests: r.GetInt("max_http_requests"),
		CreatedBy:       r.GetString("created_by"),
		UpdatedBy:       r.GetString("updated_by"),
		LastRunAt:       r.GetString("last_run_at"),
		LastStatus:      r.GetString("last_status"),
		LastError:       r.GetString("last_error"),
		Created:         r.GetDateTime("created").String(),
		Updated:         r.GetDateTime("updated").String(),
	}
}

func workflowRunRecordToDTO(r *core.Record) WorkflowRunDTO {
	var inputJSON, outputJSON any
	if raw := r.GetString("input_json"); raw != "" && raw != "null" {
		_ = json.Unmarshal([]byte(raw), &inputJSON)
	}
	if raw := r.GetString("output_json"); raw != "" && raw != "null" {
		_ = json.Unmarshal([]byte(raw), &outputJSON)
	}
	return WorkflowRunDTO{
		ID:              r.Id,
		WorkflowID:      r.GetString("workflow_id"),
		WorkflowName:    r.GetString("workflow_name"),
		ToolID:          r.GetString("tool_id"),
		ToolSlug:        r.GetString("tool_slug"),
		Status:          r.GetString("status"),
		InputJSON:       inputJSON,
		OutputJSON:      outputJSON,
		Error:           r.GetString("error"),
		WakeAt:          r.GetString("wake_at"),
		WaitingEventKey: r.GetString("waiting_event_key"),
		EventTimeoutAt:  r.GetString("event_timeout_at"),
		TriggeredBy:     r.GetString("triggered_by"),
		StepsCompleted:  r.GetInt("steps_completed"),
		StartedAt:       r.GetString("started_at"),
		CompletedAt:     r.GetString("completed_at"),
		Created:         r.GetDateTime("created").String(),
		Updated:         r.GetDateTime("updated").String(),
	}
}

func workflowStepRecordToDTO(r *core.Record) WorkflowStepDTO {
	var outputJSON any
	if raw := r.GetString("output_json"); raw != "" && raw != "null" {
		_ = json.Unmarshal([]byte(raw), &outputJSON)
	}
	return WorkflowStepDTO{
		ID:         r.Id,
		RunID:      r.GetString("run_id"),
		StepKey:    r.GetString("step_key"),
		Kind:       r.GetString("kind"),
		Status:     r.GetString("status"),
		OutputJSON: outputJSON,
		Error:      r.GetString("error"),
		WakeAt:     r.GetString("wake_at"),
		EventKey:   r.GetString("event_key"),
		DurationMs: int64(r.GetInt("duration_ms")),
		Attempts:   r.GetInt("attempts"),
		Created:    r.GetDateTime("created").String(),
		Updated:    r.GetDateTime("updated").String(),
	}
}

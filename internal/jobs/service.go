package jobs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/errcode"
	"github.com/Sivan757/toolbay/internal/netguard"
	"github.com/Sivan757/toolbay/internal/notify"
	"github.com/Sivan757/toolbay/internal/sandboxjs"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/secretbox"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

var (
	ErrValidation    = errcode.ErrValidation
	ErrForbidden     = errcode.ErrForbidden
	ErrNotFound      = errcode.ErrNotFound
	ErrConflict      = errcode.ErrConflict
	ErrQuotaExceeded = errcode.ErrQuotaExceeded
)

// AccessChecker provides authoritative tool and workspace RBAC checks from internal/service.
type AccessChecker interface {
	WorkspaceRole(actor *auth.Actor, workspaceID string) (string, error)
	CanViewTool(actor *auth.Actor, toolRec *core.Record) bool
	CanManageTool(actor *auth.Actor, toolRec *core.Record) bool
	FindToolRecord(slug string) (*core.Record, error)
}

// ServiceOptions configures the sandboxed Scheduled Jobs service.
type ServiceOptions struct {
	Secret                                string
	Enabled                               bool
	RuntimeProfile                        string
	MinIntervalMinutes                    int
	MaxConcurrent                         int
	MaxMemoryMB                           int
	MaxTimeoutSeconds                     int
	MaxPerTool                            int
	TickInterval                          time.Duration
	PrivateHostAllowlist                  []string
	PrivateHostAllowlistProvider          func() []string
	WorkspacePrivateHostAllowlistProvider func(workspaceID string) []string
	Engine                                *sandboxjs.Engine
	Pool                                  *sandboxjs.Pool
	Access                                AccessChecker
	Data                                  DataAccessor
	EventEmitter                          func(toolID, slug, eventName string, data map[string]any)
	HTTPTransport                         http.RoundTripper // optional test override
}

// CapabilitiesDTO exposes active server limits and policy flags for Studio UI and CLI.
type CapabilitiesDTO struct {
	Enabled              bool     `json:"enabled"`
	RuntimeProfile       string   `json:"runtime_profile,omitempty"`
	MinIntervalMinutes   int      `json:"min_interval_minutes"`
	MaxConcurrent        int      `json:"max_concurrent"`
	MaxMemoryMB          int      `json:"max_memory_mb"`
	DefaultTimeoutSecs   int      `json:"default_timeout_seconds"`
	MaxTimeoutSeconds    int      `json:"max_timeout_seconds"`
	MaxPerTool           int      `json:"max_per_tool"`
	MaxAllowedHosts      int      `json:"max_allowed_hosts"`
	MaxSecretsPerJob     int      `json:"max_secrets_per_job"`
	MaxScriptBytes       int      `json:"max_script_bytes"`
	MaxHTTPRequests      int      `json:"max_http_requests"`
	ManualRunCooldownSec int      `json:"manual_run_cooldown_seconds"`
	HasPrivateAllowlist  bool     `json:"has_private_allowlist"`
	PrivateHostAllowlist []string `json:"private_host_allowlist,omitempty"` // populated for platform admins only
}

// JobDTO is the external representation of a scheduled job (secrets are strictly masked to key names).
type JobDTO struct {
	ID              string   `json:"id"`
	ToolID          string   `json:"tool_id"`
	ToolSlug        string   `json:"tool_slug"`
	WorkspaceID     string   `json:"workspace_id,omitempty"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	Enabled         bool     `json:"enabled"`
	CronExpr        string   `json:"cron_expr"`
	Timezone        string   `json:"timezone"`
	Script          string   `json:"script"`
	ScriptSHA256    string   `json:"script_sha256,omitempty"`
	AllowedHosts    []string `json:"allowed_hosts"`
	SecretsPreview  []string `json:"secrets_preview"`
	TimeoutSeconds  int      `json:"timeout_seconds"`
	MemoryLimitMB   int      `json:"memory_limit_mb"`
	MaxHTTPRequests int      `json:"max_http_requests"`
	CreatedBy       string   `json:"created_by"`
	UpdatedBy       string   `json:"updated_by"`
	LastRunAt       string   `json:"last_run_at,omitempty"`
	NextRunAt       string   `json:"next_run_at,omitempty"`
	LastStatus      string   `json:"last_status,omitempty"`
	LastError       string   `json:"last_error,omitempty"`
	LastDurationMs  int64    `json:"last_duration_ms"`
	Created         string   `json:"created"`
	Updated         string   `json:"updated"`
}

// JobRunDTO represents one historical execution audit record.
type JobRunDTO struct {
	ID            string `json:"id"`
	JobID         string `json:"job_id"`
	ToolID        string `json:"tool_id"`
	ToolSlug      string `json:"tool_slug"`
	TriggerSource string `json:"trigger_source"` // "cron" | "manual"
	DryRun        bool   `json:"dry_run"`
	Status        string `json:"status"` // "running" | "success" | "failed" | "timeout" | "oom" | "skipped"
	DurationMs    int64  `json:"duration_ms"`
	MemoryPeakKB  int64  `json:"memory_peak_kb"`
	HTTPRequests  int    `json:"http_requests"`
	Logs          string `json:"logs"`
	ResultJSON    any    `json:"result_json,omitempty"`
	Error         string `json:"error,omitempty"`
	TriggeredBy   string `json:"triggered_by,omitempty"`
	Created       string `json:"created"`
}

// CreateJobInput specifies fields for creating a scheduled job.
type CreateJobInput struct {
	Name            string            `json:"name"`
	Description     string            `json:"description"`
	Enabled         *bool             `json:"enabled"`
	CronExpr        string            `json:"cron_expr"`
	Timezone        string            `json:"timezone"`
	Script          string            `json:"script"`
	AllowedHosts    []string          `json:"allowed_hosts"`
	Secrets         map[string]string `json:"secrets"`
	TimeoutSeconds  int               `json:"timeout_seconds"`
	MemoryLimitMB   int               `json:"memory_limit_mb"`
	MaxHTTPRequests int               `json:"max_http_requests"`
}

// UpdateJobInput specifies partial updates for a scheduled job.
type UpdateJobInput struct {
	Name            *string           `json:"name"`
	Description     *string           `json:"description"`
	Enabled         *bool             `json:"enabled"`
	CronExpr        *string           `json:"cron_expr"`
	Timezone        *string           `json:"timezone"`
	Script          *string           `json:"script"`
	AllowedHosts    *[]string         `json:"allowed_hosts"`
	Secrets         map[string]string `json:"secrets"`
	DeleteSecrets   []string          `json:"delete_secrets"`
	TimeoutSeconds  *int              `json:"timeout_seconds"`
	MemoryLimitMB   *int              `json:"memory_limit_mb"`
	MaxHTTPRequests *int              `json:"max_http_requests"`
}

// Service manages sandboxed scheduled jobs, encrypted secrets, cron ticks, and execution logs.
type Service struct {
	app                          core.App
	box                          *secretbox.Box
	engine                       *Engine
	enabled                      bool
	runtimeProfile               string
	minInterval                  time.Duration
	maxConcurrent                int
	maxMemoryMB                  int
	maxTimeout                   time.Duration
	defaultTimeout               time.Duration
	maxPerTool                   int
	tickInterval                 time.Duration
	privateHosts                 map[string]struct{}
	privateList                  []string
	privateHostProvider          func() []string
	workspacePrivateHostProvider func(workspaceID string) []string
	access                       AccessChecker
	data                         DataAccessor
	emitEvent                    func(toolID, slug, eventName string, data map[string]any)
	httpTransport                http.RoundTripper

	workerMu sync.Mutex
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	pool     *sandboxjs.Pool

	cronMu       sync.Mutex
	runStateMu   sync.Mutex
	runningJobs  map[string]struct{}
	lastManualAt map[string]time.Time
	clockFunc    func() time.Time
}

// NewService constructs a Scheduled Jobs service with safe defaults.
func NewService(app core.App, opts ServiceOptions) *Service {
	box, err := secretbox.New(opts.Secret)
	if err != nil {
		// secretbox only fails on empty key; derive deterministic fallback only if caller passed bad input.
		panic(fmt.Sprintf("jobs secretbox init: %v", err))
	}
	minInt := opts.MinIntervalMinutes
	if minInt <= 0 {
		minInt = 15
	}
	maxConc := opts.MaxConcurrent
	if maxConc <= 0 {
		maxConc = 2
	}
	if maxConc > 16 {
		maxConc = 16
	}
	maxMem := opts.MaxMemoryMB
	if maxMem < 16 {
		maxMem = 32
	}
	if maxMem > 256 {
		maxMem = 256
	}
	maxTimeoutSec := opts.MaxTimeoutSeconds
	if maxTimeoutSec < 10 {
		maxTimeoutSec = 120
	}
	if maxTimeoutSec > 300 {
		maxTimeoutSec = 300
	}
	defaultTimeoutSec := 60
	if defaultTimeoutSec > maxTimeoutSec {
		defaultTimeoutSec = maxTimeoutSec
	}
	maxPerTool := opts.MaxPerTool
	if maxPerTool <= 0 {
		maxPerTool = 3
	}
	tick := opts.TickInterval
	if tick < 5*time.Second || tick > 60*time.Second {
		tick = notify.DefaultTickSeconds * time.Second
	}

	privList := netguard.FilterPrivateHostAllowlist(opts.PrivateHostAllowlist)
	sort.Strings(privList)
	privMap := make(map[string]struct{}, len(privList))
	for _, h := range privList {
		privMap[h] = struct{}{}
	}

	eng := opts.Engine
	if eng == nil {
		eng = NewEngine()
	}
	pool := opts.Pool
	if pool == nil {
		pool = sandboxjs.NewBackgroundPool(maxConc)
	}

	return &Service{
		app:                          app,
		box:                          box,
		engine:                       eng,
		enabled:                      opts.Enabled,
		runtimeProfile:               config.ParseRuntimeProfile(opts.RuntimeProfile),
		minInterval:                  time.Duration(minInt) * time.Minute,
		maxConcurrent:                maxConc,
		maxMemoryMB:                  maxMem,
		maxTimeout:                   time.Duration(maxTimeoutSec) * time.Second,
		defaultTimeout:               time.Duration(defaultTimeoutSec) * time.Second,
		maxPerTool:                   maxPerTool,
		tickInterval:                 tick,
		privateHosts:                 privMap,
		privateList:                  privList,
		privateHostProvider:          opts.PrivateHostAllowlistProvider,
		workspacePrivateHostProvider: opts.WorkspacePrivateHostAllowlistProvider,
		access:                       opts.Access,
		data:                         opts.Data,
		emitEvent:                    opts.EventEmitter,
		httpTransport:                opts.HTTPTransport,
		pool:                         pool,
		runningJobs:                  make(map[string]struct{}),
		lastManualAt:                 make(map[string]time.Time),
		clockFunc:                    func() time.Time { return time.Now().UTC() },
	}
}

// Start launches the background cron scheduler loop for scheduled jobs.
func (s *Service) Start(ctx context.Context) {
	if s == nil || !s.enabled {
		return
	}
	s.workerMu.Lock()
	if s.cancel != nil {
		s.workerMu.Unlock()
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(s.tickInterval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				s.ProcessDueJobs(runCtx, s.now())
			}
		}
	}()
	s.workerMu.Unlock()
}

// Stop stops the scheduler and waits for active job executions to finish.
func (s *Service) Stop() {
	if s == nil {
		return
	}
	s.workerMu.Lock()
	cancel := s.cancel
	s.cancel = nil
	s.workerMu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.wg.Wait()
}

func (s *Service) now() time.Time {
	if s != nil && s.clockFunc != nil {
		return s.clockFunc().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) resolvePrivateHosts() (map[string]struct{}, []string) {
	if s.privateHostProvider == nil {
		return s.privateHosts, s.privateList
	}
	list := netguard.FilterPrivateHostAllowlist(s.privateHostProvider())
	sort.Strings(list)
	m := make(map[string]struct{}, len(list))
	for _, h := range list {
		m[h] = struct{}{}
	}
	return m, list
}

// resolvePrivateHostsForWorkspace computes workspace_grants ∩ platform_pool (always excluding hard-blocked targets).
// When workspacePrivateHostProvider is configured, an empty workspaceID fails closed (returns empty map).
func (s *Service) resolvePrivateHostsForWorkspace(workspaceID string) map[string]struct{} {
	platformMap, _ := s.resolvePrivateHosts()
	if s.workspacePrivateHostProvider == nil {
		return platformMap
	}
	wsID := strings.TrimSpace(workspaceID)
	if wsID == "" {
		return map[string]struct{}{}
	}
	wsList := netguard.FilterPrivateHostAllowlist(s.workspacePrivateHostProvider(wsID))
	if len(wsList) == 0 || len(platformMap) == 0 {
		return map[string]struct{}{}
	}
	effective := make(map[string]struct{}, len(wsList))
	for _, h := range wsList {
		if _, allowed := platformMap[h]; allowed {
			effective[h] = struct{}{}
		}
	}
	return effective
}

// Capabilities returns active limits; private hostnames are disclosed only to unscoped platform admins.
func (s *Service) Capabilities(actor *auth.Actor) CapabilitiesDTO {
	_, privList := s.resolvePrivateHosts()
	out := CapabilitiesDTO{
		Enabled:              s.enabled,
		RuntimeProfile:       s.runtimeProfile,
		MinIntervalMinutes:   int(s.minInterval / time.Minute),
		MaxConcurrent:        s.maxConcurrent,
		MaxMemoryMB:          s.maxMemoryMB,
		DefaultTimeoutSecs:   int(s.defaultTimeout / time.Second),
		MaxTimeoutSeconds:    int(s.maxTimeout / time.Second),
		MaxPerTool:           s.maxPerTool,
		MaxAllowedHosts:      MaxAllowedHosts,
		MaxSecretsPerJob:     MaxSecretsPerJob,
		MaxScriptBytes:       MaxScriptBytes,
		MaxHTTPRequests:      HardMaxHTTPReqs,
		ManualRunCooldownSec: int(ManualRunCooldown / time.Second),
		HasPrivateAllowlist:  len(privList) > 0,
	}
	if actor != nil && actor.IsAdmin && !actor.IsScopedToken() && strings.TrimSpace(actor.WorkspaceID) == "" && len(privList) > 0 {
		out.PrivateHostAllowlist = append([]string(nil), privList...)
	}
	return out
}

// CanManageJobs enforces the approved v1 policy: platform admins and workspace owners/admins.
func (s *Service) CanManageJobs(actor *auth.Actor, toolRec *core.Record) bool {
	if s == nil || s.access == nil || actor == nil || toolRec == nil {
		return false
	}
	if actor.IsAdmin && !actor.IsScopedToken() && strings.TrimSpace(actor.WorkspaceID) == "" {
		return true
	}
	if !s.access.CanManageTool(actor, toolRec) {
		return false
	}
	wsID := strings.TrimSpace(toolRec.GetString("workspace_id"))
	if wsID == "" {
		return actor.ID != "" && toolRec.GetString("owner_id") == actor.ID
	}
	role, err := s.access.WorkspaceRole(actor, wsID)
	if err != nil {
		return false
	}
	if s.runtimeProfile == config.RuntimeProfileIntranet {
		return role == "owner" || role == "admin" || role == "developer"
	}
	return role == "owner" || role == "admin"
}

func (s *Service) requireToolView(slug string, actor *auth.Actor) (*core.Record, error) {
	if s == nil || s.access == nil {
		return nil, fmt.Errorf("%w: jobs service unavailable", ErrNotFound)
	}
	toolRec, err := s.access.FindToolRecord(slug)
	if err != nil || toolRec == nil {
		return nil, fmt.Errorf("%w: tool not found", ErrNotFound)
	}
	if !s.access.CanManageTool(actor, toolRec) && !s.CanManageJobs(actor, toolRec) {
		return nil, fmt.Errorf("%w: 无权限查看该应用的定时任务", ErrForbidden)
	}
	return toolRec, nil
}

func (s *Service) requireToolManageJobs(slug string, actor *auth.Actor) (*core.Record, error) {
	if !s.enabled {
		return nil, fmt.Errorf("%w: 平台当前未启用定时任务功能", ErrForbidden)
	}
	if s == nil || s.access == nil {
		return nil, fmt.Errorf("%w: jobs service unavailable", ErrNotFound)
	}
	toolRec, err := s.access.FindToolRecord(slug)
	if err != nil || toolRec == nil {
		return nil, fmt.Errorf("%w: tool not found", ErrNotFound)
	}
	if !s.CanManageJobs(actor, toolRec) {
		return nil, fmt.Errorf("%w: 仅平台管理员或工作区 owner/admin 可管理定时任务", ErrForbidden)
	}
	return toolRec, nil
}

// ListJobs returns all scheduled jobs configured on slug along with caller permission state.
func (s *Service) ListJobs(slug string, actor *auth.Actor) ([]JobDTO, bool, error) {
	toolRec, err := s.requireToolView(slug, actor)
	if err != nil {
		return nil, false, err
	}
	recs, err := s.app.FindRecordsByFilter(
		schema.ColJobs,
		"tool_id = {:tid}",
		"created",
		100,
		0,
		dbx.Params{"tid": toolRec.Id},
	)
	if err != nil {
		return nil, false, err
	}
	out := make([]JobDTO, 0, len(recs))
	for _, r := range recs {
		out = append(out, jobRecordToDTO(r))
	}
	return out, s.enabled && s.CanManageJobs(actor, toolRec), nil
}

// GetJob returns a single scheduled job belonging to slug.
func (s *Service) GetJob(slug, jobID string, actor *auth.Actor) (*JobDTO, error) {
	toolRec, err := s.requireToolView(slug, actor)
	if err != nil {
		return nil, err
	}
	rec, err := s.findJobRecord(toolRec.Id, jobID)
	if err != nil {
		return nil, err
	}
	dto := jobRecordToDTO(rec)
	return &dto, nil
}

// CreateJob creates a validated, encrypted scheduled job for slug.
func (s *Service) CreateJob(slug string, in CreateJobInput, actor *auth.Actor) (*JobDTO, error) {
	toolRec, err := s.requireToolManageJobs(slug, actor)
	if err != nil {
		return nil, err
	}
	existing, err := s.app.FindRecordsByFilter(schema.ColJobs, "tool_id = {:tid}", "", s.maxPerTool+1, 0, dbx.Params{"tid": toolRec.Id})
	if err != nil {
		return nil, err
	}
	if len(existing) >= s.maxPerTool {
		return nil, fmt.Errorf("%w: 每个应用最多创建 %d 个定时任务", ErrQuotaExceeded, s.maxPerTool)
	}

	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 120 {
		return nil, fmt.Errorf("%w: 任务名称长度需在 1-120 字符之间", ErrValidation)
	}
	desc := strings.TrimSpace(in.Description)
	if len(desc) > 500 {
		return nil, fmt.Errorf("%w: 描述不能超过 500 字符", ErrValidation)
	}
	if err := validateScript(in.Script); err != nil {
		return nil, err
	}
	sched, loc, tz, err := ValidateCronMinInterval(in.CronExpr, in.Timezone, s.minInterval)
	if err != nil {
		return nil, err
	}
	allowedHosts, err := NormalizeAllowedHosts(in.AllowedHosts, MaxAllowedHosts)
	if err != nil {
		return nil, err
	}
	secretsMap, preview, err := normalizeSecrets(in.Secrets)
	if err != nil {
		return nil, err
	}
	encSecrets := ""
	if len(secretsMap) > 0 {
		encSecrets, err = s.box.EncryptJSON(secretsMap)
		if err != nil {
			return nil, fmt.Errorf("encrypt job secrets: %w", err)
		}
	}

	timeoutSec := s.clampTimeoutSeconds(in.TimeoutSeconds)
	memMB := s.clampMemoryMB(in.MemoryLimitMB)
	maxHTTP := clampMaxHTTP(in.MaxHTTPRequests)

	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	nextRun := ""
	if enabled {
		if n := sched.Next(s.now(), loc); !n.IsZero() {
			nextRun = n.UTC().Format(time.RFC3339)
		}
	}

	col, err := s.app.FindCollectionByNameOrId(schema.ColJobs)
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
	rec.Set("cron_expr", strings.Join(strings.Fields(in.CronExpr), " "))
	rec.Set("timezone", tz)
	rec.Set("script", in.Script)
	rec.Set("script_sha256", sha256Hex(in.Script))
	rec.Set("allowed_hosts", allowedHosts)
	rec.Set("secrets_enc", encSecrets)
	rec.Set("secrets_preview", preview)
	rec.Set("timeout_seconds", timeoutSec)
	rec.Set("memory_limit_mb", memMB)
	rec.Set("max_http_requests", maxHTTP)
	rec.Set("created_by", actorLabelFromActor(actor))
	rec.Set("updated_by", actorLabelFromActor(actor))
	rec.Set("next_run_at", nextRun)

	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	dto := jobRecordToDTO(rec)
	return &dto, nil
}

// UpdateJob partially updates a scheduled job and recomputes next_run_at when schedule or enabled changes.
func (s *Service) UpdateJob(slug, jobID string, in UpdateJobInput, actor *auth.Actor) (*JobDTO, error) {
	toolRec, err := s.requireToolManageJobs(slug, actor)
	if err != nil {
		return nil, err
	}
	rec, err := s.findJobRecord(toolRec.Id, jobID)
	if err != nil {
		return nil, err
	}

	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || len(n) > 120 {
			return nil, fmt.Errorf("%w: 任务名称长度需在 1-120 字符之间", ErrValidation)
		}
		rec.Set("name", n)
	}
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		if len(d) > 500 {
			return nil, fmt.Errorf("%w: 描述不能超过 500 字符", ErrValidation)
		}
		rec.Set("description", d)
	}
	if in.Script != nil {
		if err := validateScript(*in.Script); err != nil {
			return nil, err
		}
		rec.Set("script", *in.Script)
		rec.Set("script_sha256", sha256Hex(*in.Script))
	}
	if in.AllowedHosts != nil {
		hosts, hErr := NormalizeAllowedHosts(*in.AllowedHosts, MaxAllowedHosts)
		if hErr != nil {
			return nil, hErr
		}
		rec.Set("allowed_hosts", hosts)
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

	if len(in.Secrets) > 0 || len(in.DeleteSecrets) > 0 {
		current, dErr := s.decryptSecrets(rec)
		if dErr != nil {
			return nil, fmt.Errorf("decrypt existing secrets: %w", dErr)
		}
		for _, delKey := range in.DeleteSecrets {
			delete(current, strings.TrimSpace(delKey))
		}
		for k, v := range in.Secrets {
			ck := strings.TrimSpace(k)
			if ck == "" {
				continue
			}
			if v == "" {
				delete(current, ck)
			} else {
				current[ck] = v
			}
		}
		normalized, preview, nErr := normalizeSecrets(current)
		if nErr != nil {
			return nil, nErr
		}
		enc := ""
		if len(normalized) > 0 {
			enc, err = s.box.EncryptJSON(normalized)
			if err != nil {
				return nil, err
			}
		}
		rec.Set("secrets_enc", enc)
		rec.Set("secrets_preview", preview)
	}

	cronExpr := rec.GetString("cron_expr")
	tz := rec.GetString("timezone")
	enabled := rec.GetBool("enabled")
	recomputeNext := false

	if in.CronExpr != nil {
		cronExpr = *in.CronExpr
		recomputeNext = true
	}
	if in.Timezone != nil {
		tz = *in.Timezone
		recomputeNext = true
	}
	if in.Enabled != nil {
		enabled = *in.Enabled
		rec.Set("enabled", enabled)
		recomputeNext = true
	}

	if recomputeNext {
		sched, loc, normTZ, cErr := ValidateCronMinInterval(cronExpr, tz, s.minInterval)
		if cErr != nil {
			return nil, cErr
		}
		rec.Set("cron_expr", strings.Join(strings.Fields(cronExpr), " "))
		rec.Set("timezone", normTZ)
		if enabled {
			if n := sched.Next(s.now(), loc); !n.IsZero() {
				rec.Set("next_run_at", n.UTC().Format(time.RFC3339))
			} else {
				rec.Set("next_run_at", "")
			}
		} else {
			rec.Set("next_run_at", "")
		}
	}

	rec.Set("updated_by", actorLabelFromActor(actor))
	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	dto := jobRecordToDTO(rec)
	return &dto, nil
}

// DeleteJob deletes a scheduled job and all of its historical run records.
func (s *Service) DeleteJob(slug, jobID string, actor *auth.Actor) error {
	toolRec, err := s.requireToolManageJobs(slug, actor)
	if err != nil {
		return err
	}
	rec, err := s.findJobRecord(toolRec.Id, jobID)
	if err != nil {
		return err
	}
	s.deleteRunsForJob(rec.Id)
	return s.app.Delete(rec)
}

// DeleteToolJobs cascades job and run log deletion when a tool is removed.
func (s *Service) DeleteToolJobs(toolID string) {
	if s == nil || s.app == nil || strings.TrimSpace(toolID) == "" {
		return
	}
	runs, err := s.app.FindRecordsByFilter(schema.ColJobRuns, "tool_id = {:tid}", "", 5000, 0, dbx.Params{"tid": toolID})
	if err == nil {
		for _, r := range runs {
			_ = s.app.Delete(r)
		}
	}
	jobs, err := s.app.FindRecordsByFilter(schema.ColJobs, "tool_id = {:tid}", "", 500, 0, dbx.Params{"tid": toolID})
	if err == nil {
		for _, j := range jobs {
			_ = s.app.Delete(j)
		}
	}
}

// ListRuns returns recent execution audit records for a job.
func (s *Service) ListRuns(slug, jobID string, limit int, actor *auth.Actor) ([]JobRunDTO, error) {
	toolRec, err := s.requireToolView(slug, actor)
	if err != nil {
		return nil, err
	}
	if _, err := s.findJobRecord(toolRec.Id, jobID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > MaxRunsPerJob {
		limit = MaxRunsPerJob
	}
	recs, err := s.app.FindRecordsByFilter(
		schema.ColJobRuns,
		"job_id = {:jid}",
		"-created",
		limit,
		0,
		dbx.Params{"jid": jobID},
	)
	if err != nil {
		return nil, err
	}
	out := make([]JobRunDTO, 0, len(recs))
	for _, r := range recs {
		out = append(out, jobRunRecordToDTO(r))
	}
	return out, nil
}

// RunManual triggers a synchronous manual execution (supporting dryRun) subject to cooldown and concurrency limits.
func (s *Service) RunManual(ctx context.Context, slug, jobID string, dryRun bool, actor *auth.Actor) (*JobRunDTO, error) {
	toolRec, err := s.requireToolManageJobs(slug, actor)
	if err != nil {
		return nil, err
	}
	rec, err := s.findJobRecord(toolRec.Id, jobID)
	if err != nil {
		return nil, err
	}
	now := s.now()

	s.runStateMu.Lock()
	if _, running := s.runningJobs[rec.Id]; running {
		s.runStateMu.Unlock()
		return nil, fmt.Errorf("%w: 该任务正在执行中，请等待本次完成", ErrConflict)
	}
	if last, ok := s.lastManualAt[rec.Id]; ok && now.Sub(last) < ManualRunCooldown {
		wait := (ManualRunCooldown - now.Sub(last)).Round(time.Second)
		s.runStateMu.Unlock()
		return nil, fmt.Errorf("%w: 手动触发冷却中，请 %v 后再试", ErrConflict, wait)
	}
	s.runningJobs[rec.Id] = struct{}{}
	s.lastManualAt[rec.Id] = now
	s.runStateMu.Unlock()
	defer func() {
		s.runStateMu.Lock()
		delete(s.runningJobs, rec.Id)
		s.runStateMu.Unlock()
	}()

	release, acqErr := s.pool.AcquireTimeout(ctx, 5*time.Second)
	if acqErr != nil {
		if errors.Is(acqErr, sandboxjs.ErrPoolBusy) {
			return nil, fmt.Errorf("%w: 当前任务执行队列繁忙，请稍后再试", ErrConflict)
		}
		return nil, acqErr
	}
	defer release()

	return s.executeJob(ctx, rec, toolRec, "manual", dryRun, now, actorLabelFromActor(actor)), nil
}

// ProcessDueJobs scans enabled cron jobs due at now, advances next_run_at atomically, skips missed windows,
// and dispatches eligible jobs asynchronously up to the global concurrency limit.
func (s *Service) ProcessDueJobs(ctx context.Context, now time.Time) {
	if s == nil || !s.enabled || s.app == nil {
		return
	}
	nowUTC := now.UTC()
	nowStr := nowUTC.Format(time.RFC3339)

	s.cronMu.Lock()
	defer s.cronMu.Unlock()

	due, err := s.app.FindRecordsByFilter(
		schema.ColJobs,
		"enabled = true && next_run_at != '' && next_run_at <= {:now}",
		"next_run_at",
		100,
		0,
		dbx.Params{"now": nowStr},
	)
	if err != nil || len(due) == 0 {
		return
	}

	for _, rec := range due {
		if ctx != nil && ctx.Err() != nil {
			return
		}
		scheduledAt, pErr := time.Parse(time.RFC3339, strings.TrimSpace(rec.GetString("next_run_at")))
		if pErr != nil {
			scheduledAt = nowUTC
		}

		sched, err := notify.ParseCron(rec.GetString("cron_expr"))
		if err != nil {
			rec.Set("next_run_at", "")
			rec.Set("last_status", "error")
			rec.Set("last_error", truncateUTF8Bytes("invalid cron_expr: "+err.Error(), 1000))
			_ = s.app.Save(rec)
			continue
		}
		loc, _, err := notify.LoadTimezone(rec.GetString("timezone"))
		if err != nil {
			loc = time.UTC
		}
		if next := sched.Next(nowUTC, loc); !next.IsZero() {
			rec.Set("next_run_at", next.UTC().Format(time.RFC3339))
		} else {
			rec.Set("next_run_at", "")
		}

		if nowUTC.Sub(scheduledAt) > notify.MissedRunGraceWindow {
			rec.Set("last_status", "skipped")
			rec.Set("last_error", "missed_window_exceeded")
			if err := s.app.Save(rec); err == nil {
				s.recordSimpleRun(rec, "cron", StatusSkipped, "missed_window_exceeded")
			}
			continue
		}

		if s.access != nil {
			toolRec, tErr := s.access.FindToolRecord(rec.GetString("tool_slug"))
			if tErr != nil || toolRec == nil {
				rec.Set("last_status", "skipped")
				rec.Set("last_error", "tool_not_found")
				_ = s.app.Save(rec)
				continue
			}
			if service.EffectiveLifecycle(toolRec) != service.LifecycleActive {
				rec.Set("last_status", "skipped")
				rec.Set("last_error", "app_readonly")
				if err := s.app.Save(rec); err == nil {
					s.recordSimpleRun(rec, "cron", StatusSkipped, "app_readonly")
				}
				continue
			}
		}

		s.runStateMu.Lock()
		if _, running := s.runningJobs[rec.Id]; running {
			s.runStateMu.Unlock()
			rec.Set("last_status", "skipped")
			rec.Set("last_error", "already_running")
			if err := s.app.Save(rec); err == nil {
				s.recordSimpleRun(rec, "cron", StatusSkipped, "already_running")
			}
			continue
		}
		releaseSlot, acquired := s.pool.TryAcquire()
		if !acquired {
			s.runStateMu.Unlock()
			rec.Set("last_status", "skipped")
			rec.Set("last_error", "concurrency_limit")
			if err := s.app.Save(rec); err == nil {
				s.recordSimpleRun(rec, "cron", StatusSkipped, "concurrency_limit")
			}
			continue
		}
		s.runningJobs[rec.Id] = struct{}{}
		s.runStateMu.Unlock()

		rec.Set("last_run_at", nowStr)
		if err := s.app.Save(rec); err != nil {
			s.runStateMu.Lock()
			delete(s.runningJobs, rec.Id)
			s.runStateMu.Unlock()
			releaseSlot()
			slog.Warn("toolbay jobs failed to persist watermark", "job_id", rec.Id, "error", err)
			continue
		}

		jobID := rec.Id
		toolSlug := rec.GetString("tool_slug")
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			defer releaseSlot()
			defer func() {
				s.runStateMu.Lock()
				delete(s.runningJobs, jobID)
				s.runStateMu.Unlock()
			}()

			freshRec, fErr := s.app.FindRecordById(schema.ColJobs, jobID)
			if fErr != nil || freshRec == nil {
				return
			}
			var toolRec *core.Record
			if s.access != nil {
				toolRec, _ = s.access.FindToolRecord(toolSlug)
			}
			s.executeJob(ctx, freshRec, toolRec, "cron", false, scheduledAt, "cron")
		}()
	}
}

func (s *Service) executeJob(
	parentCtx context.Context,
	rec *core.Record,
	toolRec *core.Record,
	triggerSource string,
	dryRun bool,
	scheduledAt time.Time,
	triggeredBy string,
) *JobRunDTO {
	if toolRec != nil {
		// Always sync latest tool slug in case tool was renamed.
		if curSlug := toolRec.GetString("slug"); curSlug != "" && curSlug != rec.GetString("tool_slug") {
			rec.Set("tool_slug", curSlug)
		}
	}

	secrets, decErr := s.decryptSecrets(rec)
	if decErr != nil {
		res := ExecResult{Status: StatusFailed, Error: "密钥解密失败: " + decErr.Error()}
		return s.persistRunAndUpdateJob(rec, triggerSource, dryRun, triggeredBy, res)
	}

	var allowedHosts []string
	_ = rec.UnmarshalJSONField("allowed_hosts", &allowedHosts)
	loc, _, err := notify.LoadTimezone(rec.GetString("timezone"))
	if err != nil {
		loc = time.UTC
	}

	timeout := time.Duration(s.clampTimeoutSeconds(rec.GetInt("timeout_seconds"))) * time.Second
	memMB := s.clampMemoryMB(rec.GetInt("memory_limit_mb"))
	maxHTTP := clampMaxHTTP(rec.GetInt("max_http_requests"))

	wsID := rec.GetString("workspace_id")
	if toolRec != nil && strings.TrimSpace(toolRec.GetString("workspace_id")) != "" {
		wsID = toolRec.GetString("workspace_id")
	}
	privHosts := s.resolvePrivateHostsForWorkspace(wsID)
	bridge := NewHostBridge(JobExecMeta{
		JobID:                rec.Id,
		JobName:              rec.GetString("name"),
		ToolSlug:             rec.GetString("tool_slug"),
		TriggerSource:        triggerSource,
		ScheduledAt:          scheduledAt,
		Timezone:             loc,
		DryRun:               dryRun,
		AllowedHosts:         allowedHosts,
		PrivateHostAllowlist: privHosts,
		Secrets:              secrets,
		MaxHTTPRequests:      maxHTTP,
		HTTPTransport:        s.httpTransport,
	}, s.data)

	res := s.engine.Run(parentCtx, rec.GetString("script"), memMB, timeout, bridge)
	return s.persistRunAndUpdateJob(rec, triggerSource, dryRun, triggeredBy, res)
}

func (s *Service) persistRunAndUpdateJob(
	rec *core.Record,
	triggerSource string,
	dryRun bool,
	triggeredBy string,
	res ExecResult,
) *JobRunDTO {
	runCol, err := s.app.FindCollectionByNameOrId(schema.ColJobRuns)
	var dto JobRunDTO
	if err == nil && runCol != nil {
		runRec := core.NewRecord(runCol)
		runRec.Set("job_id", rec.Id)
		runRec.Set("tool_id", rec.GetString("tool_id"))
		runRec.Set("tool_slug", rec.GetString("tool_slug"))
		runRec.Set("trigger_source", triggerSource)
		runRec.Set("dry_run", dryRun)
		runRec.Set("status", string(res.Status))
		runRec.Set("duration_ms", res.DurationMs)
		runRec.Set("memory_peak_kb", res.MemoryPeakKB)
		runRec.Set("http_requests", res.HTTPRequests)
		runRec.Set("logs", res.Logs)
		if res.ResultJSON != nil {
			runRec.Set("result_json", res.ResultJSON)
		}
		runRec.Set("error", truncateUTF8Bytes(res.Error, 2000))
		runRec.Set("triggered_by", triggeredBy)
		if saveErr := s.app.Save(runRec); saveErr == nil {
			dto = jobRunRecordToDTO(runRec)
			s.pruneRuns(rec.Id)
		}
	}

	lastStatus := "error"
	switch res.Status {
	case StatusSuccess:
		lastStatus = "ok"
	case StatusTimeout:
		lastStatus = "timeout"
	case StatusOOM:
		lastStatus = "oom"
	case StatusSkipped:
		lastStatus = "skipped"
	}
	rec.Set("last_run_at", s.now().Format(time.RFC3339))
	rec.Set("last_status", lastStatus)
	rec.Set("last_error", truncateUTF8Bytes(res.Error, 1000))
	rec.Set("last_duration_ms", res.DurationMs)
	_ = s.app.Save(rec)

	if s.emitEvent != nil && !dryRun && res.Status != StatusSkipped {
		evName := "job.failed"
		if res.Status == StatusSuccess {
			evName = "job.succeeded"
		}
		s.emitEvent(rec.GetString("tool_id"), rec.GetString("tool_slug"), evName, map[string]any{
			"job_id":      rec.Id,
			"job_name":    rec.GetString("name"),
			"status":      string(res.Status),
			"duration_ms": res.DurationMs,
			"error":       truncateUTF8Bytes(res.Error, 500),
		})
	}
	return &dto
}

func (s *Service) recordSimpleRun(rec *core.Record, triggerSource string, status ExecStatus, reason string) {
	runCol, err := s.app.FindCollectionByNameOrId(schema.ColJobRuns)
	if err != nil || runCol == nil {
		return
	}
	runRec := core.NewRecord(runCol)
	runRec.Set("job_id", rec.Id)
	runRec.Set("tool_id", rec.GetString("tool_id"))
	runRec.Set("tool_slug", rec.GetString("tool_slug"))
	runRec.Set("trigger_source", triggerSource)
	runRec.Set("dry_run", false)
	runRec.Set("status", string(status))
	runRec.Set("error", truncateUTF8Bytes(reason, 2000))
	runRec.Set("triggered_by", triggerSource)
	if err := s.app.Save(runRec); err == nil {
		s.pruneRuns(rec.Id)
	}
}

func (s *Service) pruneRuns(jobID string) {
	recs, err := s.app.FindRecordsByFilter(schema.ColJobRuns, "job_id = {:jid}", "-created", 200, MaxRunsPerJob, dbx.Params{"jid": jobID})
	if err != nil {
		return
	}
	for _, r := range recs {
		_ = s.app.Delete(r)
	}
}

func (s *Service) deleteRunsForJob(jobID string) {
	recs, err := s.app.FindRecordsByFilter(schema.ColJobRuns, "job_id = {:jid}", "", 500, 0, dbx.Params{"jid": jobID})
	if err != nil {
		return
	}
	for _, r := range recs {
		_ = s.app.Delete(r)
	}
}

func (s *Service) findJobRecord(toolID, jobID string) (*core.Record, error) {
	rec, err := s.app.FindRecordById(schema.ColJobs, strings.TrimSpace(jobID))
	if err != nil || rec == nil || rec.GetString("tool_id") != toolID {
		return nil, fmt.Errorf("%w: scheduled job not found", ErrNotFound)
	}
	return rec, nil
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

func (s *Service) clampTimeoutSeconds(v int) int {
	maxSec := int(s.maxTimeout / time.Second)
	if v <= 0 {
		return int(s.defaultTimeout / time.Second)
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
		return s.maxMemoryMB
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
		return DefaultMaxHTTPReqs
	}
	if v > HardMaxHTTPReqs {
		return HardMaxHTTPReqs
	}
	return v
}

func validateScript(script string) error {
	if strings.TrimSpace(script) == "" {
		return fmt.Errorf("%w: 脚本内容不能为空", ErrValidation)
	}
	if len(script) > MaxScriptBytes {
		return fmt.Errorf("%w: 脚本大小不能超过 %d 字节", ErrValidation, MaxScriptBytes)
	}
	return nil
}

func normalizeSecrets(in map[string]string) (map[string]string, []string, error) {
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
	if len(out) > MaxSecretsPerJob {
		return nil, nil, fmt.Errorf("%w: 每个任务最多配置 %d 个密钥", ErrValidation, MaxSecretsPerJob)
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

func actorLabelFromActor(actor *auth.Actor) string {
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

func jobRecordToDTO(r *core.Record) JobDTO {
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
	return JobDTO{
		ID:              r.Id,
		ToolID:          r.GetString("tool_id"),
		ToolSlug:        r.GetString("tool_slug"),
		WorkspaceID:     r.GetString("workspace_id"),
		Name:            r.GetString("name"),
		Description:     r.GetString("description"),
		Enabled:         r.GetBool("enabled"),
		CronExpr:        r.GetString("cron_expr"),
		Timezone:        r.GetString("timezone"),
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
		NextRunAt:       r.GetString("next_run_at"),
		LastStatus:      r.GetString("last_status"),
		LastError:       r.GetString("last_error"),
		LastDurationMs:  int64(r.GetInt("last_duration_ms")),
		Created:         r.GetString("created"),
		Updated:         r.GetString("updated"),
	}
}

func jobRunRecordToDTO(r *core.Record) JobRunDTO {
	var result any
	rawRes := r.GetString("result_json")
	if rawRes != "" && rawRes != "null" {
		_ = json.Unmarshal([]byte(rawRes), &result)
	}
	return JobRunDTO{
		ID:            r.Id,
		JobID:         r.GetString("job_id"),
		ToolID:        r.GetString("tool_id"),
		ToolSlug:      r.GetString("tool_slug"),
		TriggerSource: r.GetString("trigger_source"),
		DryRun:        r.GetBool("dry_run"),
		Status:        r.GetString("status"),
		DurationMs:    int64(r.GetInt("duration_ms")),
		MemoryPeakKB:  int64(r.GetInt("memory_peak_kb")),
		HTTPRequests:  r.GetInt("http_requests"),
		Logs:          r.GetString("logs"),
		ResultJSON:    result,
		Error:         r.GetString("error"),
		TriggeredBy:   r.GetString("triggered_by"),
		Created:       r.GetString("created"),
	}
}

// Check error alias so callers can inspect errors.Is cleanly.
var _ = errors.Is

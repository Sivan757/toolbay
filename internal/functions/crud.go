package functions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/sandboxjs"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/secretbox"
	"github.com/Sivan757/toolbay/internal/service"
)

// Service manages request-triggered sandbox functions, encrypted secrets, per-function rate limits,
// realtime execution concurrency, streaming handoff, and async batched invocation logs.
type Service struct {
	app                  core.App
	box                  *secretbox.Box
	engine               *sandboxjs.Engine
	pool                 *sandboxjs.Pool
	streamProxy          *sandboxjs.StreamProxy
	enabled              bool
	runtimeProfile       string
	maxConcurrent        int
	maxMemoryMB          int
	maxTimeout           time.Duration
	defaultTimeout       time.Duration
	maxPerTool           int
	maxScriptBytes       int
	streamIdleTimeoutSec int
	streamMaxDurationSec int
	access               AccessChecker
	data                 DataAccessor
	connections          ConnectionResolver
	emitEvent            func(toolID, slug, eventName string, data map[string]any)
	httpTransport        http.RoundTripper
	rpm                  *rpmLimiter
	logBuf               *asyncLogBuffer
	clockFunc            func() time.Time
}

// NewService constructs a Functions service with profile-aware safe defaults.
func NewService(app core.App, opts ServiceOptions) *Service {
	box, err := secretbox.New(opts.Secret)
	if err != nil {
		panic(fmt.Sprintf("functions secretbox init: %v", err))
	}
	profile := NormalizeRuntimeProfile(opts.RuntimeProfile)

	defMaxConc := 8
	defMaxPerTool := 10
	defMaxTimeout := 30
	defMaxMem := 32
	defMaxScript := 32 * 1024
	if profile == "intranet" {
		defMaxConc = 16
		defMaxPerTool = 30
		defMaxTimeout = 60
		defMaxMem = 64
		defMaxScript = 64 * 1024
	}

	maxConc := opts.MaxConcurrent
	if maxConc <= 0 {
		maxConc = defMaxConc
	}
	if maxConc > 64 {
		maxConc = 64
	}
	maxMem := opts.MaxMemoryMB
	if maxMem < 16 {
		maxMem = defMaxMem
	}
	if maxMem > 256 {
		maxMem = 256
	}
	maxTimeoutSec := opts.MaxTimeoutSeconds
	if maxTimeoutSec < 5 {
		maxTimeoutSec = defMaxTimeout
	}
	if maxTimeoutSec > 120 {
		maxTimeoutSec = 120
	}
	defaultTimeoutSec := 15
	if defaultTimeoutSec > maxTimeoutSec {
		defaultTimeoutSec = maxTimeoutSec
	}
	maxPerTool := opts.MaxPerTool
	if maxPerTool <= 0 {
		maxPerTool = defMaxPerTool
	}
	maxScript := opts.MaxScriptBytes
	if maxScript <= 0 {
		maxScript = defMaxScript
	}
	streamIdle := opts.StreamIdleTimeoutSeconds
	if streamIdle <= 0 {
		streamIdle = 60
	}
	streamMax := opts.StreamMaxDurationSeconds
	if streamMax <= 0 {
		streamMax = 300
	}

	return &Service{
		app:    app,
		box:    box,
		engine: sandboxjs.NewEngine(),
		pool:   sandboxjs.NewRealtimePool(maxConc),
		streamProxy: sandboxjs.NewStreamProxy(sandboxjs.StreamProxyConfig{
			IdleTimeout: time.Duration(streamIdle) * time.Second,
			MaxDuration: time.Duration(streamMax) * time.Second,
			Transport:   opts.HTTPTransport,
		}),
		enabled:              opts.Enabled,
		runtimeProfile:       profile,
		maxConcurrent:        maxConc,
		maxMemoryMB:          maxMem,
		maxTimeout:           time.Duration(maxTimeoutSec) * time.Second,
		defaultTimeout:       time.Duration(defaultTimeoutSec) * time.Second,
		maxPerTool:           maxPerTool,
		maxScriptBytes:       maxScript,
		streamIdleTimeoutSec: streamIdle,
		streamMaxDurationSec: streamMax,
		access:               opts.Access,
		data:                 opts.Data,
		connections:          opts.Connections,
		emitEvent:            opts.EventEmitter,
		httpTransport:        opts.HTTPTransport,
		rpm:                  newRPMLimiter(),
		logBuf:               newAsyncLogBuffer(app, LogFlushInterval),
		clockFunc:            func() time.Time { return time.Now().UTC() },
	}
}

// Start launches the 5s async function log batch flusher.
func (s *Service) Start(ctx context.Context) {
	if s != nil && s.logBuf != nil {
		s.logBuf.Start(ctx)
	}
}

// Stop flushes all buffered function logs cleanly before shutdown.
func (s *Service) Stop() {
	if s != nil && s.logBuf != nil {
		s.logBuf.Stop()
	}
}

// FlushLogs forces an immediate flush of buffered function logs (useful in tests and before tool renames).
func (s *Service) FlushLogs() {
	if s != nil && s.logBuf != nil {
		s.logBuf.Flush()
	}
}

// StreamMaxDuration returns the configured hard maximum streaming duration.
func (s *Service) StreamMaxDuration() time.Duration {
	if s == nil || s.streamMaxDurationSec <= 0 {
		return 300 * time.Second
	}
	return time.Duration(s.streamMaxDurationSec) * time.Second
}

func (s *Service) now() time.Time {
	if s != nil && s.clockFunc != nil {
		return s.clockFunc().UTC()
	}
	return time.Now().UTC()
}

// CapabilitiesForTool returns active server limits plus the tool's workspace effective private hosts.
func (s *Service) CapabilitiesForTool(slug string, actor *auth.Actor) FunctionCapabilitiesDTO {
	var pool []string
	var wsPrivate []string
	if s.access != nil {
		pool = s.access.GetJobsPrivateHostAllowlist()
		if toolRec, err := s.access.FindToolRecord(slug); err == nil && toolRec != nil {
			wsPrivate = s.access.ResolveEffectivePrivateHosts(toolRec.GetString("workspace_id"))
		}
	}
	isPlatformAdmin := actor != nil && actor.IsAdmin && !actor.IsScopedToken() && strings.TrimSpace(actor.WorkspaceID) == ""
	dto := FunctionCapabilitiesDTO{
		Enabled:                  s.enabled,
		RuntimeProfile:           s.runtimeProfile,
		MaxConcurrent:            s.maxConcurrent,
		MaxMemoryMB:              s.maxMemoryMB,
		DefaultTimeoutSeconds:    int(s.defaultTimeout / time.Second),
		MaxTimeoutSeconds:        int(s.maxTimeout / time.Second),
		MaxPerTool:               s.maxPerTool,
		MaxAllowedHosts:          MaxAllowedHosts,
		MaxSecretsPerFunction:    MaxSecretsPerFn,
		MaxScriptBytes:           s.maxScriptBytes,
		MaxHTTPRequests:          MaxHTTPRequestsCap,
		MaxRateLimitRPM:          MaxRateLimitRPM,
		StreamIdleTimeoutSeconds: s.streamIdleTimeoutSec,
		StreamMaxDurationSeconds: s.streamMaxDurationSec,
		HasPrivateAllowlist:      len(pool) > 0,
		WorkspacePrivateHosts:    wsPrivate,
	}
	if isPlatformAdmin && len(pool) > 0 {
		dto.PrivateHostAllowlist = pool
	}
	return dto
}

func (s *Service) canManageToolFunctions(actor *auth.Actor, toolRec *core.Record) bool {
	if actor == nil || toolRec == nil || s.access == nil {
		return false
	}
	if !s.access.CanManageTool(actor, toolRec) {
		return false
	}
	if actor.IsAdmin {
		return true
	}
	if s.runtimeProfile == "intranet" {
		return true
	}
	wsID := strings.TrimSpace(toolRec.GetString("workspace_id"))
	if wsID == "" {
		return false
	}
	role, err := s.access.WorkspaceRole(actor, wsID)
	if err != nil {
		return false
	}
	r := strings.ToLower(strings.TrimSpace(role))
	return r == "owner" || r == "admin"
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
	return toolRec, s.canManageToolFunctions(actor, toolRec), nil
}

func (s *Service) requireToolManage(slug string, actor *auth.Actor) (*core.Record, error) {
	if actor == nil || s.access == nil {
		return nil, ErrForbidden
	}
	toolRec, err := s.access.FindToolRecord(slug)
	if err != nil || toolRec == nil {
		return nil, ErrNotFound
	}
	if !s.canManageToolFunctions(actor, toolRec) {
		return nil, fmt.Errorf("%w: 当前环境（%s）需要工作空间管理员或平台管理员权限才可管理函数", ErrForbidden, s.runtimeProfile)
	}
	return toolRec, nil
}

// ListFunctions lists all request functions belonging to slug.
func (s *Service) ListFunctions(slug string, actor *auth.Actor) ([]FunctionDTO, bool, error) {
	toolRec, canManage, err := s.requireToolView(slug, actor)
	if err != nil {
		return nil, false, err
	}
	recs, err := s.app.FindRecordsByFilter(
		schema.ColFunctions,
		"tool_id = {:tid}",
		"+route,+name",
		200,
		0,
		dbx.Params{"tid": toolRec.Id},
	)
	if err != nil {
		return nil, false, err
	}
	items := make([]FunctionDTO, 0, len(recs))
	for _, r := range recs {
		items = append(items, functionRecordToDTO(r))
	}
	return items, canManage, nil
}

// GetFunction fetches a single function by ID or name on slug.
func (s *Service) GetFunction(slug, idOrName string, actor *auth.Actor) (*FunctionDTO, error) {
	toolRec, _, err := s.requireToolView(slug, actor)
	if err != nil {
		return nil, err
	}
	rec, err := s.findFunctionRecord(toolRec.Id, idOrName)
	if err != nil {
		return nil, err
	}
	dto := functionRecordToDTO(rec)
	return &dto, nil
}

// CreateFunction validates and creates a new request-triggered function on slug.
func (s *Service) CreateFunction(slug string, in CreateFunctionInput, actor *auth.Actor) (*FunctionDTO, error) {
	if !s.enabled {
		return nil, fmt.Errorf("%w: 请求函数运行时已禁用", ErrForbidden)
	}
	toolRec, err := s.requireToolManage(slug, actor)
	if err != nil {
		return nil, err
	}
	count, err := s.app.CountRecords(schema.ColFunctions, dbx.HashExp{"tool_id": toolRec.Id})
	if err != nil {
		return nil, err
	}
	if int(count) >= s.maxPerTool {
		return nil, fmt.Errorf("%w: 每个微应用最多创建 %d 个函数", ErrQuotaExceeded, s.maxPerTool)
	}

	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 120 {
		return nil, fmt.Errorf("%w: function name must be 1-120 characters", ErrValidation)
	}
	desc := strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(desc) > 500 {
		return nil, fmt.Errorf("%w: function description cannot exceed 500 characters", ErrValidation)
	}
	route, err := NormalizeRoute(in.Route)
	if err != nil {
		return nil, err
	}
	methods, err := NormalizeMethods(in.Methods)
	if err != nil {
		return nil, err
	}
	authMode, err := NormalizeAuthMode(in.AuthMode)
	if err != nil {
		return nil, err
	}
	if err := s.validateScript(in.Script); err != nil {
		return nil, err
	}
	allowedHosts, err := normalizeFunctionAllowedHosts(in.AllowedHosts)
	if err != nil {
		return nil, err
	}
	if err := s.checkNameAndRouteConflict(toolRec.Id, "", name, route, methods); err != nil {
		return nil, err
	}

	secretsMap, secretKeys, err := normalizeSecrets(in.Secrets)
	if err != nil {
		return nil, err
	}
	secretsEnc := ""
	if len(secretsMap) > 0 {
		secretsEnc, err = s.box.EncryptJSON(secretsMap)
		if err != nil {
			return nil, fmt.Errorf("encrypt function secrets: %w", err)
		}
	}

	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	debugLogs := false
	if in.DebugLogs != nil {
		debugLogs = *in.DebugLogs
	}

	col, err := s.app.FindCollectionByNameOrId(schema.ColFunctions)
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
	rec.Set("route", route)
	rec.Set("methods", methods)
	rec.Set("auth_mode", authMode)
	rec.Set("script", in.Script)
	rec.Set("script_sha256", sha256Hex(in.Script))
	rec.Set("allowed_hosts", allowedHosts)
	rec.Set("secrets_enc", secretsEnc)
	rec.Set("secrets_preview", secretKeys)
	rec.Set("timeout_seconds", s.clampTimeoutSeconds(in.TimeoutSeconds))
	rec.Set("memory_limit_mb", s.clampMemoryMB(in.MemoryLimitMB))
	rec.Set("max_http_requests", clampMaxHTTP(in.MaxHTTPRequests))
	rec.Set("rate_limit_rpm", clampRateLimitRPM(in.RateLimitRPM))
	rec.Set("debug_logs", debugLogs)
	label := actorLabelFromActor(actor)
	rec.Set("created_by", label)
	rec.Set("updated_by", label)

	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	dto := functionRecordToDTO(rec)
	return &dto, nil
}

// UpdateFunction partially updates an existing function, merging or deleting encrypted secrets.
func (s *Service) UpdateFunction(slug, idOrName string, in UpdateFunctionInput, actor *auth.Actor) (*FunctionDTO, error) {
	toolRec, err := s.requireToolManage(slug, actor)
	if err != nil {
		return nil, err
	}
	rec, err := s.findFunctionRecord(toolRec.Id, idOrName)
	if err != nil {
		return nil, err
	}
	cur := functionRecordToDTO(rec)

	name := cur.Name
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == "" || utf8.RuneCountInString(name) > 120 {
			return nil, fmt.Errorf("%w: function name must be 1-120 characters", ErrValidation)
		}
	}
	desc := cur.Description
	if in.Description != nil {
		desc = strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(desc) > 500 {
			return nil, fmt.Errorf("%w: function description cannot exceed 500 characters", ErrValidation)
		}
	}
	route := cur.Route
	if in.Route != nil {
		route, err = NormalizeRoute(*in.Route)
		if err != nil {
			return nil, err
		}
	}
	methods := cur.Methods
	if in.Methods != nil {
		methods, err = NormalizeMethods(*in.Methods)
		if err != nil {
			return nil, err
		}
	}
	authMode := cur.AuthMode
	if in.AuthMode != nil {
		authMode, err = NormalizeAuthMode(*in.AuthMode)
		if err != nil {
			return nil, err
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
		allowedHosts, err = normalizeFunctionAllowedHosts(*in.AllowedHosts)
		if err != nil {
			return nil, err
		}
	}
	if err := s.checkNameAndRouteConflict(toolRec.Id, rec.Id, name, route, methods); err != nil {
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
		merged, keys, sErr := normalizeSecrets(existingSecrets)
		if sErr != nil {
			return nil, sErr
		}
		enc := ""
		if len(merged) > 0 {
			enc, err = s.box.EncryptJSON(merged)
			if err != nil {
				return nil, fmt.Errorf("encrypt function secrets: %w", err)
			}
		}
		rec.Set("secrets_enc", enc)
		rec.Set("secrets_preview", keys)
	}

	if in.Enabled != nil {
		rec.Set("enabled", *in.Enabled)
	}
	if in.DebugLogs != nil {
		rec.Set("debug_logs", *in.DebugLogs)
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
	if in.RateLimitRPM != nil {
		rec.Set("rate_limit_rpm", clampRateLimitRPM(*in.RateLimitRPM))
	}

	rec.Set("tool_slug", toolRec.GetString("slug"))
	rec.Set("name", name)
	rec.Set("description", desc)
	rec.Set("route", route)
	rec.Set("methods", methods)
	rec.Set("auth_mode", authMode)
	rec.Set("script", script)
	rec.Set("script_sha256", sha256Hex(script))
	rec.Set("allowed_hosts", allowedHosts)
	rec.Set("updated_by", actorLabelFromActor(actor))

	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	dto := functionRecordToDTO(rec)
	return &dto, nil
}

// DeleteFunction deletes one function and its logs.
func (s *Service) DeleteFunction(slug, idOrName string, actor *auth.Actor) error {
	toolRec, err := s.requireToolManage(slug, actor)
	if err != nil {
		return err
	}
	rec, err := s.findFunctionRecord(toolRec.Id, idOrName)
	if err != nil {
		return err
	}
	s.FlushLogs()
	_, _ = s.app.DB().NewQuery(
		fmt.Sprintf("DELETE FROM %s WHERE function_id = {:fid}", schema.ColFunctionLogs),
	).Bind(dbx.Params{"fid": rec.Id}).Execute()
	return s.app.Delete(rec)
}

// DeleteToolFunctions cascade-deletes all functions and function logs for toolID.
func (s *Service) DeleteToolFunctions(toolID string) {
	if s == nil || s.app == nil || strings.TrimSpace(toolID) == "" {
		return
	}
	s.FlushLogs()
	_, _ = s.app.DB().NewQuery(
		fmt.Sprintf("DELETE FROM %s WHERE tool_id = {:tid}", schema.ColFunctionLogs),
	).Bind(dbx.Params{"tid": toolID}).Execute()
	_, _ = s.app.DB().NewQuery(
		fmt.Sprintf("DELETE FROM %s WHERE tool_id = {:tid}", schema.ColFunctions),
	).Bind(dbx.Params{"tid": toolID}).Execute()
}

// ListLogs lists recent execution logs for a tool (or a single function when fnIDOrName is non-empty).
func (s *Service) ListLogs(slug, fnIDOrName, statusFilter string, limit int, actor *auth.Actor) ([]FunctionLogDTO, error) {
	toolRec, _, err := s.requireToolView(slug, actor)
	if err != nil {
		return nil, err
	}
	s.FlushLogs()

	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	filters := []string{"tool_id = {:tid}"}
	params := dbx.Params{"tid": toolRec.Id}
	if strings.TrimSpace(fnIDOrName) != "" {
		fnRec, fErr := s.findFunctionRecord(toolRec.Id, fnIDOrName)
		if fErr != nil {
			return nil, fErr
		}
		filters = append(filters, "function_id = {:fid}")
		params["fid"] = fnRec.Id
	}
	if st := strings.ToLower(strings.TrimSpace(statusFilter)); st != "" {
		filters = append(filters, "status = {:st}")
		params["st"] = st
	}

	recs, err := s.app.FindRecordsByFilter(
		schema.ColFunctionLogs,
		strings.Join(filters, " && "),
		"-created",
		limit,
		0,
		params,
	)
	if err != nil {
		return nil, err
	}
	out := make([]FunctionLogDTO, 0, len(recs))
	for _, r := range recs {
		out = append(out, functionLogRecordToDTO(r))
	}
	return out, nil
}

// FindMatchingFunction selects the best enabled function for (toolID, reqPath, method).
// Exact route matches beat prefix wildcards; longer wildcard prefixes beat shorter ones.
func (s *Service) FindMatchingFunction(toolID, reqPath, method string) (matched *core.Record, params map[string]string, routeMatchedWrongMethod bool, allowedMethods []string, err error) {
	recs, err := s.app.FindRecordsByFilter(
		schema.ColFunctions,
		"tool_id = {:tid} && enabled = true",
		"+route",
		200,
		0,
		dbx.Params{"tid": toolID},
	)
	if err != nil {
		return nil, nil, false, nil, err
	}

	var (
		bestExact       *core.Record
		bestExactParams map[string]string
		bestWild        *core.Record
		bestWildLen     = -1
		bestWildParams  map[string]string
		wrongMethods    = map[string]struct{}{}
	)

	for _, r := range recs {
		pattern := r.GetString("route")
		ok, exact, p := MatchRoute(pattern, reqPath)
		if !ok {
			continue
		}
		var methods []string
		_ = r.UnmarshalJSONField("methods", &methods)
		if len(methods) == 0 {
			methods = []string{"POST"}
		}
		if !methodAllowed(methods, method) {
			for _, m := range methods {
				wrongMethods[m] = struct{}{}
			}
			continue
		}
		if exact {
			bestExact = r
			bestExactParams = p
			break
		}
		if len(pattern) > bestWildLen {
			bestWild = r
			bestWildLen = len(pattern)
			bestWildParams = p
		}
	}

	if bestExact != nil {
		return bestExact, bestExactParams, false, nil, nil
	}
	if bestWild != nil {
		return bestWild, bestWildParams, false, nil, nil
	}
	if len(wrongMethods) > 0 {
		list := make([]string, 0, len(wrongMethods))
		for m := range wrongMethods {
			list = append(list, m)
		}
		sort.Strings(list)
		return nil, nil, true, list, nil
	}
	return nil, nil, false, nil, ErrNotFound
}

func (s *Service) findFunctionRecord(toolID, idOrName string) (*core.Record, error) {
	key := strings.TrimSpace(idOrName)
	if key == "" {
		return nil, ErrNotFound
	}
	if rec, err := s.app.FindRecordById(schema.ColFunctions, key); err == nil && rec != nil && rec.GetString("tool_id") == toolID {
		return rec, nil
	}
	recs, err := s.app.FindRecordsByFilter(schema.ColFunctions, "tool_id = {:tid}", "", 200, 0, dbx.Params{"tid": toolID})
	if err != nil {
		return nil, err
	}
	for _, r := range recs {
		if strings.EqualFold(strings.TrimSpace(r.GetString("name")), key) {
			return r, nil
		}
	}
	return nil, fmt.Errorf("%w: function %q not found", ErrNotFound, key)
}

func (s *Service) checkNameAndRouteConflict(toolID, excludeID, name, route string, methods []string) error {
	recs, err := s.app.FindRecordsByFilter(schema.ColFunctions, "tool_id = {:tid}", "", 200, 0, dbx.Params{"tid": toolID})
	if err != nil {
		return err
	}
	methodSet := make(map[string]struct{}, len(methods))
	for _, m := range methods {
		methodSet[strings.ToUpper(m)] = struct{}{}
	}
	for _, r := range recs {
		if r.Id == excludeID {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(r.GetString("name")), name) {
			return fmt.Errorf("%w: 函数名称 %q 在当前应用中已存在", ErrConflict, name)
		}
		if r.GetString("route") == route {
			var existingMethods []string
			_ = r.UnmarshalJSONField("methods", &existingMethods)
			for _, em := range existingMethods {
				if _, overlap := methodSet[strings.ToUpper(em)]; overlap {
					return fmt.Errorf("%w: 路由 %s (%s) 已被函数 %q 占用", ErrConflict, route, strings.ToUpper(em), r.GetString("name"))
				}
			}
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
		return int(s.defaultTimeout / time.Second)
	}
	if v < 1 {
		return 1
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

func clampRateLimitRPM(v int) int {
	if v <= 0 {
		return DefaultRateLimitRPM
	}
	if v > MaxRateLimitRPM {
		return MaxRateLimitRPM
	}
	return v
}

func normalizeFunctionAllowedHosts(raw []string) ([]string, error) {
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
	if len(out) > MaxSecretsPerFn {
		return nil, nil, fmt.Errorf("%w: 每个函数最多配置 %d 个密钥", ErrValidation, MaxSecretsPerFn)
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

func functionRecordToDTO(r *core.Record) FunctionDTO {
	var methods []string
	_ = r.UnmarshalJSONField("methods", &methods)
	if len(methods) == 0 {
		methods = []string{"POST"}
	}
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
	return FunctionDTO{
		ID:              r.Id,
		ToolID:          r.GetString("tool_id"),
		ToolSlug:        r.GetString("tool_slug"),
		WorkspaceID:     r.GetString("workspace_id"),
		Name:            r.GetString("name"),
		Description:     r.GetString("description"),
		Enabled:         r.GetBool("enabled"),
		Route:           r.GetString("route"),
		Methods:         methods,
		AuthMode:        r.GetString("auth_mode"),
		Script:          r.GetString("script"),
		ScriptSHA256:    r.GetString("script_sha256"),
		AllowedHosts:    hosts,
		SecretsPreview:  preview,
		TimeoutSeconds:  r.GetInt("timeout_seconds"),
		MemoryLimitMB:   r.GetInt("memory_limit_mb"),
		MaxHTTPRequests: r.GetInt("max_http_requests"),
		RateLimitRPM:    r.GetInt("rate_limit_rpm"),
		DebugLogs:       r.GetBool("debug_logs"),
		CreatedBy:       r.GetString("created_by"),
		UpdatedBy:       r.GetString("updated_by"),
		LastInvokedAt:   r.GetString("last_invoked_at"),
		LastStatus:      r.GetString("last_status"),
		LastError:       r.GetString("last_error"),
		LastDurationMs:  int64(r.GetInt("last_duration_ms")),
		Created:         r.GetDateTime("created").String(),
		Updated:         r.GetDateTime("updated").String(),
	}
}

func functionLogRecordToDTO(r *core.Record) FunctionLogDTO {
	return FunctionLogDTO{
		ID:           r.Id,
		FunctionID:   r.GetString("function_id"),
		FunctionName: r.GetString("function_name"),
		ToolID:       r.GetString("tool_id"),
		ToolSlug:     r.GetString("tool_slug"),
		Route:        r.GetString("route"),
		Method:       r.GetString("method"),
		Status:       r.GetString("status"),
		HTTPStatus:   r.GetInt("http_status"),
		DurationMs:   int64(r.GetInt("duration_ms")),
		MemoryPeakKB: int64(r.GetInt("memory_peak_kb")),
		HTTPRequests: r.GetInt("http_requests"),
		Streamed:     r.GetBool("streamed"),
		Logs:         r.GetString("logs"),
		Error:        r.GetString("error"),
		TriggeredBy:  r.GetString("triggered_by"),
		Created:      r.GetDateTime("created").String(),
	}
}

// Keep service import anchored for future runtime integration.
var _ = service.IsHardBlockedPrivateHost

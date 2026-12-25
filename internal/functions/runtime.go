package functions

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/netguard"
	"github.com/Sivan757/toolbay/internal/sandboxjs"
	"github.com/Sivan757/toolbay/internal/service"
)

var blockedFunctionRespHeaders = map[string]struct{}{
	"set-cookie":                          {},
	"set-cookie2":                         {},
	"content-security-policy":             {},
	"content-security-policy-report-only": {},
	"strict-transport-security":           {},
	"x-frame-options":                     {},
	"transfer-encoding":                   {},
	"content-length":                      {},
	"connection":                          {},
	"keep-alive":                          {},
	"access-control-allow-origin":         {},
	"access-control-allow-credentials":    {},
}

func (s *Service) effectivePrivateHostSet(toolRec *core.Record) map[string]struct{} {
	if s.access == nil || toolRec == nil {
		return nil
	}
	hosts := s.access.ResolveEffectivePrivateHosts(toolRec.GetString("workspace_id"))
	filtered := netguard.FilterPrivateHostAllowlist(hosts)
	if len(filtered) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(filtered))
	for _, h := range filtered {
		set[h] = struct{}{}
	}
	return set
}

func (s *Service) makeConnResolver(toolRec *core.Record) sandboxjs.ConnResolver {
	if s.connections == nil || toolRec == nil {
		return nil
	}
	return func(name string) (*sandboxjs.ConnSpec, error) {
		resolved, err := s.connections.ResolveConnectionForTool(toolRec, name)
		if err != nil {
			return nil, err
		}
		allowPrivate := false
		targetURL := resolved.BaseURL
		if targetURL == "" {
			targetURL = resolved.EndpointURL
		}
		if parsed, pErr := url.Parse(targetURL); pErr == nil {
			host := strings.ToLower(strings.TrimRight(strings.TrimSpace(parsed.Hostname()), "."))
			if host != "" && !netguard.IsHardBlockedAllowlistHost(host) && s.access != nil {
				var pool []string
				if resolved.Scope == "platform" {
					pool = netguard.FilterPrivateHostAllowlist(s.access.GetJobsPrivateHostAllowlist())
				} else {
					pool = netguard.FilterPrivateHostAllowlist(s.access.ResolveEffectivePrivateHosts(toolRec.GetString("workspace_id")))
				}
				for _, allowed := range pool {
					if allowed == host {
						allowPrivate = true
						break
					}
				}
			}
		}
		return &sandboxjs.ConnSpec{
			Name:         resolved.Name,
			ProviderType: resolved.ProviderType,
			BaseURL:      resolved.BaseURL,
			EndpointURL:  resolved.EndpointURL,
			DefaultModel: resolved.DefaultModel,
			Protocol:     resolved.Protocol,
			Headers:      resolved.Headers,
			AuthHeaders:  resolved.AuthHeaders,
			SecretValues: resolved.SecretValues,
			AllowPrivate: allowPrivate,
		}, nil
	}
}

func buildRequestContext(fnRoute string, req InvokeRequest, input any, hasInput bool, actionName string) *sandboxjs.RequestContext {
	headers := make(map[string]string, len(req.Headers))
	for k, v := range req.Headers {
		headers[strings.ToLower(strings.TrimSpace(k))] = v
	}
	params := req.Params
	if params == nil {
		params = map[string]string{}
	}
	query := req.Query
	if query == nil {
		query = map[string]string{}
	}

	var bodyStr string
	var bodyB64 string
	if len(req.Body) > 0 {
		if utf8.Valid(req.Body) {
			bodyStr = string(req.Body)
		} else {
			bodyB64 = base64.StdEncoding.EncodeToString(req.Body)
		}
	}

	var actorMap map[string]any
	if req.Actor != nil {
		actorMap = map[string]any{
			"id":           req.Actor.ID,
			"email":        req.Actor.Email,
			"name":         req.Actor.Name,
			"handle":       req.Actor.Handle,
			"role":         req.Actor.Role,
			"is_admin":     req.Actor.IsAdmin,
			"workspace_id": req.Actor.WorkspaceID,
		}
	}
	var visitorMap map[string]any
	if req.Visitor != nil {
		visitorMap = map[string]any{
			"id":     req.Visitor.ID,
			"name":   req.Visitor.Name,
			"handle": req.Visitor.Handle,
			"avatar": req.Visitor.Avatar,
		}
	}

	return &sandboxjs.RequestContext{
		Method:     req.Method,
		Path:       req.Path,
		Route:      fnRoute,
		Params:     params,
		Query:      query,
		Headers:    headers,
		Body:       bodyStr,
		BodyBase64: bodyB64,
		BodyBytes:  len(req.Body),
		Actor:      actorMap,
		Visitor:    visitorMap,
		ClientIP:   req.ClientIP,
		Action:     actionName,
		Input:      input,
		HasInput:   hasInput,
	}
}

// InvokeHTTP executes a matched request function on /_fn/... and writes either a standard HTTP response
// or a two-stage Go-native zero-copy stream (after destroying the Wasm instance and releasing the pool slot).
func (s *Service) InvokeHTTP(
	ctx context.Context,
	toolRec *core.Record,
	fnRec *core.Record,
	req InvokeRequest,
	w http.ResponseWriter,
) {
	if !s.enabled {
		writeFnJSONError(w, http.StatusServiceUnavailable, "functions runtime disabled")
		return
	}
	rpm := clampRateLimitRPM(fnRec.GetInt("rate_limit_rpm"))
	if !s.rpm.Allow(fnRec.Id, rpm, s.now()) {
		writeFnJSONError(w, http.StatusTooManyRequests, "function rate limit exceeded")
		return
	}

	release, err := s.pool.AcquireTimeout(ctx, 2*time.Second)
	if err != nil {
		writeFnJSONError(w, http.StatusServiceUnavailable, "functions runtime busy, please retry")
		return
	}

	// Stage 1: Execute QuickJS inside a bounded, isolated per-request Wasm instance.
	execRes, bridge := s.runFunctionRecord(ctx, toolRec, fnRec, req, false, nil, false, "")
	// Release realtime Wasm concurrency slot IMMEDIATELY (Wasm instance is already closed inside Engine.Run).
	release()

	triggeredBy := resolveTriggeredBy(req)

	// Stage 2 (Streaming handoff): Wasm is already destroyed; forward stream natively via Go StreamProxy.
	if execRes.Status == sandboxjs.StatusSuccess && execRes.ProxyStream != nil {
		w.Header().Set("X-Accel-Buffering", "no")
		streamRes, streamErr := s.streamProxy.Forward(ctx, w, execRes.ProxyStream)
		logStatus := StatusStreamed
		errText := ""
		httpStatus := streamRes.StatusCode
		if httpStatus == 0 {
			httpStatus = http.StatusBadGateway
		}
		if streamErr != nil && !streamRes.ClientClosed {
			if streamRes.TimedOutIdle || streamRes.TimedOutMax {
				logStatus = StatusTimeout
			} else {
				logStatus = StatusError
			}
			errText = bridge.Redact(streamErr.Error())
			if !streamRes.HeadersSent {
				code := http.StatusBadGateway
				if streamRes.TimedOutIdle || streamRes.TimedOutMax {
					code = http.StatusGatewayTimeout
				}
				httpStatus = code
				writeFnJSONError(w, code, errText)
			}
		}
		totalDur := execRes.DurationMs + streamRes.DurationMs
		s.enqueueLog(fnRec, toolRec, req, logStatus, httpStatus, totalDur, execRes.MemoryPeakKB, execRes.HTTPRequests, true, execRes.Logs, errText, triggeredBy)
		return
	}

	// Non-streaming response path.
	if execRes.Status != sandboxjs.StatusSuccess {
		httpStatus, logStatus := mapExecFailureToHTTP(execRes.Status)
		errMsg := execRes.Error
		if errMsg == "" {
			errMsg = "function execution failed"
		}
		s.enqueueLog(fnRec, toolRec, req, logStatus, httpStatus, execRes.DurationMs, execRes.MemoryPeakKB, execRes.HTTPRequests, false, execRes.Logs, errMsg, triggeredBy)
		writeFnJSONError(w, httpStatus, errMsg)
		return
	}

	httpStatus, respHeaders, bodyBytes := decodeFunctionHTTPResponse(execRes.ResultJSON)
	for k, v := range respHeaders {
		if _, blocked := blockedFunctionRespHeaders[strings.ToLower(strings.TrimSpace(k))]; blocked {
			continue
		}
		w.Header().Set(k, v)
	}
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(httpStatus)
	if req.Method != http.MethodHead && len(bodyBytes) > 0 {
		_, _ = w.Write(bodyBytes)
	}

	s.enqueueLog(fnRec, toolRec, req, StatusOK, httpStatus, execRes.DurationMs, execRes.MemoryPeakKB, execRes.HTTPRequests, false, execRes.Logs, "", triggeredBy)
}

// TestFunction runs a function inline via POST /api/toolbay/tools/{slug}/functions/{id}/test.
// When the function returns ctx.proxyStream, ONLY a secret-free RedactedStreamDirectivePreview is returned.
func (s *Service) TestFunction(ctx context.Context, slug, idOrName string, in FunctionTestInput, actor *auth.Actor) (*FunctionTestResultDTO, error) {
	if !s.enabled {
		return nil, fmt.Errorf("%w: 请求函数运行时已禁用", ErrForbidden)
	}
	toolRec, err := s.requireToolManage(slug, actor)
	if err != nil {
		return nil, err
	}
	fnRec, err := s.findFunctionRecord(toolRec.Id, idOrName)
	if err != nil {
		return nil, err
	}

	method := strings.ToUpper(strings.TrimSpace(in.Method))
	if method == "" {
		var methods []string
		_ = fnRec.UnmarshalJSONField("methods", &methods)
		if len(methods) > 0 {
			method = methods[0]
		} else {
			method = http.MethodPost
		}
	}
	reqPath := strings.TrimSpace(in.Path)
	if reqPath == "" {
		reqPath = fnRec.GetString("route")
	}
	_, _, params := MatchRoute(fnRec.GetString("route"), reqPath)

	var bodyBytes []byte
	if in.JSON != nil {
		b, mErr := json.Marshal(in.JSON)
		if mErr != nil {
			return nil, fmt.Errorf("%w: invalid json body: %v", ErrValidation, mErr)
		}
		bodyBytes = b
	} else if in.Body != "" {
		bodyBytes = []byte(in.Body)
	}

	release, err := s.pool.AcquireTimeout(ctx, 2*time.Second)
	if err != nil {
		return nil, fmt.Errorf("functions runtime busy: %w", err)
	}
	defer release()

	invokeReq := InvokeRequest{
		Method:    method,
		Path:      reqPath,
		Params:    params,
		Query:     in.Query,
		Headers:   in.Headers,
		Body:      bodyBytes,
		Actor:     actor,
		Triggered: "test",
		DryRun:    in.DryRun,
	}

	execRes, bridge := s.runFunctionRecord(ctx, toolRec, fnRec, invokeReq, false, nil, false, "")

	if execRes.Status == sandboxjs.StatusSuccess && execRes.ProxyStream != nil {
		summary := execRes.ProxyStream.RedactedSummary(bridge.Redact)
		return &FunctionTestResultDTO{
			Status:     StatusStreamed,
			HTTPStatus: http.StatusOK,
			Headers:    map[string]string{"x-toolbay-stream": "directive"},
			StreamDirective: &RedactedStreamDirectivePreview{
				URL:           summary.URL,
				Method:        summary.Method,
				Mode:          summary.Mode,
				HeaderNames:   summary.HeaderNames,
				TimeoutMs:     int(summary.TimeoutMs),
				IdleTimeoutMs: int(summary.IdleTimeoutMs),
			},
			DurationMs:   execRes.DurationMs,
			MemoryPeakKB: execRes.MemoryPeakKB,
			HTTPRequests: execRes.HTTPRequests,
			Logs:         execRes.Logs,
		}, nil
	}

	if execRes.Status != sandboxjs.StatusSuccess {
		httpStatus, fnStatus := mapExecFailureToHTTP(execRes.Status)
		return &FunctionTestResultDTO{
			Status:       fnStatus,
			HTTPStatus:   httpStatus,
			Headers:      map[string]string{},
			DurationMs:   execRes.DurationMs,
			MemoryPeakKB: execRes.MemoryPeakKB,
			HTTPRequests: execRes.HTTPRequests,
			Logs:         execRes.Logs,
			Error:        execRes.Error,
		}, nil
	}

	httpStatus, respHeaders, respBody := decodeFunctionHTTPResponse(execRes.ResultJSON)
	var parsedJSON any
	if len(respBody) > 0 {
		_ = json.Unmarshal(respBody, &parsedJSON)
	}
	return &FunctionTestResultDTO{
		Status:       StatusOK,
		HTTPStatus:   httpStatus,
		Headers:      respHeaders,
		Body:         string(respBody),
		JSON:         parsedJSON,
		DurationMs:   execRes.DurationMs,
		MemoryPeakKB: execRes.MemoryPeakKB,
		HTTPRequests: execRes.HTTPRequests,
		Logs:         execRes.Logs,
	}, nil
}

// ExecuteScriptAction satisfies service.ScriptActionExecutor for `kind: "script"` actions in toolbay.api.json
// and /mcp/{slug} Streamable HTTP tool invocations.
func (s *Service) ExecuteScriptAction(ctx context.Context, req service.ScriptActionRequest) (map[string]any, error) {
	if !s.enabled {
		return nil, fmt.Errorf("%w: 请求函数运行时已禁用", ErrForbidden)
	}
	if req.ToolRec == nil {
		return nil, ErrNotFound
	}
	release, err := s.pool.AcquireTimeout(ctx, 2*time.Second)
	if err != nil {
		return nil, fmt.Errorf("functions runtime busy: %w", err)
	}
	defer release()

	var (
		script       string
		allowedHosts []string
		secrets      map[string]string
		timeoutSec   int
		memMB        int
		maxHTTP      = DefaultHTTPRequests
		fnRec        *core.Record
	)

	if strings.TrimSpace(req.Action.Function) != "" {
		rec, fErr := s.findFunctionRecord(req.ToolRec.Id, req.Action.Function)
		if fErr != nil {
			return nil, fmt.Errorf("%w: script action references unknown function %q", ErrNotFound, req.Action.Function)
		}
		if !rec.GetBool("enabled") {
			return nil, fmt.Errorf("%w: referenced function %q is disabled", ErrForbidden, rec.GetString("name"))
		}
		fnRec = rec
		script = rec.GetString("script")
		_ = rec.UnmarshalJSONField("allowed_hosts", &allowedHosts)
		secrets, err = s.decryptSecrets(rec)
		if err != nil {
			return nil, fmt.Errorf("decrypt function secrets: %w", err)
		}
		timeoutSec = s.clampTimeoutSeconds(rec.GetInt("timeout_seconds"))
		memMB = s.clampMemoryMB(rec.GetInt("memory_limit_mb"))
		maxHTTP = clampMaxHTTP(rec.GetInt("max_http_requests"))
	} else {
		script = req.Action.Script
		allowedHosts = req.Action.AllowedHosts
		secrets = map[string]string{}
		timeoutSec = s.clampTimeoutSeconds(req.Action.TimeoutSeconds)
		memMB = s.clampMemoryMB(req.Action.MemoryLimitMB)
	}

	inputBytes, _ := json.Marshal(req.Input)
	invReq := InvokeRequest{
		Method:    http.MethodPost,
		Path:      "/actions/" + req.Action.Name,
		Body:      inputBytes,
		Actor:     req.Actor,
		Triggered: "action",
	}

	meta := sandboxjs.ExecMeta{
		RunID:                req.Action.Name,
		RunName:              req.Action.Name,
		ScriptName:           "action_" + req.Action.Name + ".js",
		ToolSlug:             req.ToolRec.GetString("slug"),
		ActorLabel:           req.ActorLabel,
		TriggerSource:        "action",
		ReadOnly:             req.Action.ReadOnly,
		AllowedHosts:         allowedHosts,
		PrivateHostAllowlist: s.effectivePrivateHostSet(req.ToolRec),
		Secrets:              secrets,
		MaxHTTPRequests:      maxHTTP,
		Request:              buildRequestContext("/actions/"+req.Action.Name, invReq, req.Input, true, req.Action.Name),
		Input:                req.Input,
		HasInput:             true,
		ConnResolver:         s.makeConnResolver(req.ToolRec),
		HTTPTransport:        s.httpTransport,
	}
	bridge := sandboxjs.NewHostBridge(meta, s.data)
	execRes := s.engine.Run(ctx, script, memMB, time.Duration(timeoutSec)*time.Second, bridge)

	if fnRec != nil {
		st := StatusOK
		if execRes.Status != sandboxjs.StatusSuccess {
			_, st = mapExecFailureToHTTP(execRes.Status)
		}
		s.enqueueLog(fnRec, req.ToolRec, invReq, st, 200, execRes.DurationMs, execRes.MemoryPeakKB, execRes.HTTPRequests, false, execRes.Logs, execRes.Error, req.ActorLabel)
	}

	if execRes.Status != sandboxjs.StatusSuccess {
		return nil, fmt.Errorf("script action %q failed (%s): %s", req.Action.Name, execRes.Status, execRes.Error)
	}
	if m, ok := execRes.ResultJSON.(map[string]any); ok {
		return m, nil
	}
	return map[string]any{"value": execRes.ResultJSON}, nil
}

// ExecuteGatewayFunction executes an MCP Gateway list_function or call_function hook on toolRec.
func (s *Service) ExecuteGatewayFunction(ctx context.Context, toolRec *core.Record, fnRef string, payload map[string]any, actor *auth.Actor) (any, error) {
	if !s.enabled || toolRec == nil {
		return nil, ErrForbidden
	}
	fnRec, err := s.findFunctionRecord(toolRec.Id, fnRef)
	if err != nil {
		return nil, err
	}
	if !fnRec.GetBool("enabled") {
		return nil, fmt.Errorf("%w: gateway function %q is disabled", ErrForbidden, fnRec.GetString("name"))
	}
	release, err := s.pool.AcquireTimeout(ctx, 2*time.Second)
	if err != nil {
		return nil, fmt.Errorf("functions runtime busy: %w", err)
	}
	defer release()

	bodyBytes, _ := json.Marshal(payload)
	invReq := InvokeRequest{
		Method:    http.MethodPost,
		Path:      fnRec.GetString("route"),
		Body:      bodyBytes,
		Actor:     actor,
		Triggered: "mcp_gateway",
	}
	execRes, _ := s.runFunctionRecord(ctx, toolRec, fnRec, invReq, false, payload, true, "mcp_gateway")
	if execRes.Status != sandboxjs.StatusSuccess {
		return nil, fmt.Errorf("mcp gateway function %q failed: %s", fnRef, execRes.Error)
	}
	// Unwrap { json: ... } response envelopes if script used ctx.res.json(...)
	if m, ok := execRes.ResultJSON.(map[string]any); ok {
		if jv, hasJSON := m["json"]; hasJSON {
			return jv, nil
		}
	}
	return execRes.ResultJSON, nil
}

func (s *Service) runFunctionRecord(
	ctx context.Context,
	toolRec *core.Record,
	fnRec *core.Record,
	req InvokeRequest,
	readOnly bool,
	input any,
	hasInput bool,
	actionName string,
) (sandboxjs.ExecResult, *sandboxjs.HostBridge) {
	secrets, decErr := s.decryptSecrets(fnRec)
	if decErr != nil {
		return sandboxjs.ExecResult{Status: sandboxjs.StatusFailed, Error: "密钥解密失败: " + decErr.Error()}, nil
	}
	var allowedHosts []string
	_ = fnRec.UnmarshalJSONField("allowed_hosts", &allowedHosts)

	timeout := time.Duration(s.clampTimeoutSeconds(fnRec.GetInt("timeout_seconds"))) * time.Second
	memMB := s.clampMemoryMB(fnRec.GetInt("memory_limit_mb"))
	maxHTTP := clampMaxHTTP(fnRec.GetInt("max_http_requests"))

	meta := sandboxjs.ExecMeta{
		RunID:                fnRec.Id,
		RunName:              fnRec.GetString("name"),
		ScriptName:           "fn_" + fnRec.GetString("name") + ".js",
		ToolSlug:             toolRec.GetString("slug"),
		ActorLabel:           resolveTriggeredBy(req),
		TriggerSource:        req.Triggered,
		DryRun:               req.DryRun,
		ReadOnly:             readOnly,
		AllowedHosts:         allowedHosts,
		PrivateHostAllowlist: s.effectivePrivateHostSet(toolRec),
		Secrets:              secrets,
		MaxHTTPRequests:      maxHTTP,
		Request:              buildRequestContext(fnRec.GetString("route"), req, input, hasInput, actionName),
		Input:                input,
		HasInput:             hasInput,
		ConnResolver:         s.makeConnResolver(toolRec),
		HTTPTransport:        s.httpTransport,
	}
	bridge := sandboxjs.NewHostBridge(meta, s.data)
	res := s.engine.Run(ctx, fnRec.GetString("script"), memMB, timeout, bridge)
	return res, bridge
}

func (s *Service) enqueueLog(
	fnRec *core.Record,
	toolRec *core.Record,
	req InvokeRequest,
	status string,
	httpStatus int,
	durationMs int64,
	memoryPeakKB int64,
	httpRequests int,
	streamed bool,
	logs string,
	errText string,
	triggeredBy string,
) {
	persist := fnRec.GetBool("debug_logs") ||
		status != StatusOK ||
		durationMs >= SlowLogThresholdMs ||
		streamed
	s.logBuf.Enqueue(bufferedLogEntry{
		FunctionID:   fnRec.Id,
		FunctionName: fnRec.GetString("name"),
		ToolID:       toolRec.Id,
		ToolSlug:     toolRec.GetString("slug"),
		Route:        req.Path,
		Method:       req.Method,
		Status:       status,
		HTTPStatus:   httpStatus,
		DurationMs:   durationMs,
		MemoryPeakKB: memoryPeakKB,
		HTTPRequests: httpRequests,
		Streamed:     streamed,
		Logs:         logs,
		Error:        errText,
		TriggeredBy:  triggeredBy,
		InvokedAt:    s.now().Format(time.RFC3339),
		PersistLog:   persist,
	})
}

func mapExecFailureToHTTP(st sandboxjs.ExecStatus) (httpStatus int, logStatus string) {
	switch st {
	case sandboxjs.StatusTimeout:
		return http.StatusGatewayTimeout, StatusTimeout
	case sandboxjs.StatusOOM:
		return http.StatusServiceUnavailable, StatusOOM
	default:
		return http.StatusInternalServerError, StatusError
	}
}

func decodeFunctionHTTPResponse(result any) (status int, headers map[string]string, body []byte) {
	status = http.StatusOK
	headers = map[string]string{}

	if m, ok := result.(map[string]any); ok {
		_, hasStatus := m["status"]
		_, hasHeaders := m["headers"]
		_, hasJSON := m["json"]
		_, hasText := m["text"]
		_, hasBody := m["body"]
		if hasStatus || hasHeaders || hasJSON || hasText || hasBody {
			if rawSt, okSt := m["status"]; okSt {
				switch v := rawSt.(type) {
				case float64:
					if v >= 100 && v <= 599 {
						status = int(v)
					}
				case int:
					if v >= 100 && v <= 599 {
						status = v
					}
				}
			}
			if rawHdrs, okH := m["headers"].(map[string]any); okH {
				for k, v := range rawHdrs {
					if v != nil {
						headers[k] = fmt.Sprint(v)
					}
				}
			}
			switch {
			case hasJSON:
				if !hasHeaderKeyCI(headers, "content-type") {
					headers["Content-Type"] = "application/json; charset=utf-8"
				}
				body, _ = json.Marshal(m["json"])
				return status, headers, body
			case hasText:
				if !hasHeaderKeyCI(headers, "content-type") {
					headers["Content-Type"] = "text/plain; charset=utf-8"
				}
				body = []byte(fmt.Sprint(m["text"]))
				return status, headers, body
			case hasBody:
				if !hasHeaderKeyCI(headers, "content-type") {
					headers["Content-Type"] = "text/plain; charset=utf-8"
				}
				body = []byte(fmt.Sprint(m["body"]))
				return status, headers, body
			default:
				return status, headers, nil
			}
		}
	}

	headers["Content-Type"] = "application/json; charset=utf-8"
	if result == nil {
		return status, headers, []byte("null")
	}
	body, _ = json.Marshal(result)
	return status, headers, body
}

func hasHeaderKeyCI(headers map[string]string, key string) bool {
	for k := range headers {
		if strings.EqualFold(k, key) {
			return true
		}
	}
	return false
}

func resolveTriggeredBy(req InvokeRequest) string {
	if req.Actor != nil {
		return actorLabelFromActor(req.Actor)
	}
	if req.Visitor != nil {
		if req.Visitor.Handle != "" {
			return "visitor:" + req.Visitor.Handle
		}
		if req.Visitor.Name != "" {
			return "visitor:" + req.Visitor.Name
		}
		return "visitor:" + req.Visitor.ID
	}
	if req.Triggered != "" {
		return req.Triggered
	}
	return "public"
}

func writeFnJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// Keep errors import anchored cleanly.
var _ = errors.Is

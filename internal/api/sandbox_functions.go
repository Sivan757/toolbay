package api

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/functions"
	"github.com/Sivan757/toolbay/internal/service"
)

const maxFunctionRequestBodyBytes = 2 * 1024 * 1024

func setFunctionCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-ToolBay-Token, X-ToolBay-API-Key, Accept, Mcp-Session-Id")
}

func (h *sandboxHandler) handleFunction(w http.ResponseWriter, r *http.Request) {
	setFunctionCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if h.svc == nil || h.fnSvc == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "functions runtime unavailable")
		return
	}

	rawTail := strings.TrimPrefix(r.URL.Path, "/_fn/")
	var (
		slug  string
		route string
	)
	if hostSlug, ok := h.extractWildcardSlug(r.Host); ok {
		// Strict wildcard/custom-domain isolation: ALWAYS pin target tool to hostSlug.
		slug = hostSlug
		trimmedTail := strings.TrimLeft(rawTail, "/")
		if trimmedTail == hostSlug {
			route = "/"
		} else if strings.HasPrefix(trimmedTail, hostSlug+"/") {
			route = "/" + strings.TrimPrefix(trimmedTail, hostSlug+"/")
		} else {
			route = "/" + trimmedTail
		}
	} else {
		trimmedTail := strings.TrimLeft(rawTail, "/")
		if trimmedTail == "" {
			writeJSONError(w, http.StatusNotFound, "missing tool slug in function path")
			return
		}
		parts := strings.SplitN(trimmedTail, "/", 2)
		slug = strings.ToLower(strings.TrimSpace(parts[0]))
		if slug == "" {
			writeJSONError(w, http.StatusNotFound, "missing tool slug in function path")
			return
		}
		if len(parts) == 2 {
			route = "/" + strings.TrimLeft(parts[1], "/")
		} else {
			route = "/"
		}
	}

	toolRec, err := h.svc.FindToolRecord(slug)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "tool not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to look up tool")
		return
	}
	normSlug := toolRec.GetString("slug")
	if service.EffectiveLifecycle(toolRec) == service.LifecycleOffline {
		writeJSONError(w, http.StatusGone, "此应用已下线")
		return
	}

	fnRec, params, wrongMethod, allowedMethods, err := h.fnSvc.FindMatchingFunction(toolRec.Id, route, r.Method)
	if err != nil {
		if errors.Is(err, functions.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "function route not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to match function route")
		return
	}
	if wrongMethod {
		if len(allowedMethods) > 0 {
			w.Header().Set("Allow", strings.Join(allowedMethods, ", "))
		}
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed for function route")
		return
	}

	// Enforce function auth_mode strictly; NEVER confuse unprivileged embed X-ToolBay-Token with tb_... API tokens.
	var (
		actor   *auth.Actor
		visitor *service.VisitorIdentity
	)
	authMode := strings.ToLower(strings.TrimSpace(fnRec.GetString("auth_mode")))
	switch authMode {
	case functions.AuthModePublic:
		// Public mode allows unauthenticated callers (e.g. external webhooks with ctx.crypto verification),
		// while still opportunistically attaching verified visitor identity if present.
		visitor = h.extractVisitorIdentity(r, normSlug)

	case functions.AuthModeVisitor:
		visitor = h.extractVisitorIdentity(r, normSlug)
		if visitor == nil {
			writeJSONError(w, http.StatusUnauthorized, "visitor authentication required (ToolBay.auth.login)")
			return
		}

	case functions.AuthModeWorkspace:
		resolved, authErr := h.resolveSandboxActor(r)
		if authErr != nil || resolved == nil {
			writeJSONError(w, http.StatusUnauthorized, "workspace authentication required (Bearer JWT or tb_... token)")
			return
		}
		if !h.svc.CanViewTool(resolved, toolRec) {
			writeJSONError(w, http.StatusForbidden, "forbidden: actor does not belong to this tool's workspace")
			return
		}
		actor = resolved

	case functions.AuthModeToken:
		rawTok := ExtractAPIToken(r)
		if rawTok == "" {
			writeJSONError(w, http.StatusUnauthorized, "ToolBay API token (tb_...) required")
			return
		}
		resolved, tokErr := h.svc.ValidateAPIToken(rawTok)
		if tokErr != nil || resolved == nil {
			writeJSONError(w, http.StatusUnauthorized, "invalid or expired ToolBay API token")
			return
		}
		if !h.svc.CanViewTool(resolved, toolRec) {
			writeJSONError(w, http.StatusForbidden, "forbidden: token lacks access to this tool")
			return
		}
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			if !resolved.HasScope("data:read") && !resolved.HasScope("read") && !resolved.HasScope("deploy") {
				writeJSONError(w, http.StatusForbidden, "forbidden: token missing data:read scope")
				return
			}
		} else {
			if !resolved.HasScope("data:write") && !resolved.HasScope("deploy") {
				writeJSONError(w, http.StatusForbidden, "forbidden: token missing data:write or deploy scope")
				return
			}
		}
		actor = resolved

	default:
		writeJSONError(w, http.StatusForbidden, "unsupported function auth_mode")
		return
	}

	var bodyBytes []byte
	if r.Body != nil {
		readBuf, readErr := io.ReadAll(io.LimitReader(r.Body, maxFunctionRequestBodyBytes+1))
		if readErr != nil {
			writeJSONError(w, http.StatusBadRequest, "failed to read request body")
			return
		}
		if len(readBuf) > maxFunctionRequestBodyBytes {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "request body exceeds 2 MiB limit")
			return
		}
		bodyBytes = readBuf
	}

	queryMap := make(map[string]string, len(r.URL.Query()))
	for k, vals := range r.URL.Query() {
		if len(vals) > 0 {
			queryMap[k] = vals[0]
		}
	}
	headerMap := make(map[string]string, len(r.Header))
	for k, vals := range r.Header {
		if len(vals) == 0 {
			continue
		}
		lk := strings.ToLower(k)
		joined := strings.Join(vals, ", ")
		// Strip Cookie and ToolBay credentials from script-visible request headers to prevent credential exfiltration.
		if lk == "cookie" || lk == "x-toolbay-token" || lk == "x-toolbay-api-key" {
			continue
		}
		if lk == "authorization" {
			if authMode == functions.AuthModeWorkspace || authMode == functions.AuthModeToken {
				continue
			}
			lowerVal := strings.ToLower(strings.TrimSpace(joined))
			if strings.HasPrefix(lowerVal, "bearer tb_") {
				continue
			}
		}
		headerMap[lk] = joined
	}

	invokeReq := functions.InvokeRequest{
		Method:    r.Method,
		Path:      route,
		Params:    params,
		Query:     queryMap,
		Headers:   headerMap,
		Body:      bodyBytes,
		Actor:     actor,
		Visitor:   visitor,
		ClientIP:  ClientIP(r),
		Triggered: "http",
	}

	// Extend write deadline cleanly for streaming responses up to StreamMaxDuration + buffer.
	streamCap := h.fnSvc.StreamMaxDuration() + 15*time.Second
	if rc := http.NewResponseController(w); rc != nil {
		_ = rc.SetWriteDeadline(time.Now().Add(streamCap))
	}

	h.fnSvc.InvokeHTTP(r.Context(), toolRec, fnRec, invokeReq, w)
}

func (h *sandboxHandler) resolveSandboxActor(r *http.Request) (*auth.Actor, error) {
	if raw := ExtractAPIToken(r); raw != "" {
		return h.svc.ValidateAPIToken(raw)
	}
	if jwt := ExtractBearerJWT(r); jwt != "" && h.authProvider != nil {
		return h.authProvider.VerifyJWT(r.Context(), jwt)
	}
	return nil, errors.New("missing credentials")
}

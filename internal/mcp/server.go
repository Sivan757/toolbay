package mcp

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/Sivan757/toolbay/internal/api"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/errcode"
	"github.com/Sivan757/toolbay/internal/notify"
	"github.com/Sivan757/toolbay/internal/service"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id,omitempty"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// RouteOptions configures optional MCP Gateway capabilities when mounting MCP routes.
type RouteOptions struct {
	NotifyService         *notify.Service
	GatewayFunctionRunner GatewayFunctionRunner
}

// RegisterMCPRoutes mounts the global Streamable HTTP MCP endpoint at /mcp
// and per-app semantic MCP endpoints at /mcp/{slug}.
func RegisterMCPRoutes(
	r *router.Router[*core.RequestEvent],
	svc *service.Service,
	authProvider *auth.Provider,
	cfg *config.Config,
) {
	RegisterMCPRoutesWithOptions(r, svc, authProvider, cfg, RouteOptions{})
}

// RegisterMCPRoutesWithOptions mounts MCP endpoints with optional MCP Gateway upstream & script hooks.
func RegisterMCPRoutesWithOptions(
	r *router.Router[*core.RequestEvent],
	svc *service.Service,
	authProvider *auth.Provider,
	cfg *config.Config,
	opts RouteOptions,
) {
	handler := NewHandler(svc, cfg)
	handler.SetNotifyService(opts.NotifyService)
	handler.SetGatewayFunctionRunner(opts.GatewayFunctionRunner)

	r.GET("/mcp", func(e *core.RequestEvent) error {
		return e.JSON(http.StatusOK, map[string]any{
			"name":     "toolbay-mcp",
			"version":  config.AppVersion,
			"protocol": "2024-11-05",
			"auth":     "Authorization: Bearer tb_<token> (POST JSON-RPC 2.0)",
		})
	})

	r.POST("/mcp", func(e *core.RequestEvent) error {
		actor, err := api.ResolveActor(e.Request, authProvider, svc)
		if err != nil || actor == nil {
			return e.UnauthorizedError("Authorization: Bearer tb_... or valid user JWT required", err)
		}

		body, err := io.ReadAll(io.LimitReader(e.Request.Body, 12*1024*1024))
		if err != nil {
			return e.JSON(http.StatusBadRequest, rpcResponse{
				JSONRPC: "2.0",
				Error:   &rpcError{Code: -32700, Message: "failed to read request body"},
			})
		}

		status, resp := handler.HandleJSONRPC(body, requestHostOnly(e.Request), actor)
		if status == http.StatusAccepted {
			return e.NoContent(http.StatusAccepted)
		}
		return e.JSON(status, resp)
	})

	r.GET("/mcp/{slug}", func(e *core.RequestEvent) error {
		slug := strings.ToLower(strings.TrimSpace(e.Request.PathValue("slug")))
		return e.JSON(http.StatusOK, map[string]any{
			"name":     "toolbay-mcp-" + slug,
			"slug":     slug,
			"version":  config.AppVersion,
			"protocol": "2024-11-05",
			"auth":     "Authorization: Bearer tb_<token> (POST JSON-RPC 2.0)",
		})
	})

	r.POST("/mcp/{slug}", func(e *core.RequestEvent) error {
		actor, err := api.ResolveActor(e.Request, authProvider, svc)
		if err != nil || actor == nil {
			return e.UnauthorizedError("Authorization: Bearer tb_... or valid user JWT required", err)
		}
		slug := e.Request.PathValue("slug")
		toolRec, err := svc.RequireManage(slug, actor)
		if err != nil {
			if errors.Is(err, errcode.ErrForbidden) {
				return e.ForbiddenError(err.Error(), err)
			}
			if errors.Is(err, errcode.ErrNotFound) || errors.Is(err, sql.ErrNoRows) {
				return e.NotFoundError("tool not found", err)
			}
			return e.InternalServerError("internal server error", err)
		}

		body, err := io.ReadAll(io.LimitReader(e.Request.Body, 12*1024*1024))
		if err != nil {
			return e.JSON(http.StatusBadRequest, rpcResponse{
				JSONRPC: "2.0",
				Error:   &rpcError{Code: -32700, Message: "failed to read request body"},
			})
		}

		status, resp := handler.HandleAppJSONRPC(toolRec.GetString("slug"), body, requestHostOnly(e.Request), actor)
		if status == http.StatusAccepted {
			return e.NoContent(http.StatusAccepted)
		}
		return e.JSON(status, resp)
	})
}

// Handler processes MCP JSON-RPC 2.0 payloads.
type Handler struct {
	svc           *service.Service
	cfg           *config.Config
	notifySvc     *notify.Service
	gatewayFn     GatewayFunctionRunner
	httpTransport http.RoundTripper
}

// NewHandler creates an MCP Handler.
func NewHandler(svc *service.Service, cfg *config.Config) *Handler {
	return &Handler{svc: svc, cfg: cfg}
}

// HandleJSONRPC evaluates one global MCP JSON-RPC request scoped to actor.
func (h *Handler) HandleJSONRPC(body []byte, host string, actor *auth.Actor) (int, *rpcResponse) {
	return h.handleJSONRPCWithScope("", body, host, actor)
}

// HandleAppJSONRPC evaluates one per-app semantic MCP JSON-RPC request scoped to slug and actor.
func (h *Handler) HandleAppJSONRPC(slug string, body []byte, host string, actor *auth.Actor) (int, *rpcResponse) {
	normSlug := strings.ToLower(strings.TrimSpace(slug))
	if normSlug == "" {
		return http.StatusOK, &rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32602, Message: "tool slug is required"},
		}
	}
	return h.handleJSONRPCWithScope(normSlug, body, host, actor)
}

func (h *Handler) handleJSONRPCWithScope(appSlug string, body []byte, host string, actor *auth.Actor) (int, *rpcResponse) {
	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return http.StatusOK, &rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "invalid JSON"},
		}
	}

	if req.Method == "notifications/initialized" || (req.ID == nil && strings.HasPrefix(req.Method, "notifications/")) {
		return http.StatusAccepted, nil
	}

	switch req.Method {
	case "initialize":
		serverName := "toolbay"
		if appSlug != "" {
			serverName = "toolbay-app-" + appSlug
		}
		return http.StatusOK, &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities": map[string]any{
					"tools": map[string]any{"listChanged": false},
				},
				"serverInfo": map[string]any{
					"name":    serverName,
					"version": config.AppVersion,
				},
			},
		}
	case "ping":
		return http.StatusOK, &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "tools/list":
		var tools []map[string]any
		if appSlug != "" {
			tools = h.appToolDefinitions(context.Background(), appSlug, actor)
		} else {
			tools = toolDefinitions()
		}
		return http.StatusOK, &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": tools},
		}
	case "tools/call":
		var params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return http.StatusOK, &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "invalid tools/call params"},
			}
		}
		var res any
		var isErr bool
		if appSlug != "" {
			res, isErr = h.callAppTool(appSlug, params.Name, params.Arguments, actor)
		} else {
			res, isErr = h.callTool(params.Name, params.Arguments, host, actor)
		}
		textBytes, _ := json.MarshalIndent(res, "", "  ")
		return http.StatusOK, &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": string(textBytes)},
				},
				"isError": isErr,
			},
		}
	default:
		return http.StatusOK, &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: fmt.Sprintf("method not found: %s", req.Method)},
		}
	}
}

func (h *Handler) callTool(name string, args map[string]any, host string, actor *auth.Actor) (any, bool) {
	switch name {
	case "toolbay_list_tools":
		tools, err := h.svc.ListTools(actor, "all")
		if err != nil {
			return map[string]string{"error": err.Error()}, true
		}
		return map[string]any{"tools": tools}, false

	case "toolbay_publish_html":
		slug, _ := args["slug"].(string)
		html, _ := args["html"].(string)
		title, _ := args["name"].(string)
		desc, _ := args["description"].(string)
		cat, _ := args["category"].(string)
		changelog, _ := args["changelog"].(string)
		vis, _ := args["visibility"].(string)
		strict := true
		if b, ok := args["strict_csp"].(bool); ok {
			strict = b
		}
		allowCDN := false
		if b, ok := args["allow_external_cdn"].(bool); ok {
			allowCDN = b
		}
		tool, ver, err := h.svc.Publish(service.PublishInput{
			Slug:             slug,
			Name:             title,
			Description:      desc,
			Category:         cat,
			Changelog:        changelog,
			Visibility:       vis,
			StrictCSP:        &strict,
			AllowExternalCDN: &allowCDN,
			SourceType:       "mcp",
			HTMLBytes:        []byte(html),
			Activate:         true,
		}, actor)
		if err != nil {
			return map[string]string{"error": err.Error()}, true
		}
		sandboxURL := h.sandboxURL(host, tool.Slug, 0)
		return map[string]any{
			"tool":        tool,
			"version":     ver,
			"sandbox_url": sandboxURL,
			"pinned_url":  h.sandboxURL(host, tool.Slug, ver.Version),
		}, false

	case "toolbay_list_versions":
		slug, _ := args["slug"].(string)
		versions, err := h.svc.ListVersions(slug, actor)
		if err != nil {
			return map[string]string{"error": err.Error()}, true
		}
		return map[string]any{"versions": versions}, false

	case "toolbay_activate_version":
		slug, _ := args["slug"].(string)
		verF, _ := args["version"].(float64)
		tool, err := h.svc.ActivateVersion(slug, int(verF), actor)
		if err != nil {
			return map[string]string{"error": err.Error()}, true
		}
		return map[string]any{
			"tool":        tool,
			"sandbox_url": h.sandboxURL(host, tool.Slug, 0),
		}, false

	case "toolbay_query_table":
		slug, _ := args["slug"].(string)
		return h.execQueryTable(slug, args, actor)

	case "toolbay_add_row":
		slug, _ := args["slug"].(string)
		return h.execAddRow(slug, args, actor)

	case "toolbay_update_row":
		slug, _ := args["slug"].(string)
		return h.execUpdateRow(slug, args, actor)

	case "toolbay_delete_row":
		slug, _ := args["slug"].(string)
		return h.execDeleteRow(slug, args, actor)

	case "toolbay_kv_get":
		slug, _ := args["slug"].(string)
		return h.execKVGet(slug, args, actor)

	case "toolbay_kv_set":
		slug, _ := args["slug"].(string)
		return h.execKVSet(slug, args, actor)

	case "toolbay_call_app_action":
		slug, _ := args["slug"].(string)
		actionName, _ := args["action"].(string)
		params, _ := args["params"].(map[string]any)
		return h.execCallAppAction(slug, actionName, params, actor)

	case "toolbay_sdk_guide":
		return map[string]any{
			"overview": "Every HTML page hosted by ToolBay automatically receives window.ToolBay (no script tag or backend setup required). Use pure inline CSS/JS with zero external CDN links for air-gapped intranet compatibility.",
			"api": map[string]string{
				"info":         "ToolBay.info() -> { slug, version, readOnly, apiBase }",
				"kv_get":       "await ToolBay.kv.get(key) -> any | null",
				"kv_set":       "await ToolBay.kv.set(key, value) -> value",
				"kv_del":       "await ToolBay.kv.del(key)",
				"table_list":   "await ToolBay.table(name).list(limit?) -> [{ id, data, created, updated }]",
				"table_add":    "await ToolBay.table(name).add(rowObj) -> { id, data, ... }",
				"table_update": "await ToolBay.table(name).update(id, patchObj) -> { id, data, ... }",
				"table_remove": "await ToolBay.table(name).remove(id)",
				"table_export": "ToolBay.table(name).exportUrl('csv' | 'json')",
				"fn_call":      "await ToolBay.fn.call('/route', { method, query, json, headers })",
				"fn_stream":    "await ToolBay.fn.stream('/chat', { json, onEvent }) -> { response, events() }",
			},
		}, false

	default:
		return map[string]string{"error": "unknown tool: " + name}, true
	}
}

func (h *Handler) callAppTool(slug, name string, args map[string]any, actor *auth.Actor) (any, bool) {
	toolRec, err := h.svc.RequireManage(slug, actor)
	if err != nil {
		return map[string]string{"error": err.Error()}, true
	}
	if actionSpec, err := h.svc.GetAppAction(slug, name); err == nil && actionSpec != nil {
		return h.execCallAppAction(slug, name, args, actor)
	}
	if spec, _, sErr := h.svc.GetAppAPISpec(toolRec.GetString("slug")); sErr == nil && spec != nil && spec.MCPGateway != nil && spec.MCPGateway.Enabled {
		if res, isErr, handled := h.callGatewayTool(context.Background(), toolRec, spec.MCPGateway, name, args, actor); handled {
			return res, isErr
		}
	}
	switch name {
	case "data_summary":
		if actor == nil || !actor.HasScope("data:read") {
			return map[string]string{"error": "forbidden: missing data:read scope"}, true
		}
		summary, err := h.svc.GetDataSummary(slug)
		if err != nil {
			return map[string]string{"error": err.Error()}, true
		}
		return summary, false
	case "query_table":
		return h.execQueryTable(slug, args, actor)
	case "add_row":
		return h.execAddRow(slug, args, actor)
	case "update_row":
		return h.execUpdateRow(slug, args, actor)
	case "delete_row":
		return h.execDeleteRow(slug, args, actor)
	case "kv_get":
		return h.execKVGet(slug, args, actor)
	case "kv_set":
		return h.execKVSet(slug, args, actor)
	default:
		return map[string]string{"error": "unknown tool: " + name}, true
	}
}

func (h *Handler) execQueryTable(slug string, args map[string]any, actor *auth.Actor) (any, bool) {
	if actor == nil || !actor.HasScope("data:read") {
		return map[string]string{"error": "forbidden: missing data:read scope"}, true
	}
	toolRec, err := h.svc.RequireManage(slug, actor)
	if err != nil {
		return map[string]string{"error": err.Error()}, true
	}
	normSlug := toolRec.GetString("slug")
	table, _ := args["table"].(string)
	if strings.TrimSpace(table) == "" {
		summary, err := h.svc.GetDataSummary(normSlug)
		if err != nil {
			return map[string]string{"error": err.Error()}, true
		}
		return summary, false
	}
	limit := intArg(args, "limit", 50)
	offset := intArg(args, "offset", 0)
	q, _ := args["q"].(string)
	sortBy, _ := args["sort"].(string)
	where := parseWhereArg(args["where"])

	rows, total, err := h.svc.QueryRows(normSlug, table, service.RowQueryOptions{
		Where:  where,
		Query:  q,
		Sort:   sortBy,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return map[string]string{"error": err.Error()}, true
	}
	return map[string]any{
		"table":  table,
		"rows":   rows,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	}, false
}

func (h *Handler) execAddRow(slug string, args map[string]any, actor *auth.Actor) (any, bool) {
	if actor == nil || !actor.HasScope("data:write") {
		return map[string]string{"error": "forbidden: missing data:write scope"}, true
	}
	toolRec, err := h.svc.RequireManage(slug, actor)
	if err != nil {
		return map[string]string{"error": err.Error()}, true
	}
	table, _ := args["table"].(string)
	data, _ := args["data"].(map[string]any)
	row, err := h.svc.AddRow(toolRec.GetString("slug"), table, data, mcpActorLabel(actor))
	if err != nil {
		return map[string]string{"error": err.Error()}, true
	}
	return map[string]any{"row": row}, false
}

func (h *Handler) execUpdateRow(slug string, args map[string]any, actor *auth.Actor) (any, bool) {
	if actor == nil || !actor.HasScope("data:write") {
		return map[string]string{"error": "forbidden: missing data:write scope"}, true
	}
	toolRec, err := h.svc.RequireManage(slug, actor)
	if err != nil {
		return map[string]string{"error": err.Error()}, true
	}
	table, _ := args["table"].(string)
	rowID, _ := args["id"].(string)
	data, _ := args["data"].(map[string]any)
	replace, _ := args["replace"].(bool)
	expectedUpdated, _ := args["expected_updated"].(string)
	expect, _ := args["expect"].(map[string]any)

	row, err := h.svc.UpdateRowWithOptions(toolRec.GetString("slug"), table, rowID, service.UpdateRowOptions{
		Patch:           data,
		Replace:         replace,
		ExpectedUpdated: expectedUpdated,
		Expect:          expect,
	})
	if err != nil {
		return map[string]string{"error": err.Error()}, true
	}
	return map[string]any{"row": row}, false
}

func (h *Handler) execDeleteRow(slug string, args map[string]any, actor *auth.Actor) (any, bool) {
	if actor == nil || !actor.HasScope("data:write") {
		return map[string]string{"error": "forbidden: missing data:write scope"}, true
	}
	toolRec, err := h.svc.RequireManage(slug, actor)
	if err != nil {
		return map[string]string{"error": err.Error()}, true
	}
	table, _ := args["table"].(string)
	rowID, _ := args["id"].(string)
	expectedUpdated, _ := args["expected_updated"].(string)
	expect, _ := args["expect"].(map[string]any)

	if err := h.svc.DeleteRowWithOptions(toolRec.GetString("slug"), table, rowID, expectedUpdated, expect); err != nil {
		return map[string]string{"error": err.Error()}, true
	}
	return map[string]any{"deleted": true, "id": rowID}, false
}

func (h *Handler) execKVGet(slug string, args map[string]any, actor *auth.Actor) (any, bool) {
	if actor == nil || !actor.HasScope("data:read") {
		return map[string]string{"error": "forbidden: missing data:read scope"}, true
	}
	toolRec, err := h.svc.RequireManage(slug, actor)
	if err != nil {
		return map[string]string{"error": err.Error()}, true
	}
	key, _ := args["key"].(string)
	entry, err := h.svc.GetKV(toolRec.GetString("slug"), key)
	if err != nil {
		return map[string]string{"error": err.Error()}, true
	}
	return map[string]any{"entry": entry}, false
}

func (h *Handler) execKVSet(slug string, args map[string]any, actor *auth.Actor) (any, bool) {
	if actor == nil || !actor.HasScope("data:write") {
		return map[string]string{"error": "forbidden: missing data:write scope"}, true
	}
	toolRec, err := h.svc.RequireManage(slug, actor)
	if err != nil {
		return map[string]string{"error": err.Error()}, true
	}
	key, _ := args["key"].(string)
	val := args["value"]
	entry, err := h.svc.SetKV(toolRec.GetString("slug"), key, val, mcpActorLabel(actor))
	if err != nil {
		return map[string]string{"error": err.Error()}, true
	}
	return map[string]any{"entry": entry}, false
}

func (h *Handler) execCallAppAction(slug, actionName string, params map[string]any, actor *auth.Actor) (any, bool) {
	toolRec, err := h.svc.RequireManage(slug, actor)
	if err != nil {
		return map[string]string{"error": err.Error()}, true
	}
	normSlug := toolRec.GetString("slug")
	actionSpec, err := h.svc.GetAppAction(normSlug, actionName)
	if err != nil {
		return map[string]string{"error": err.Error()}, true
	}
	if service.IsReadOnlyAction(*actionSpec) {
		if actor == nil || !actor.HasScope("data:read") {
			return map[string]string{"error": "forbidden: missing data:read scope"}, true
		}
	} else {
		if actor == nil || !actor.HasScope("data:write") {
			return map[string]string{"error": "forbidden: missing data:write scope"}, true
		}
	}
	res, err := h.svc.ExecuteAppActionWithContext(context.Background(), normSlug, actionName, params, actor, mcpActorLabel(actor))
	if err != nil {
		return map[string]string{"error": err.Error()}, true
	}
	return res, false
}

func (h *Handler) appToolDefinitions(ctx context.Context, slug string, actor *auth.Actor) []map[string]any {
	tools := make([]map[string]any, 0)
	usedNames := make(map[string]struct{})

	if h.svc != nil {
		if spec, _, err := h.svc.GetAppAPISpec(slug); err == nil && spec != nil {
			for _, action := range spec.Actions {
				desc := strings.TrimSpace(action.Description)
				if desc == "" {
					desc = strings.TrimSpace(action.Title)
				}
				if desc == "" {
					desc = action.Name
				}
				tools = append(tools, map[string]any{
					"name":        action.Name,
					"description": fmt.Sprintf("[%s] %s", action.Kind, desc),
					"inputSchema": service.ActionInputSchema(action),
				})
				usedNames[action.Name] = struct{}{}
			}
			if spec.MCPGateway != nil && spec.MCPGateway.Enabled {
				if toolRec, tErr := h.svc.FindToolRecord(slug); tErr == nil && toolRec != nil {
					for _, gwTool := range h.gatewayToolDefinitions(ctx, toolRec, spec.MCPGateway, actor) {
						name, _ := gwTool["name"].(string)
						if name == "" {
							continue
						}
						if _, exists := usedNames[name]; exists {
							continue
						}
						tools = append(tools, gwTool)
						usedNames[name] = struct{}{}
					}
				}
			}
		}
	}

	for _, fallback := range appFallbackToolDefinitions() {
		name, _ := fallback["name"].(string)
		if _, exists := usedNames[name]; exists {
			continue
		}
		tools = append(tools, fallback)
	}
	return tools
}

func (h *Handler) sandboxURL(host, slug string, version int) string {
	if h.cfg.SandboxWildcardDomain != "" {
		scheme := h.cfg.SandboxWildcardScheme
		if scheme == "" {
			scheme = "https"
		}
		origin := fmt.Sprintf("%s://%s.%s", scheme, slug, h.cfg.SandboxWildcardDomain)
		if version > 0 {
			return fmt.Sprintf("%s/v/%d/", origin, version)
		}
		return origin + "/"
	}
	base := h.cfg.SandboxBaseURL
	if base == "" {
		if host == "" {
			host = "localhost"
		}
		base = fmt.Sprintf("http://%s:%d", host, h.cfg.SandboxPort)
	}
	if version > 0 {
		return fmt.Sprintf("%s/t/%s/v/%d/", base, slug, version)
	}
	return fmt.Sprintf("%s/t/%s/", base, slug)
}

func requestHostOnly(r *http.Request) string {
	host := r.Host
	if idx := strings.IndexByte(host, ':'); idx > 0 {
		return host[:idx]
	}
	return host
}

func mcpActorLabel(actor *auth.Actor) string {
	if actor == nil {
		return "mcp"
	}
	if actor.Email != "" {
		return actor.Email
	}
	return actor.ID
}

func intArg(args map[string]any, key string, fallback int) int {
	if v, ok := args[key]; ok {
		switch t := v.(type) {
		case float64:
			return int(t)
		case int:
			return t
		case int64:
			return int(t)
		}
	}
	return fallback
}

func parseWhereArg(raw any) map[string]string {
	if raw == nil {
		return nil
	}
	out := make(map[string]string)
	switch t := raw.(type) {
	case map[string]any:
		for k, v := range t {
			if v != nil {
				out[k] = fmt.Sprint(v)
			}
		}
	case string:
		for _, part := range strings.Split(t, ",") {
			item := strings.TrimSpace(part)
			if item == "" {
				continue
			}
			idx := strings.IndexAny(item, ":=")
			if idx <= 0 {
				continue
			}
			k := strings.TrimSpace(item[:idx])
			v := strings.TrimSpace(item[idx+1:])
			if k != "" {
				out[k] = v
			}
		}
	}
	return out
}

func appFallbackToolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "data_summary",
			"description": "Summarize all tables and KV entries for this app.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "query_table",
			"description": "Query rows in a specific table with optional where filters, search q, sort, limit, and offset.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"table":  map[string]any{"type": "string", "description": "Table name (omit to return data summary)"},
					"where":  map[string]any{"type": "object", "description": "Exact scalar key-value filters"},
					"q":      map[string]any{"type": "string", "description": "Case-insensitive substring search"},
					"sort":   map[string]any{"type": "string", "enum": []string{"-created", "created", "-updated", "updated"}},
					"limit":  map[string]any{"type": "integer"},
					"offset": map[string]any{"type": "integer"},
				},
			},
		},
		{
			"name":        "add_row",
			"description": "Insert a new row into a table of this app.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"table", "data"},
				"properties": map[string]any{
					"table": map[string]any{"type": "string"},
					"data":  map[string]any{"type": "object"},
				},
			},
		},
		{
			"name":        "update_row",
			"description": "Update an existing row with optional optimistic concurrency (expected_updated / expect).",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"table", "id", "data"},
				"properties": map[string]any{
					"table":            map[string]any{"type": "string"},
					"id":               map[string]any{"type": "string"},
					"data":             map[string]any{"type": "object"},
					"replace":          map[string]any{"type": "boolean"},
					"expected_updated": map[string]any{"type": "string"},
					"expect":           map[string]any{"type": "object"},
				},
			},
		},
		{
			"name":        "delete_row",
			"description": "Delete a row from a table of this app.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"table", "id"},
				"properties": map[string]any{
					"table":            map[string]any{"type": "string"},
					"id":               map[string]any{"type": "string"},
					"expected_updated": map[string]any{"type": "string"},
					"expect":           map[string]any{"type": "object"},
				},
			},
		},
		{
			"name":        "kv_get",
			"description": "Read a key-value entry from this app.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"key"},
				"properties": map[string]any{
					"key": map[string]any{"type": "string"},
				},
			},
		},
		{
			"name":        "kv_set",
			"description": "Write or update a key-value entry in this app.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"key", "value"},
				"properties": map[string]any{
					"key":   map[string]any{"type": "string"},
					"value": map[string]any{"description": "JSON value to store"},
				},
			},
		},
	}
}

func toolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "toolbay_list_tools",
			"description": "List all micro-app tools hosted on ToolBay visible to your account.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "toolbay_publish_html",
			"description": "Publish or update a single-HTML micro-app tool owned by you as a new immutable version.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"slug", "html"},
				"properties": map[string]any{
					"slug":               map[string]any{"type": "string", "description": "Lowercase URL slug, e.g. team-lunch"},
					"name":               map[string]any{"type": "string", "description": "Human readable tool title"},
					"description":        map[string]any{"type": "string"},
					"category":           map[string]any{"type": "string"},
					"changelog":          map[string]any{"type": "string"},
					"visibility":         map[string]any{"type": "string", "enum": []string{"public", "private"}},
					"strict_csp":         map[string]any{"type": "boolean", "default": true},
					"allow_external_cdn": map[string]any{"type": "boolean", "default": false},
					"html":               map[string]any{"type": "string", "description": "Complete self-contained HTML source"},
				},
			},
		},
		{
			"name":        "toolbay_list_versions",
			"description": "List immutable version history for a ToolBay tool you own.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"slug"},
				"properties": map[string]any{
					"slug": map[string]any{"type": "string"},
				},
			},
		},
		{
			"name":        "toolbay_activate_version",
			"description": "Switch or rollback the active live version of your tool without losing online data.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"slug", "version"},
				"properties": map[string]any{
					"slug":    map[string]any{"type": "string"},
					"version": map[string]any{"type": "integer"},
				},
			},
		},
		{
			"name":        "toolbay_query_table",
			"description": "Inspect online tables, KV entries, or query rows with filtering/search/sort/pagination for a tool you own.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"slug"},
				"properties": map[string]any{
					"slug":   map[string]any{"type": "string"},
					"table":  map[string]any{"type": "string", "description": "Optional table name; omit to summarize all tables & KV"},
					"where":  map[string]any{"type": "object", "description": "Optional exact scalar field filters"},
					"q":      map[string]any{"type": "string", "description": "Optional case-insensitive substring search"},
					"sort":   map[string]any{"type": "string", "enum": []string{"-created", "created", "-updated", "updated"}},
					"limit":  map[string]any{"type": "integer"},
					"offset": map[string]any{"type": "integer"},
				},
			},
		},
		{
			"name":        "toolbay_add_row",
			"description": "Insert a new row into a tool's online table.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"slug", "table", "data"},
				"properties": map[string]any{
					"slug":  map[string]any{"type": "string"},
					"table": map[string]any{"type": "string"},
					"data":  map[string]any{"type": "object"},
				},
			},
		},
		{
			"name":        "toolbay_update_row",
			"description": "Update an existing row in a tool's online table with optional optimistic concurrency checks.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"slug", "table", "id", "data"},
				"properties": map[string]any{
					"slug":             map[string]any{"type": "string"},
					"table":            map[string]any{"type": "string"},
					"id":               map[string]any{"type": "string"},
					"data":             map[string]any{"type": "object"},
					"replace":          map[string]any{"type": "boolean"},
					"expected_updated": map[string]any{"type": "string"},
					"expect":           map[string]any{"type": "object"},
				},
			},
		},
		{
			"name":        "toolbay_delete_row",
			"description": "Delete a row from a tool's online table.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"slug", "table", "id"},
				"properties": map[string]any{
					"slug":             map[string]any{"type": "string"},
					"table":            map[string]any{"type": "string"},
					"id":               map[string]any{"type": "string"},
					"expected_updated": map[string]any{"type": "string"},
					"expect":           map[string]any{"type": "object"},
				},
			},
		},
		{
			"name":        "toolbay_kv_get",
			"description": "Read a key-value entry from a tool's online KV store.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"slug", "key"},
				"properties": map[string]any{
					"slug": map[string]any{"type": "string"},
					"key":  map[string]any{"type": "string"},
				},
			},
		},
		{
			"name":        "toolbay_kv_set",
			"description": "Write or update a key-value entry in a tool's online KV store.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"slug", "key", "value"},
				"properties": map[string]any{
					"slug":  map[string]any{"type": "string"},
					"key":   map[string]any{"type": "string"},
					"value": map[string]any{"description": "JSON value to store"},
				},
			},
		},
		{
			"name":        "toolbay_call_app_action",
			"description": "Invoke a declarative semantic action defined in a micro-app's api_spec.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"slug", "action"},
				"properties": map[string]any{
					"slug":   map[string]any{"type": "string"},
					"action": map[string]any{"type": "string"},
					"params": map[string]any{"type": "object"},
				},
			},
		},
		{
			"name":        "toolbay_sdk_guide",
			"description": "Get the exact window.ToolBay JS SDK documentation so generated HTML tools can persist KV and structured table data online.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
	}
}

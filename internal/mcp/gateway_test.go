package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/tests"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/notify"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/service"
)

func TestMCPGatewayAndScriptActions(t *testing.T) {
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatalf("new test app: %v", err)
	}
	defer app.Cleanup()

	cfg := &config.Config{
		Secret:        "test-secret-0123456789abcdef",
		AdminEmail:    "admin@toolbay.local",
		AdminPassword: "AdminPassword123!",
		SandboxPort:   6081,
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	casStore, err := cas.New(t.TempDir())
	if err != nil {
		t.Fatalf("cas new: %v", err)
	}
	svc := service.NewWithOptions(app, casStore, service.OptionsFromConfig(cfg, service.DefaultOptions().URLResolver))
	if err := svc.BootstrapWorkspaces(); err != nil {
		t.Fatalf("bootstrap workspaces: %v", err)
	}
	notifySvc := notify.NewService(app, notify.ServiceOptions{
		Secret:               cfg.Secret,
		AllowPrivateWebhooks: true,
		Access:               svc,
	})

	// Mock remote Streamable HTTP MCP server (returns SSE for tools/call and JSON for tools/list)
	var gotUpstreamAuth string
	upstreamMCP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUpstreamAuth = r.Header.Get("Authorization")
		var req struct {
			ID     any            `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		switch req.Method {
		case "tools/list":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"tools": []map[string]any{
						{"name": "search_issues", "description": "Search Jira issues", "inputSchema": map[string]any{"type": "object"}},
						{"name": "delete_project", "description": "Dangerous op", "inputSchema": map[string]any{"type": "object"}},
					},
				},
			})
		case "tools/call":
			w.Header().Set("Content-Type", "text/event-stream")
			payload, _ := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"tool_called": req.Params["name"],
					"arguments":   req.Params["arguments"],
				},
			})
			_, _ = w.Write([]byte("event: message\ndata: " + string(payload) + "\n\n"))
		}
	}))
	defer upstreamMCP.Close()

	admin := &auth.Actor{ID: "admin-1", Email: "admin@toolbay.local", Name: "Admin", IsAdmin: true}
	_, _, err = svc.Publish(service.PublishInput{
		Slug:      "corp-mcphub",
		Name:      "Corp MCPHub",
		HTMLBytes: []byte("<html><body>hub</body></html>"),
		Activate:  true,
	}, admin)
	if err != nil {
		t.Fatalf("publish tool: %v", err)
	}
	toolRec, err := svc.FindToolRecord("corp-mcphub")
	if err != nil {
		t.Fatal(err)
	}

	// Register encrypted upstream_mcp connection on tool's workspace
	_, err = notifySvc.CreateConnection(notify.CreateConnectionInput{
		Name:         "jira-mcp",
		Scope:        "workspace",
		WorkspaceID:  toolRec.GetString("workspace_id"),
		ProviderType: notify.ProviderTypeUpstreamMCP,
		Config: map[string]any{
			"endpoint_url": upstreamMCP.URL,
			"auth_type":    "bearer",
			"bearer_token": "jira-upstream-secret-555",
		},
	}, admin)
	if err != nil {
		t.Fatalf("create upstream_mcp connection: %v", err)
	}

	// Configure toolbay.api.json with a kind:"script" action + mcp_gateway
	apiSpec := `{
		"version": "1",
		"title": "Corp MCPHub",
		"actions": [
			{
				"name": "ping_script",
				"description": "Custom script action",
				"kind": "script",
				"script": "return { pong: true }",
				"read_only": true,
				"params": [{"name": "msg", "type": "string", "required": true}]
			}
		],
		"mcp_gateway": {
			"enabled": true,
			"upstreams": [
				{
					"name": "jira",
					"connection": "jira-mcp",
					"prefix": "jira_",
					"deny_tools": ["delete_project"]
				}
			]
		}
	}`
	if _, _, err := svc.SetAppAPISpec("corp-mcphub", apiSpec); err != nil {
		t.Fatalf("SetAppAPISpec: %v", err)
	}

	// Verify OpenAPI 3.1 projection includes x-toolbay-kind and x-toolbay-read-only
	openAPI, err := svc.BuildOpenAPI31Spec("corp-mcphub", "https://studio.example.com")
	if err != nil {
		t.Fatalf("BuildOpenAPI31Spec: %v", err)
	}
	paths := openAPI["paths"].(map[string]any)
	pingOp := paths["/api/v2/apps/corp-mcphub/actions/ping_script"].(map[string]any)["post"].(map[string]any)
	if pingOp["x-toolbay-kind"] != "script" || pingOp["x-toolbay-read-only"] != true {
		t.Fatalf("unexpected OpenAPI script metadata: %+v", pingOp)
	}

	// Wire script action executor
	svc.SetScriptActionExecutor(func(ctx context.Context, req service.ScriptActionRequest) (map[string]any, error) {
		return map[string]any{"echo": req.Input["msg"], "action": req.Action.Name}, nil
	})

	h := NewHandler(svc, cfg)
	h.SetNotifyService(notifySvc)
	h.SetHTTPTransportOverride(upstreamMCP.Client().Transport)

	// 1. tools/list aggregates script action + allowed upstream tool (and filters denied delete_project)
	listReq, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	status, resp := h.HandleAppJSONRPC("corp-mcphub", listReq, "localhost", admin)
	if status != http.StatusOK || resp.Error != nil {
		t.Fatalf("tools/list failed: status=%d resp=%+v", status, resp)
	}
	tools := resp.Result.(map[string]any)["tools"].([]map[string]any)
	foundNames := map[string]bool{}
	for _, tl := range tools {
		foundNames[tl["name"].(string)] = true
	}
	if !foundNames["ping_script"] || !foundNames["jira_search_issues"] {
		t.Fatalf("missing expected tools in aggregated list: %+v", foundNames)
	}
	if foundNames["jira_delete_project"] {
		t.Fatalf("denied tool jira_delete_project should have been filtered out")
	}

	// 2. Call script action with read-only token (read_only=true -> data:read suffices!)
	readOnlyActor := &auth.Actor{
		ID:          admin.ID,
		Email:       admin.Email,
		IsAdmin:     true,
		TokenScopes: []string{"data:read"},
	}
	callScriptReq, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/call",
		"params":  map[string]any{"name": "ping_script", "arguments": map[string]any{"msg": "hello"}},
	})
	_, scriptResp := h.HandleAppJSONRPC("corp-mcphub", callScriptReq, "localhost", readOnlyActor)
	if scriptResp.Error != nil {
		t.Fatalf("script action call failed: %+v", scriptResp)
	}
	resMap := scriptResp.Result.(map[string]any)
	if resMap["isError"] == true {
		t.Fatalf("unexpected script isError: %+v", resMap)
	}
	contentText := resMap["content"].([]map[string]any)[0]["text"].(string)
	if !strings.Contains(contentText, `"echo": "hello"`) {
		t.Fatalf("unexpected script result text: %s", contentText)
	}

	// 3. Call aggregated remote Streamable HTTP MCP tool (SSE response!)
	callUpReq, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      3,
		"method":  "tools/call",
		"params":  map[string]any{"name": "jira_search_issues", "arguments": map[string]any{"jql": "project=TB"}},
	})
	_, upResp := h.HandleAppJSONRPC("corp-mcphub", callUpReq, "localhost", admin)
	if upResp.Error != nil {
		t.Fatalf("upstream call failed: %+v", upResp)
	}
	upResMap := upResp.Result.(map[string]any)
	if upResMap["isError"] == true {
		t.Fatalf("unexpected upstream isError: %+v", upResMap)
	}
	if gotUpstreamAuth != "Bearer jira-upstream-secret-555" {
		t.Fatalf("expected encrypted bearer token forwarded to upstream, got %q", gotUpstreamAuth)
	}
	upText := upResMap["content"].([]map[string]any)[0]["text"].(string)
	if !strings.Contains(upText, `"tool_called": "search_issues"`) || !strings.Contains(upText, `"jql": "project=TB"`) {
		t.Fatalf("unexpected upstream result text: %s", upText)
	}
}

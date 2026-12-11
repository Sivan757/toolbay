package mcp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/service"
)

func TestMCPInitializeAndToolsList(t *testing.T) {
	h := NewHandler(nil, &config.Config{SandboxPort: 6081})
	actor := &auth.Actor{ID: "u1", Role: "user"}

	status, resp := h.HandleJSONRPC([]byte(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`), "localhost", actor)
	if status != http.StatusOK || resp.Error != nil {
		t.Fatalf("unexpected initialize result: status=%d resp=%+v", status, resp)
	}

	status, resp = h.HandleJSONRPC([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`), "localhost", actor)
	if status != http.StatusAccepted {
		t.Fatalf("expected 202 for notification, got %d", status)
	}

	status, resp = h.HandleJSONRPC([]byte(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`), "localhost", actor)
	if status != http.StatusOK || resp.Error != nil {
		t.Fatalf("unexpected tools/list result: status=%d resp=%+v", status, resp)
	}
	raw, _ := json.Marshal(resp.Result)
	var parsed struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal tools/list: %v", err)
	}
	if len(parsed.Tools) != 12 {
		t.Fatalf("expected 12 MCP tools, got %d", len(parsed.Tools))
	}
}

func TestMCPSandboxURLWildcard(t *testing.T) {
	hWildcard := NewHandler(nil, &config.Config{
		SandboxPort:           6081,
		SandboxWildcardScheme: "https",
		SandboxWildcardDomain: "app.toolbay.kapukapu.cn",
	})
	if got := hWildcard.sandboxURL("toolbay.kapukapu.cn", "team-lunch", 0); got != "https://team-lunch.app.toolbay.kapukapu.cn/" {
		t.Fatalf("unexpected active wildcard URL: %q", got)
	}
	if got := hWildcard.sandboxURL("toolbay.kapukapu.cn", "team-lunch", 2); got != "https://team-lunch.app.toolbay.kapukapu.cn/v/2/" {
		t.Fatalf("unexpected pinned wildcard URL: %q", got)
	}

	hFallback := NewHandler(nil, &config.Config{SandboxPort: 6081})
	if got := hFallback.sandboxURL("localhost", "team-lunch", 0); got != "http://localhost:6081/t/team-lunch/" {
		t.Fatalf("unexpected fallback URL: %q", got)
	}
}

func setupMCPTestEnv(t *testing.T) (http.Handler, *service.Service, *auth.Provider) {
	t.Helper()
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	cfg := &config.Config{
		DataDir:       dir,
		AdminEmail:    "admin@toolbay.local",
		AdminPassword: "test-password-123",
		Secret:        "0123456789abcdef0123456789abcdef",
		SandboxPort:   6081,
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	casStore, err := cas.New(filepath.Join(dir, "cas"))
	if err != nil {
		t.Fatalf("cas new: %v", err)
	}
	svc := service.New(app, casStore)
	authProvider := auth.NewProvider(app, "")
	r, _ := apis.NewRouter(app)
	RegisterMCPRoutes(r, svc, authProvider, cfg)
	mux, _ := r.BuildMux()
	return mux, svc, authProvider
}

func callMCPRoute(t *testing.T, mux http.Handler, path, bearer string, rpc any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(rpc)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func parseMCPToolResult(t *testing.T, rec *httptest.ResponseRecorder) (string, bool) {
	t.Helper()
	var resp struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
		Error *rpcError `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal rpc response: %v (%s)", err, rec.Body.String())
	}
	if resp.Error != nil {
		t.Fatalf("unexpected jsonrpc error: %+v", resp.Error)
	}
	if len(resp.Result.Content) == 0 {
		t.Fatalf("empty tool content: %s", rec.Body.String())
	}
	return resp.Result.Content[0].Text, resp.Result.IsError
}

func TestGlobalMCPNewToolsAndScopedTokenAuth(t *testing.T) {
	mux, svc, authProvider := setupMCPTestEnv(t)

	owner, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "mcp-owner@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "MCPOwner",
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}

	specJSON := `{
		"version": "1.0",
		"actions": [
			{
				"name": "claim_item",
				"title": "Claim Item",
				"description": "Atomically claim an open item",
				"kind": "update_row",
				"table": "items",
				"fixed": {"status": "claimed"},
				"expect": {"status": "open"},
				"params": [
					{"name": "id", "type": "string", "required": true},
					{"name": "claimer", "type": "string", "required": true}
				]
			}
		]
	}`
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "mcp-app",
		Name:       "MCP App",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>mcp</body></html>`),
		APISpecRaw: specJSON,
		Activate:   true,
	}, &owner.User); err != nil {
		t.Fatalf("publish mcp-app: %v", err)
	}
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "other-app",
		Name:       "Other App",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>other</body></html>`),
		Activate:   true,
	}, &owner.User); err != nil {
		t.Fatalf("publish other-app: %v", err)
	}

	// Token scoped strictly to mcp-app with data:read only
	roToken, err := svc.CreateAPITokenWithOptions("RO", []string{"data:read"}, []string{"mcp-app"}, &owner.User)
	if err != nil {
		t.Fatalf("create roToken: %v", err)
	}
	// Token scoped strictly to mcp-app with full data read+write
	rwToken, err := svc.CreateAPITokenWithOptions("RW", []string{"data"}, []string{"mcp-app"}, &owner.User)
	if err != nil {
		t.Fatalf("create rwToken: %v", err)
	}

	// roToken cannot add row (missing data:write)
	addDenied := callMCPRoute(t, mux, "/mcp", roToken.RawToken, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{
			"name":      "toolbay_add_row",
			"arguments": map[string]any{"slug": "mcp-app", "table": "items", "data": map[string]any{"title": "x", "status": "open"}},
		},
	})
	_, isErr := parseMCPToolResult(t, addDenied)
	if !isErr {
		t.Fatal("expected error for read-only token calling toolbay_add_row")
	}

	// rwToken cannot access other-app (AllowsSlug enforcement)
	otherDenied := callMCPRoute(t, mux, "/mcp", rwToken.RawToken, map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/call",
		"params": map[string]any{
			"name":      "toolbay_add_row",
			"arguments": map[string]any{"slug": "other-app", "table": "items", "data": map[string]any{"title": "x"}},
		},
	})
	_, isErr = parseMCPToolResult(t, otherDenied)
	if !isErr {
		t.Fatal("expected error for scoped token accessing disallowed slug")
	}

	// rwToken add -> query -> kv_set -> kv_get -> call_app_action -> update conflict -> delete
	addOK := callMCPRoute(t, mux, "/mcp", rwToken.RawToken, map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{
			"name":      "toolbay_add_row",
			"arguments": map[string]any{"slug": "mcp-app", "table": "items", "data": map[string]any{"title": "Build CLI", "status": "open"}},
		},
	})
	addText, isErr := parseMCPToolResult(t, addOK)
	if isErr {
		t.Fatalf("toolbay_add_row failed: %s", addText)
	}
	var addOut struct {
		Row service.RowDTO `json:"row"`
	}
	_ = json.Unmarshal([]byte(addText), &addOut)

	// Query with where + q
	qOK := callMCPRoute(t, mux, "/mcp", roToken.RawToken, map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "tools/call",
		"params": map[string]any{
			"name":      "toolbay_query_table",
			"arguments": map[string]any{"slug": "mcp-app", "table": "items", "where": map[string]any{"status": "open"}, "q": "cli"},
		},
	})
	qText, isErr := parseMCPToolResult(t, qOK)
	if isErr || !strings.Contains(qText, addOut.Row.ID) {
		t.Fatalf("toolbay_query_table failed: isErr=%v text=%s", isErr, qText)
	}

	// KV set & get
	kvSet := callMCPRoute(t, mux, "/mcp", rwToken.RawToken, map[string]any{
		"jsonrpc": "2.0", "id": 5, "method": "tools/call",
		"params": map[string]any{
			"name":      "toolbay_kv_set",
			"arguments": map[string]any{"slug": "mcp-app", "key": "sprint", "value": "v1"},
		},
	})
	if txt, isErr := parseMCPToolResult(t, kvSet); isErr {
		t.Fatalf("toolbay_kv_set failed: %s", txt)
	}
	kvGet := callMCPRoute(t, mux, "/mcp", roToken.RawToken, map[string]any{
		"jsonrpc": "2.0", "id": 6, "method": "tools/call",
		"params": map[string]any{
			"name":      "toolbay_kv_get",
			"arguments": map[string]any{"slug": "mcp-app", "key": "sprint"},
		},
	})
	if txt, isErr := parseMCPToolResult(t, kvGet); isErr || !strings.Contains(txt, "v1") {
		t.Fatalf("toolbay_kv_get failed: isErr=%v text=%s", isErr, txt)
	}

	// Call app action claim_item succeeds once, fails on stale update
	callAction := callMCPRoute(t, mux, "/mcp", rwToken.RawToken, map[string]any{
		"jsonrpc": "2.0", "id": 7, "method": "tools/call",
		"params": map[string]any{
			"name":      "toolbay_call_app_action",
			"arguments": map[string]any{"slug": "mcp-app", "action": "claim_item", "params": map[string]any{"id": addOut.Row.ID, "claimer": "claude"}},
		},
	})
	if txt, isErr := parseMCPToolResult(t, callAction); isErr || !strings.Contains(txt, `"claimed"`) {
		t.Fatalf("toolbay_call_app_action failed: isErr=%v text=%s", isErr, txt)
	}

	updConflict := callMCPRoute(t, mux, "/mcp", rwToken.RawToken, map[string]any{
		"jsonrpc": "2.0", "id": 8, "method": "tools/call",
		"params": map[string]any{
			"name":      "toolbay_update_row",
			"arguments": map[string]any{"slug": "mcp-app", "table": "items", "id": addOut.Row.ID, "data": map[string]any{"note": "x"}, "expect": map[string]any{"status": "open"}},
		},
	})
	if txt, isErr := parseMCPToolResult(t, updConflict); !isErr || !strings.Contains(txt, "conflict") {
		t.Fatalf("expected conflict error in toolbay_update_row, got isErr=%v txt=%s", isErr, txt)
	}

	delOK := callMCPRoute(t, mux, "/mcp", rwToken.RawToken, map[string]any{
		"jsonrpc": "2.0", "id": 9, "method": "tools/call",
		"params": map[string]any{
			"name":      "toolbay_delete_row",
			"arguments": map[string]any{"slug": "mcp-app", "table": "items", "id": addOut.Row.ID},
		},
	})
	if txt, isErr := parseMCPToolResult(t, delOK); isErr || !strings.Contains(txt, `"deleted": true`) {
		t.Fatalf("toolbay_delete_row failed: isErr=%v txt=%s", isErr, txt)
	}
}

func TestPerAppSemanticMCPEndpoint(t *testing.T) {
	mux, svc, authProvider := setupMCPTestEnv(t)

	owner, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "app-mcp-owner@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "AppMCPOwner",
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	other, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "app-mcp-other@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "AppMCPOther",
	})
	if err != nil {
		t.Fatalf("register other: %v", err)
	}

	specJSON := `{
		"version": "1.0",
		"title": "Team Standup",
		"actions": [
			{
				"name": "post_update",
				"title": "Post Standup Update",
				"description": "Submit daily standup note",
				"kind": "create_row",
				"table": "updates",
				"fixed": {"channel": "eng"},
				"params": [
					{"name": "author", "type": "string", "required": true},
					{"name": "note", "type": "string", "required": true}
				]
			},
			{
				"name": "recent_updates",
				"title": "Recent Updates",
				"kind": "list_rows",
				"table": "updates"
			}
		]
	}`
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "standup-bot",
		Name:       "Standup Bot",
		Visibility: "private",
		HTMLBytes:  []byte(`<html><body>standup</body></html>`),
		APISpecRaw: specJSON,
		Activate:   true,
	}, &owner.User); err != nil {
		t.Fatalf("publish: %v", err)
	}

	// Auth checks on /mcp/{slug}
	unauth := callMCPRoute(t, mux, "/mcp/standup-bot", "", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", unauth.Code)
	}
	forbidden := callMCPRoute(t, mux, "/mcp/standup-bot", other.Token, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-owner, got %d", forbidden.Code)
	}

	// tools/list returns dynamic semantic actions + fallback tools
	listRec := callMCPRoute(t, mux, "/mcp/standup-bot", owner.Token, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	if listRec.Code != http.StatusOK {
		t.Fatalf("tools/list failed: %d %s", listRec.Code, listRec.Body.String())
	}
	var listResp struct {
		Result struct {
			Tools []struct {
				Name        string         `json:"name"`
				Description string         `json:"description"`
				InputSchema map[string]any `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	_ = json.Unmarshal(listRec.Body.Bytes(), &listResp)

	names := map[string]bool{}
	for _, tool := range listResp.Result.Tools {
		names[tool.Name] = true
	}
	for _, want := range []string{"post_update", "recent_updates", "data_summary", "query_table", "add_row", "update_row", "delete_row", "kv_get", "kv_set"} {
		if !names[want] {
			t.Fatalf("expected tool %q in /mcp/standup-bot tools/list, got %+v", want, names)
		}
	}

	// tools/call executes semantic action directly by name
	callPost := callMCPRoute(t, mux, "/mcp/standup-bot", owner.Token, map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{
			"name":      "post_update",
			"arguments": map[string]any{"author": "alice", "note": "Shipped semantic MCP"},
		},
	})
	postText, isErr := parseMCPToolResult(t, callPost)
	if isErr || !strings.Contains(postText, `"channel": "eng"`) {
		t.Fatalf("post_update failed: isErr=%v text=%s", isErr, postText)
	}

	// tools/call executes semantic list action and fallback kv_set/kv_get
	callRecent := callMCPRoute(t, mux, "/mcp/standup-bot", owner.Token, map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "tools/call",
		"params": map[string]any{
			"name":      "recent_updates",
			"arguments": map[string]any{"q": "semantic"},
		},
	})
	recentText, isErr := parseMCPToolResult(t, callRecent)
	if isErr || !strings.Contains(recentText, "Shipped semantic MCP") {
		t.Fatalf("recent_updates failed: isErr=%v text=%s", isErr, recentText)
	}

	callKVSet := callMCPRoute(t, mux, "/mcp/standup-bot", owner.Token, map[string]any{
		"jsonrpc": "2.0", "id": 5, "method": "tools/call",
		"params": map[string]any{
			"name":      "kv_set",
			"arguments": map[string]any{"key": "topic", "value": "Plan B"},
		},
	})
	if txt, isErr := parseMCPToolResult(t, callKVSet); isErr {
		t.Fatalf("fallback kv_set failed: %s", txt)
	}
	callKVGet := callMCPRoute(t, mux, "/mcp/standup-bot", owner.Token, map[string]any{
		"jsonrpc": "2.0", "id": 6, "method": "tools/call",
		"params": map[string]any{
			"name":      "kv_get",
			"arguments": map[string]any{"key": "topic"},
		},
	})
	if txt, isErr := parseMCPToolResult(t, callKVGet); isErr || !strings.Contains(txt, "Plan B") {
		t.Fatalf("fallback kv_get failed: isErr=%v txt=%s", isErr, txt)
	}
}

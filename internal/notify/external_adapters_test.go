package notify

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/schema"
)

func setupNotifyTestApp(t *testing.T) (*tests.TestApp, *Service) {
	t.Helper()
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatalf("new test app: %v", err)
	}
	t.Cleanup(func() { app.Cleanup() })

	cfg := &config.Config{
		Secret:        "test-secret-0123456789abcdef",
		AdminEmail:    "admin@toolbay.local",
		AdminPassword: "AdminPassword123!",
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	svc := NewService(app, ServiceOptions{
		Secret:               cfg.Secret,
		AllowPrivateWebhooks: true,
	})
	return app, svc
}

func TestExternalConnectionTypesCRUDTestAndIsolation(t *testing.T) {
	app, svc := setupNotifyTestApp(t)

	// Mock servers for upstream_mcp, llm_provider, and external_http
	var gotMCPAuth, gotLLMAuth, gotExtAuth string
	mcpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMCPAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"result":  map[string]any{"protocolVersion": "2024-11-05"},
		})
	}))
	defer mcpSrv.Close()

	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotLLMAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{}})
	}))
	defer llmSrv.Close()

	extSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotExtAuth = r.Header.Get("X-Corp-Key")
		w.WriteHeader(http.StatusOK)
	}))
	defer extSrv.Close()

	admin := &auth.Actor{ID: "admin-1", Email: "admin@toolbay.local", Name: "Admin", IsAdmin: true}

	// Create two team workspaces
	wsCol, err := app.FindCollectionByNameOrId(schema.ColWorkspaces)
	if err != nil {
		t.Fatal(err)
	}
	wsA := core.NewRecord(wsCol)
	wsA.Set("slug", "ws-alpha")
	wsA.Set("name", "Alpha")
	wsA.Set("kind", "team")
	wsA.Set("owner_user_id", admin.ID)
	if err := app.Save(wsA); err != nil {
		t.Fatal(err)
	}
	wsB := core.NewRecord(wsCol)
	wsB.Set("slug", "ws-beta")
	wsB.Set("name", "Beta")
	wsB.Set("kind", "team")
	wsB.Set("owner_user_id", admin.ID)
	if err := app.Save(wsB); err != nil {
		t.Fatal(err)
	}

	// 1. Platform LLM provider
	llmConn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "corp-llm",
		Scope:        "platform",
		ProviderType: ProviderTypeLLMProvider,
		Config: map[string]any{
			"base_url":      llmSrv.URL,
			"api_key":       "sk-super-secret-llm-key-9999",
			"default_model": "gpt-4o-mini",
			"protocol":      "openai_compatible",
		},
	}, admin)
	if err != nil {
		t.Fatalf("create llm_provider: %v", err)
	}
	if llmConn.ConfigPreview["has_api_key"] != true {
		t.Fatalf("expected has_api_key=true, got %+v", llmConn.ConfigPreview)
	}
	rawPreview, _ := json.Marshal(llmConn)
	if strings.Contains(string(rawPreview), "sk-super-secret-llm-key-9999") {
		t.Fatalf("secret leaked in ConnectionDTO: %s", string(rawPreview))
	}
	deliv, err := svc.TestConnection(llmConn.ID, admin)
	if err != nil || deliv.Status != "success" {
		t.Fatalf("test llm_provider failed: err=%v deliv=%+v", err, deliv)
	}
	if gotLLMAuth != "Bearer sk-super-secret-llm-key-9999" {
		t.Fatalf("unexpected llm auth header: %q", gotLLMAuth)
	}

	// 2. Workspace A upstream_mcp
	mcpConn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "alpha-mcp",
		Scope:        "workspace",
		WorkspaceID:  wsA.Id,
		ProviderType: ProviderTypeUpstreamMCP,
		Config: map[string]any{
			"endpoint_url": mcpSrv.URL,
			"auth_type":    "bearer",
			"bearer_token": "mcp-secret-token-1234",
		},
	}, admin)
	if err != nil {
		t.Fatalf("create upstream_mcp: %v", err)
	}
	deliv, err = svc.TestConnection(mcpConn.ID, admin)
	if err != nil || deliv.Status != "success" {
		t.Fatalf("test upstream_mcp failed: err=%v deliv=%+v", err, deliv)
	}
	if gotMCPAuth != "Bearer mcp-secret-token-1234" {
		t.Fatalf("unexpected mcp auth header: %q", gotMCPAuth)
	}

	// 3. Workspace A external_http
	extConn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "alpha-erp",
		Scope:        "workspace",
		WorkspaceID:  wsA.Id,
		ProviderType: ProviderTypeExternalHTTP,
		Config: map[string]any{
			"base_url":          extSrv.URL,
			"auth_type":         "header",
			"auth_header_name":  "X-Corp-Key",
			"auth_header_value": "erp-secret-7777",
		},
	}, admin)
	if err != nil {
		t.Fatalf("create external_http: %v", err)
	}
	deliv, err = svc.TestConnection(extConn.ID, admin)
	if err != nil || deliv.Status != "success" {
		t.Fatalf("test external_http failed: err=%v deliv=%+v", err, deliv)
	}
	if gotExtAuth != "erp-secret-7777" {
		t.Fatalf("unexpected ext auth header: %q", gotExtAuth)
	}

	// 4. Hard-block cloud metadata even when AllowPrivateWebhooks is true!
	_, err = svc.CreateConnection(CreateConnectionInput{
		Name:         "bad-imds",
		Scope:        "platform",
		ProviderType: ProviderTypeExternalHTTP,
		Config: map[string]any{
			"base_url":  "http://169.254.169.254/latest/meta-data/",
			"auth_type": "none",
		},
	}, admin)
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("expected cloud metadata URL rejection, got %v", err)
	}

	// 5. Cross-workspace isolation on ResolveConnectionForWorkspace
	resolvedA, err := svc.ResolveConnectionForWorkspace(wsA.Id, admin.ID, "alpha-mcp")
	if err != nil || resolvedA.AuthHeaders["Authorization"] != "Bearer mcp-secret-token-1234" {
		t.Fatalf("expected workspace A to resolve alpha-mcp: err=%v res=%+v", err, resolvedA)
	}
	if _, err := svc.ResolveConnectionForWorkspace(wsB.Id, admin.ID, "alpha-mcp"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected workspace B to be blocked from workspace A connection, got err=%v", err)
	}
	// Both workspaces can resolve platform-scoped corp-llm
	resolvedB, err := svc.ResolveConnectionForWorkspace(wsB.Id, admin.ID, "corp-llm")
	if err != nil || resolvedB.DefaultModel != "gpt-4o-mini" {
		t.Fatalf("expected workspace B to resolve platform corp-llm: err=%v res=%+v", err, resolvedB)
	}
}

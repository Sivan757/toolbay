package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/functions"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/Sivan757/toolbay/internal/token"
)

func TestSandboxFunctionsAllAuthModesWildcardPinningAndOffline(t *testing.T) {
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	defer func() { _ = app.ResetBootstrapState() }()

	cfg := &config.Config{
		DataDir:               dir,
		Secret:                "0123456789abcdef0123456789abcdef",
		AdminEmail:            "admin@toolbay.local",
		AdminPassword:         "AdminPassword123!",
		SandboxWildcardDomain: "app.toolbay.test",
		SandboxWildcardScheme: "https",
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	casStore, err := cas.New(dir + "/cas")
	if err != nil {
		t.Fatal(err)
	}
	svc := service.NewWithOptions(app, casStore, service.OptionsFromConfig(cfg, service.DefaultOptions().URLResolver))
	if err := svc.BootstrapWorkspaces(); err != nil {
		t.Fatal(err)
	}
	authProvider := auth.NewProvider(app, "")
	signer := token.NewSigner(cfg.Secret)
	authProvider.SetSessionSigner(signer)

	fnSvc := functions.NewService(app, functions.ServiceOptions{
		Secret:  cfg.Secret,
		Enabled: true,
		Access:  svc,
		Data:    svc,
	})

	admin := &auth.Actor{ID: "admin-1", Email: "admin@toolbay.local", Name: "Admin", IsAdmin: true}
	outsider := &auth.Actor{ID: "outsider-1", Email: "out@example.com", Name: "Outsider"}
	_, _ = svc.EnsureUserProfile(outsider, "")

	wsA, err := svc.CreateWorkspace(service.CreateWorkspaceInput{Slug: "team-a", Name: "Team A"}, admin)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = svc.Publish(service.PublishInput{
		Slug:        "app-a",
		Name:        "App A",
		WorkspaceID: wsA.ID,
		Visibility:  "private",
		HTMLBytes:   []byte("<html><body>A</body></html>"),
		Activate:    true,
	}, admin)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = svc.Publish(service.PublishInput{
		Slug:        "app-b",
		Name:        "App B",
		WorkspaceID: wsA.ID,
		Visibility:  "public",
		HTMLBytes:   []byte("<html><body>B</body></html>"),
		Activate:    true,
	}, admin)
	if err != nil {
		t.Fatal(err)
	}

	// Create 4 functions on app-a covering all 4 auth modes
	for _, def := range []functions.CreateFunctionInput{
		{
			Name:     "fn-public",
			Route:    "/pub",
			Methods:  []string{"GET"},
			AuthMode: functions.AuthModePublic,
			Script:   `return { mode: "public", q: ctx.req.query.x || "", auth: ctx.req.header("authorization"), apiKey: ctx.req.header("x-toolbay-api-key") };`,
		},
		{
			Name:     "fn-visitor",
			Route:    "/vis",
			Methods:  []string{"POST"},
			AuthMode: functions.AuthModeVisitor,
			Script:   `return { mode: "visitor", uid: ctx.req.visitor.id, name: ctx.req.visitor.name };`,
		},
		{
			Name:     "fn-workspace",
			Route:    "/ws",
			Methods:  []string{"POST"},
			AuthMode: functions.AuthModeWorkspace,
			Script:   `return { mode: "workspace", actor: ctx.req.actor.id, auth: ctx.req.header("authorization"), apiKey: ctx.req.header("x-toolbay-api-key") };`,
		},
		{
			Name:     "fn-token",
			Route:    "/tok",
			Methods:  []string{"POST"},
			AuthMode: functions.AuthModeToken,
			Script:   `return { mode: "token", actor: ctx.req.actor.id, auth: ctx.req.header("authorization"), apiKey: ctx.req.header("x-toolbay-api-key") };`,
		},
	} {
		if _, err := fnSvc.CreateFunction("app-a", def, admin); err != nil {
			t.Fatalf("create %s: %v", def.Name, err)
		}
	}

	srv := NewSandboxServerWithOptions(":0", svc, signer, SandboxOptions{
		WildcardDomain:   "https://app.toolbay.test",
		AuthProvider:     authProvider,
		FunctionsService: fnSvc,
	})
	handler := srv.Handler

	// 1. Public mode (path mode) -> 200
	req := httptest.NewRequest(http.MethodGet, "http://sandbox.local/_fn/app-a/pub?x=ok", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"q":"ok"`) {
		t.Fatalf("public mode failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Method mismatch -> 405 with Allow header
	req405 := httptest.NewRequest(http.MethodPost, "http://sandbox.local/_fn/app-a/pub", nil)
	rec405 := httptest.NewRecorder()
	handler.ServeHTTP(rec405, req405)
	if rec405.Code != http.StatusMethodNotAllowed || rec405.Header().Get("Allow") != "GET" {
		t.Fatalf("expected 405 Allow=GET, got %d Allow=%q", rec405.Code, rec405.Header().Get("Allow"))
	}

	// 3. Visitor mode: missing cookie -> 401; valid tb_vauth_app-a cookie -> 200
	reqVisNo := httptest.NewRequest(http.MethodPost, "http://sandbox.local/_fn/app-a/vis", nil)
	recVisNo := httptest.NewRecorder()
	handler.ServeHTTP(recVisNo, reqVisNo)
	if recVisNo.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without visitor cookie, got %d", recVisNo.Code)
	}
	vSess, err := signer.IssueVisitorSession("app-a", "vis-9", "Alice", "alice", "", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	reqVisOK := httptest.NewRequest(http.MethodPost, "http://sandbox.local/_fn/app-a/vis", nil)
	reqVisOK.AddCookie(&http.Cookie{Name: visitorAuthCookieName("app-a"), Value: vSess})
	recVisOK := httptest.NewRecorder()
	handler.ServeHTTP(recVisOK, reqVisOK)
	if recVisOK.Code != http.StatusOK || !strings.Contains(recVisOK.Body.String(), `"uid":"vis-9"`) {
		t.Fatalf("visitor auth failed: %d %s", recVisOK.Code, recVisOK.Body.String())
	}

	// 4. Token mode: embed X-ToolBay-Token MUST NOT be accepted as tb_... API token!
	embedTok, err := signer.IssueSandboxToken("app-a", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	reqFakeTok := httptest.NewRequest(http.MethodPost, "http://sandbox.local/_fn/app-a/tok", nil)
	reqFakeTok.Header.Set("X-ToolBay-Token", embedTok)
	recFakeTok := httptest.NewRecorder()
	handler.ServeHTTP(recFakeTok, reqFakeTok)
	if recFakeTok.Code != http.StatusUnauthorized {
		t.Fatalf("embed X-ToolBay-Token MUST be rejected by auth_mode=token, got %d", recFakeTok.Code)
	}

	// Real tb_... token with data:read ONLY -> 403 on POST; token with data:write -> 200!
	readTok, err := svc.CreateAPIToken("read-only", []string{"data:read"}, admin)
	if err != nil {
		t.Fatal(err)
	}
	reqRO := httptest.NewRequest(http.MethodPost, "http://sandbox.local/_fn/app-a/tok", nil)
	reqRO.Header.Set("Authorization", "Bearer "+readTok.RawToken)
	recRO := httptest.NewRecorder()
	handler.ServeHTTP(recRO, reqRO)
	if recRO.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for data:read token on POST, got %d: %s", recRO.Code, recRO.Body.String())
	}

	writeTok, err := svc.CreateAPIToken("write-tok", []string{"data:write"}, admin)
	if err != nil {
		t.Fatal(err)
	}
	reqRW := httptest.NewRequest(http.MethodPost, "http://sandbox.local/_fn/app-a/tok", nil)
	reqRW.Header.Set("Authorization", "Bearer "+writeTok.RawToken)
	reqRW.Header.Set("X-ToolBay-API-Key", writeTok.RawToken)
	recRW := httptest.NewRecorder()
	handler.ServeHTTP(recRW, reqRW)
	if recRW.Code != http.StatusOK || !strings.Contains(recRW.Body.String(), `"mode":"token"`) {
		t.Fatalf("expected 200 for data:write token, got %d: %s", recRW.Code, recRW.Body.String())
	}
	if strings.Contains(recRW.Body.String(), writeTok.RawToken) {
		t.Fatalf("SECURITY FAILURE: tb_ API token leaked into ctx.req.headers on token route: %s", recRW.Body.String())
	}

	// 5. Workspace mode: outsider token -> 403; workspace member/admin -> 200 (and auth headers stripped!)
	outsiderTok, err := svc.CreateAPIToken("out-tok", []string{"data:write"}, outsider)
	if err != nil {
		t.Fatal(err)
	}
	reqOut := httptest.NewRequest(http.MethodPost, "http://sandbox.local/_fn/app-a/ws", nil)
	reqOut.Header.Set("Authorization", "Bearer "+outsiderTok.RawToken)
	recOut := httptest.NewRecorder()
	handler.ServeHTTP(recOut, reqOut)
	if recOut.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for outsider on workspace-mode private app, got %d: %s", recOut.Code, recOut.Body.String())
	}
	reqWSOK := httptest.NewRequest(http.MethodPost, "http://sandbox.local/_fn/app-a/ws", nil)
	reqWSOK.Header.Set("Authorization", "Bearer "+writeTok.RawToken)
	reqWSOK.Header.Set("X-ToolBay-API-Key", writeTok.RawToken)
	recWSOK := httptest.NewRecorder()
	handler.ServeHTTP(recWSOK, reqWSOK)
	if recWSOK.Code != http.StatusOK || !strings.Contains(recWSOK.Body.String(), `"mode":"workspace"`) {
		t.Fatalf("expected 200 for workspace member, got %d: %s", recWSOK.Code, recWSOK.Body.String())
	}
	if strings.Contains(recWSOK.Body.String(), writeTok.RawToken) {
		t.Fatalf("SECURITY FAILURE: credentials leaked into ctx.req.headers on workspace route: %s", recWSOK.Body.String())
	}

	// Public route strips tb_ bearer & X-ToolBay-API-Key, while preserving custom webhook Authorization headers
	reqPubStrip := httptest.NewRequest(http.MethodGet, "http://sandbox.local/_fn/app-a/pub", nil)
	reqPubStrip.Header.Set("Authorization", "Bearer tb_should_not_leak")
	reqPubStrip.Header.Set("X-ToolBay-API-Key", "tb_should_not_leak_2")
	recPubStrip := httptest.NewRecorder()
	handler.ServeHTTP(recPubStrip, reqPubStrip)
	if strings.Contains(recPubStrip.Body.String(), "tb_should_not_leak") {
		t.Fatalf("SECURITY FAILURE: tb_ credentials leaked into public ctx.req.headers: %s", recPubStrip.Body.String())
	}
	reqPubCustom := httptest.NewRequest(http.MethodGet, "http://sandbox.local/_fn/app-a/pub", nil)
	reqPubCustom.Header.Set("Authorization", "WebhookSig custom-hmac-123")
	recPubCustom := httptest.NewRecorder()
	handler.ServeHTTP(recPubCustom, reqPubCustom)
	if !strings.Contains(recPubCustom.Body.String(), `"auth":"WebhookSig custom-hmac-123"`) {
		t.Fatalf("expected non-tb_ webhook Authorization preserved on public route, got %s", recPubCustom.Body.String())
	}

	// 6. Wildcard host isolation: app-b.app.toolbay.test/_fn/app-a/pub MUST NOT invoke app-a!
	reqCross := httptest.NewRequest(http.MethodGet, "https://app-b.app.toolbay.test/_fn/app-a/pub", nil)
	recCross := httptest.NewRecorder()
	handler.ServeHTTP(recCross, reqCross)
	if recCross.Code != http.StatusNotFound {
		t.Fatalf("wildcard host MUST pin slug to hostSlug (expected 404, got %d: %s)", recCross.Code, recCross.Body.String())
	}
	// Wildcard root mode on app-a.app.toolbay.test/_fn/pub -> 200!
	reqWildRoot := httptest.NewRequest(http.MethodGet, "https://app-a.app.toolbay.test/_fn/pub?x=wild", nil)
	recWildRoot := httptest.NewRecorder()
	handler.ServeHTTP(recWildRoot, reqWildRoot)
	if recWildRoot.Code != http.StatusOK {
		t.Fatalf("wildcard root mode failed: %d %s", recWildRoot.Code, recWildRoot.Body.String())
	}
	var wildBody map[string]any
	_ = json.Unmarshal(recWildRoot.Body.Bytes(), &wildBody)
	if wildBody["q"] != "wild" {
		t.Fatalf("unexpected wildcard root body: %+v", wildBody)
	}

	// 7. Offline tool rejects /_fn/ with 410 Gone
	if _, err := svc.SetLifecycle("app-a", service.SetLifecycleInput{Status: service.LifecycleOffline}, admin); err != nil {
		t.Fatalf("set offline: %v", err)
	}
	reqOff := httptest.NewRequest(http.MethodGet, "http://sandbox.local/_fn/app-a/pub", nil)
	recOff := httptest.NewRecorder()
	handler.ServeHTTP(recOff, reqOff)
	if recOff.Code != http.StatusGone {
		t.Fatalf("expected 410 Gone for offline tool, got %d: %s", recOff.Code, recOff.Body.String())
	}
}

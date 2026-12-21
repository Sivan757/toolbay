package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/Sivan757/toolbay/internal/token"
)

func TestProfileAndVisitorGrantsAPI(t *testing.T) {
	svc, authProvider, signer, mux, sandboxSrv := makeAPITestEnv(t)

	doJSON := func(method, path, bearer string, body any) *httptest.ResponseRecorder {
		var rdr io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = bytes.NewReader(raw)
		}
		req := httptest.NewRequest(method, path, rdr)
		req.Header.Set("Content-Type", "application/json")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	regOwner, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "pg-owner@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "GrantOwner",
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	regUser, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "pg-user@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "VisitorOld",
	})
	if err != nil {
		t.Fatalf("register user: %v", err)
	}
	_, _ = svc.EnsureUserProfile(&regOwner.User, "")
	_, _ = svc.EnsureUserProfile(&regUser.User, "")

	// Publish a public micro-app and an offline micro-app.
	pubRec := doJSON(http.MethodPost, "/api/toolbay/tools/publish", regOwner.Token, map[string]any{
		"slug":        "consent-demo",
		"name":        "授权演示",
		"description": "用于测试授权流程",
		"category":    "效率",
		"visibility":  "public",
		"html":        "<html><body><h1>Consent Demo</h1></body></html>",
	})
	if pubRec.Code != http.StatusCreated {
		t.Fatalf("publish consent-demo: %d %s", pubRec.Code, pubRec.Body.String())
	}
	offRec := doJSON(http.MethodPost, "/api/toolbay/tools/publish", regOwner.Token, map[string]any{
		"slug":       "consent-offline",
		"name":       "已下线应用",
		"visibility": "public",
		"html":       "<html><body>offline</body></html>",
	})
	if offRec.Code != http.StatusCreated {
		t.Fatalf("publish consent-offline: %d %s", offRec.Code, offRec.Body.String())
	}
	if _, err := svc.SetLifecycle("consent-offline", service.SetLifecycleInput{Status: service.LifecycleOffline}, &regOwner.User); err != nil {
		t.Fatalf("offline lifecycle: %v", err)
	}

	// Create a scoped API token and verify all 5 endpoints reject it with 403.
	scopedTok, err := svc.CreateAPITokenWithOptions("scoped", []string{"deploy", "read"}, []string{"consent-demo"}, &regOwner.User)
	if err != nil {
		t.Fatalf("create scoped token: %v", err)
	}
	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodPatch, "/api/toolbay/me", map[string]any{"name": "Hack"}},
		{http.MethodGet, "/api/toolbay/auth/grants", nil},
		{http.MethodDelete, "/api/toolbay/auth/grants/consent-demo", nil},
		{http.MethodGet, "/api/toolbay/oauth/sandbox-info?slug=consent-demo", nil},
		{http.MethodPost, "/api/toolbay/oauth/sandbox-authorize", map[string]any{"slug": "consent-demo", "origin": "https://consent-demo.app.toolbay.kapukapu.cn"}},
	} {
		rec := doJSON(tc.method, tc.path, scopedTok.RawToken, tc.body)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("scoped token %s %s expected 403, got %d: %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// Issue a Studio Session JWT for regUser to verify InvalidateUser clears cache immediately.
	sessJWT, err := signer.IssueStudioSession(token.StudioSessionClaims{
		UserID: regUser.User.ID,
		Email:  regUser.User.Email,
		Name:   "VisitorOld",
		Handle: "old_handle",
		Avatar: "https://cdn.example.com/old.png",
		Role:   "user",
	}, time.Hour)
	if err != nil {
		t.Fatalf("issue studio session: %v", err)
	}

	// PATCH /api/toolbay/me updates name, handle, avatar_url.
	patchRec := doJSON(http.MethodPatch, "/api/toolbay/me", sessJWT, map[string]any{
		"name":       "小贝",
		"handle":     "xiaobei_1",
		"avatar_url": "https://cdn.example.com/xiaobei.png",
	})
	if patchRec.Code != http.StatusOK {
		t.Fatalf("PATCH /me: %d %s", patchRec.Code, patchRec.Body.String())
	}
	var patchResp struct {
		User auth.Actor `json:"user"`
	}
	_ = json.Unmarshal(patchRec.Body.Bytes(), &patchResp)
	if patchResp.User.Name != "小贝" || patchResp.User.Handle != "xiaobei_1" || patchResp.User.Avatar != "https://cdn.example.com/xiaobei.png" {
		t.Fatalf("unexpected PATCH /me response: %s", patchRec.Body.String())
	}

	// Duplicate handle (taken by regUser) returns 409 for regOwner.
	dupRec := doJSON(http.MethodPatch, "/api/toolbay/me", regOwner.Token, map[string]any{"handle": "XIAOBEI_1"})
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate handle, got %d: %s", dupRec.Code, dupRec.Body.String())
	}

	// Invalid avatar URL returns 400.
	badAvatarRec := doJSON(http.MethodPatch, "/api/toolbay/me", sessJWT, map[string]any{"avatar_url": "javascript:alert(1)"})
	if badAvatarRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for javascript avatar, got %d: %s", badAvatarRec.Code, badAvatarRec.Body.String())
	}

	// Clear avatar_url and confirm immediate reflection on cached Studio JWT via GET /api/toolbay/me.
	clearRec := doJSON(http.MethodPatch, "/api/toolbay/me", sessJWT, map[string]any{"avatar_url": ""})
	if clearRec.Code != http.StatusOK {
		t.Fatalf("clear avatar: %d %s", clearRec.Code, clearRec.Body.String())
	}
	meRec := doJSON(http.MethodGet, "/api/toolbay/me", sessJWT, nil)
	if meRec.Code != http.StatusOK {
		t.Fatalf("GET /me: %d %s", meRec.Code, meRec.Body.String())
	}
	var meResp struct {
		User auth.Actor `json:"user"`
	}
	_ = json.Unmarshal(meRec.Body.Bytes(), &meResp)
	if meResp.User.Name != "小贝" || meResp.User.Avatar != "" || meResp.User.Handle != "xiaobei_1" {
		t.Fatalf("expected immediate profile refresh after InvalidateUser, got %+v", meResp.User)
	}

	// GET /api/toolbay/oauth/sandbox-info error cases.
	if rec := doJSON(http.MethodGet, "/api/toolbay/oauth/sandbox-info", sessJWT, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 missing slug, got %d", rec.Code)
	}
	if rec := doJSON(http.MethodGet, "/api/toolbay/oauth/sandbox-info?slug=no-such-app", sessJWT, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 unknown slug, got %d", rec.Code)
	}
	if rec := doJSON(http.MethodGet, "/api/toolbay/oauth/sandbox-info?slug=consent-offline", sessJWT, nil); rec.Code != http.StatusGone {
		t.Fatalf("expected 410 offline slug, got %d", rec.Code)
	}

	// GET /api/toolbay/oauth/sandbox-info before grant (must NOT leak email/role/is_admin).
	infoRec := doJSON(http.MethodGet, "/api/toolbay/oauth/sandbox-info?slug=consent-demo", sessJWT, nil)
	if infoRec.Code != http.StatusOK {
		t.Fatalf("sandbox-info: %d %s", infoRec.Code, infoRec.Body.String())
	}
	rawInfo := infoRec.Body.String()
	if strings.Contains(rawInfo, "pg-user@example.com") || strings.Contains(rawInfo, `"is_admin"`) || strings.Contains(rawInfo, `"role"`) {
		t.Fatalf("sandbox-info leaked sensitive user fields: %s", rawInfo)
	}
	var infoResp struct {
		Slug          string                  `json:"slug"`
		ToolName      string                  `json:"tool_name"`
		Description   string                  `json:"description"`
		Category      string                  `json:"category"`
		OwnerName     string                  `json:"owner_name"`
		Granted       bool                    `json:"granted"`
		GrantedScopes []string                `json:"granted_scopes"`
		User          service.VisitorIdentity `json:"user"`
	}
	_ = json.Unmarshal(infoRec.Body.Bytes(), &infoResp)
	if infoResp.Slug != "consent-demo" || infoResp.ToolName != "授权演示" || infoResp.OwnerName != "GrantOwner" || infoResp.Granted || infoResp.GrantedScopes == nil || len(infoResp.GrantedScopes) != 0 || infoResp.User.Name != "小贝" {
		t.Fatalf("unexpected sandbox-info payload: %s", rawInfo)
	}

	origin := "https://consent-demo.app.toolbay.kapukapu.cn"

	// 1. silent=true without grant -> 403 consent_required.
	silentRec := doJSON(http.MethodPost, "/api/toolbay/oauth/sandbox-authorize", sessJWT, map[string]any{
		"slug":   "consent-demo",
		"origin": origin,
		"silent": true,
	})
	if silentRec.Code != http.StatusForbidden || !strings.Contains(silentRec.Body.String(), `"consent_required":true`) {
		t.Fatalf("expected 403 consent_required before grant, got %d: %s", silentRec.Code, silentRec.Body.String())
	}

	// 2. remember=false issues code without persisting grant.
	noRemRec := doJSON(http.MethodPost, "/api/toolbay/oauth/sandbox-authorize", sessJWT, map[string]any{
		"slug":     "consent-demo",
		"origin":   origin,
		"remember": false,
	})
	if noRemRec.Code != http.StatusOK {
		t.Fatalf("remember=false authorize: %d %s", noRemRec.Code, noRemRec.Body.String())
	}
	if rec := doJSON(http.MethodGet, "/api/toolbay/auth/grants", sessJWT, nil); !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("expected empty grants after remember=false, got %s", rec.Body.String())
	}

	// 3. Invalid scope rejected with 400.
	badScopeRec := doJSON(http.MethodPost, "/api/toolbay/oauth/sandbox-authorize", sessJWT, map[string]any{
		"slug":   "consent-demo",
		"origin": origin,
		"scopes": []string{"email"},
	})
	if badScopeRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid scope email, got %d: %s", badScopeRec.Code, badScopeRec.Body.String())
	}

	// 4. Least-privilege scopes: ["id"] with remember=true -> empty name/handle/avatar in code & response!
	idOnlyRec := doJSON(http.MethodPost, "/api/toolbay/oauth/sandbox-authorize", sessJWT, map[string]any{
		"slug":     "consent-demo",
		"origin":   origin,
		"scopes":   []string{"id"},
		"remember": true,
	})
	if idOnlyRec.Code != http.StatusOK {
		t.Fatalf("id-only authorize: %d %s", idOnlyRec.Code, idOnlyRec.Body.String())
	}
	var idOnlyResp struct {
		Code   string                  `json:"code"`
		Scopes []string                `json:"scopes"`
		User   service.VisitorIdentity `json:"user"`
	}
	_ = json.Unmarshal(idOnlyRec.Body.Bytes(), &idOnlyResp)
	if idOnlyResp.User.ID != regUser.User.ID || idOnlyResp.User.Name != "" || idOnlyResp.User.Handle != "" || idOnlyResp.User.Avatar != "" {
		t.Fatalf("expected id-only user without profile fields, got %s", idOnlyRec.Body.String())
	}
	if len(idOnlyResp.Scopes) != 1 || idOnlyResp.Scopes[0] != "id" {
		t.Fatalf("unexpected scopes: %+v", idOnlyResp.Scopes)
	}

	// Exchange the id-only code at the sandbox server and verify leaked fields are empty.
	sbTok, _ := signer.IssueSandboxToken("consent-demo", time.Hour)
	exReq := httptest.NewRequest(http.MethodPost, origin+"/_data/consent-demo/auth/exchange", strings.NewReader(`{"code":"`+idOnlyResp.Code+`"}`))
	exReq.Header.Set("Content-Type", "application/json")
	exReq.Header.Set("X-ToolBay-Token", sbTok)
	exRec := httptest.NewRecorder()
	sandboxSrv.Handler.ServeHTTP(exRec, exReq)
	if exRec.Code != http.StatusOK {
		t.Fatalf("sandbox auth/exchange: %d %s", exRec.Code, exRec.Body.String())
	}
	var exResp struct {
		User service.VisitorIdentity `json:"user"`
	}
	_ = json.Unmarshal(exRec.Body.Bytes(), &exResp)
	if exResp.User.ID != regUser.User.ID || exResp.User.Name != "" || exResp.User.Handle != "" || exResp.User.Avatar != "" {
		t.Fatalf("exchanged id-only session leaked profile fields: %s", exRec.Body.String())
	}

	// 5. silent=true asking for ["id","profile"] when grant is only ["id"] -> 403 consent_required.
	upgradeSilentRec := doJSON(http.MethodPost, "/api/toolbay/oauth/sandbox-authorize", sessJWT, map[string]any{
		"slug":   "consent-demo",
		"origin": origin,
		"scopes": []string{"id", "profile"},
		"silent": true,
	})
	if upgradeSilentRec.Code != http.StatusForbidden || !strings.Contains(upgradeSilentRec.Body.String(), `"consent_required":true`) {
		t.Fatalf("expected 403 consent_required when scope exceeds grant, got %d: %s", upgradeSilentRec.Code, upgradeSilentRec.Body.String())
	}

	// 6. Explicit upgrade to ["id","profile"] with remember=true.
	fullRec := doJSON(http.MethodPost, "/api/toolbay/oauth/sandbox-authorize", sessJWT, map[string]any{
		"slug":     "consent-demo",
		"origin":   origin,
		"scopes":   []string{"id", "profile"},
		"remember": true,
	})
	if fullRec.Code != http.StatusOK {
		t.Fatalf("full authorize: %d %s", fullRec.Code, fullRec.Body.String())
	}

	// 7. silent=true asking for ["id"] succeeds with id-only identity and does NOT narrow stored grant.
	narrowSilentRec := doJSON(http.MethodPost, "/api/toolbay/oauth/sandbox-authorize", sessJWT, map[string]any{
		"slug":   "consent-demo",
		"origin": origin,
		"scopes": []string{"id"},
		"silent": true,
	})
	if narrowSilentRec.Code != http.StatusOK {
		t.Fatalf("expected silent id-only under profile grant to succeed, got %d: %s", narrowSilentRec.Code, narrowSilentRec.Body.String())
	}
	var narrowResp struct {
		User service.VisitorIdentity `json:"user"`
	}
	_ = json.Unmarshal(narrowSilentRec.Body.Bytes(), &narrowResp)
	if narrowResp.User.Name != "" || narrowResp.User.Handle != "" || narrowResp.User.Avatar != "" {
		t.Fatalf("expected silent id-only response to omit profile fields, got %s", narrowSilentRec.Body.String())
	}

	// 8. GET /api/toolbay/auth/grants still shows ["id","profile"].
	grantsRec := doJSON(http.MethodGet, "/api/toolbay/auth/grants", sessJWT, nil)
	if grantsRec.Code != http.StatusOK {
		t.Fatalf("GET /auth/grants: %d %s", grantsRec.Code, grantsRec.Body.String())
	}
	var grantsResp struct {
		Items []service.VisitorGrantDTO `json:"items"`
	}
	_ = json.Unmarshal(grantsRec.Body.Bytes(), &grantsResp)
	if len(grantsResp.Items) != 1 || grantsResp.Items[0].Slug != "consent-demo" || len(grantsResp.Items[0].Scopes) != 2 || grantsResp.Items[0].ToolName != "授权演示" {
		t.Fatalf("unexpected grants list: %s", grantsRec.Body.String())
	}

	// 9. DELETE /api/toolbay/auth/grants/consent-demo revokes the grant.
	delRec := doJSON(http.MethodDelete, "/api/toolbay/auth/grants/consent-demo", sessJWT, nil)
	if delRec.Code != http.StatusOK || !strings.Contains(delRec.Body.String(), `"revoked":true`) {
		t.Fatalf("DELETE /auth/grants/consent-demo: %d %s", delRec.Code, delRec.Body.String())
	}
	if rec := doJSON(http.MethodDelete, "/api/toolbay/auth/grants/consent-demo", sessJWT, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting already-revoked grant, got %d", rec.Code)
	}
	if rec := doJSON(http.MethodPost, "/api/toolbay/oauth/sandbox-authorize", sessJWT, map[string]any{"slug": "consent-demo", "origin": origin, "silent": true}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 consent_required after revocation, got %d", rec.Code)
	}

	// 10. OpenAPI 3.1 includes the new endpoints.
	oaRec := doJSON(http.MethodGet, "/api/v2/openapi.json", "", nil)
	if oaRec.Code != http.StatusOK {
		t.Fatalf("openapi.json: %d", oaRec.Code)
	}
	oaBody := oaRec.Body.String()
	for _, p := range []string{
		`"/api/toolbay/me"`,
		`"/api/toolbay/auth/grants"`,
		`"/api/toolbay/auth/grants/{slugOrToolId}"`,
		`"/api/toolbay/oauth/sandbox-info"`,
		`"/api/toolbay/oauth/sandbox-authorize"`,
	} {
		if !strings.Contains(oaBody, p) {
			t.Fatalf("openapi.json missing path %s", p)
		}
	}
}

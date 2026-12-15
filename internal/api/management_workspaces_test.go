package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/service"
)

func TestWorkspaceTokenOAuthAndScopeGuards(t *testing.T) {
	svc, authProvider, _, mux, _ := makeAPITestEnv(t)

	regOwner, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "ws-sec-owner@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "WSSecOwner",
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	regMember, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "ws-sec-member@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "WSSecMember",
	})
	if err != nil {
		t.Fatalf("register member: %v", err)
	}
	_, _ = svc.EnsureUserProfile(&regOwner.User, "")
	_, _ = svc.EnsureUserProfile(&regMember.User, "")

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

	// Create two team workspaces and publish one tool in each.
	wsARec := doJSON(http.MethodPost, "/api/toolbay/workspaces", regOwner.Token, map[string]any{
		"slug": "sec-ws-a",
		"name": "Sec WS A",
	})
	if wsARec.Code != http.StatusCreated {
		t.Fatalf("create wsA: %d %s", wsARec.Code, wsARec.Body.String())
	}
	var wsAResp struct {
		Workspace service.WorkspaceDTO `json:"workspace"`
	}
	_ = json.Unmarshal(wsARec.Body.Bytes(), &wsAResp)

	wsBRec := doJSON(http.MethodPost, "/api/toolbay/workspaces", regOwner.Token, map[string]any{
		"slug": "sec-ws-b",
		"name": "Sec WS B",
	})
	if wsBRec.Code != http.StatusCreated {
		t.Fatalf("create wsB: %d %s", wsBRec.Code, wsBRec.Body.String())
	}
	var wsBResp struct {
		Workspace service.WorkspaceDTO `json:"workspace"`
	}
	_ = json.Unmarshal(wsBRec.Body.Bytes(), &wsBResp)

	for _, item := range []struct {
		slug string
		wsID string
	}{
		{"ws-sec-app-a", wsAResp.Workspace.ID},
		{"ws-sec-app-b", wsBResp.Workspace.ID},
	} {
		rec := doJSON(http.MethodPost, "/api/toolbay/tools/publish", regOwner.Token, map[string]any{
			"slug":         item.slug,
			"name":         item.slug,
			"visibility":   "private",
			"workspace_id": item.wsID,
			"html":         "<html><body>ok</body></html>",
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("publish %s: %d %s", item.slug, rec.Code, rec.Body.String())
		}
	}

	// 1. Workspace-scoped API token MUST be blocked from OAuth escalation & visitor auth endpoints.
	wsTokRes, err := svc.CreateAPITokenWithWorkspace("WS-A Scoped", []string{"deploy", "read"}, nil, wsAResp.Workspace.ID, &regOwner.User)
	if err != nil {
		t.Fatalf("CreateAPITokenWithWorkspace: %v", err)
	}
	wsTok := wsTokRes.RawToken

	if rec := doJSON(http.MethodPost, "/api/toolbay/oauth/authorize", wsTok, map[string]any{
		"client_id":             "toolbay-cli",
		"redirect_uri":          "http://127.0.0.1:9999/cb",
		"code_challenge":        "abc",
		"code_challenge_method": "S256",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on /oauth/authorize for workspace-scoped token, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodPost, "/api/toolbay/oauth/device/approve", wsTok, map[string]any{
		"user_code": "ABCD-1234",
		"action":    "approve",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on /oauth/device/approve for workspace-scoped token, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodPost, "/api/toolbay/oauth/sandbox-authorize", wsTok, map[string]any{
		"slug":   "ws-sec-app-a",
		"origin": "http://127.0.0.1:6081",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on /oauth/sandbox-authorize for workspace-scoped token, got %d: %s", rec.Code, rec.Body.String())
	}

	// Workspace-scoped token calling /console/overview MUST only return wsA tools.
	ovRec := doJSON(http.MethodGet, "/api/toolbay/console/overview?days=7", wsTok, nil)
	if ovRec.Code != http.StatusOK {
		t.Fatalf("console overview: %d %s", ovRec.Code, ovRec.Body.String())
	}
	var ovResp struct {
		Tools []service.ToolDTO `json:"tools"`
	}
	_ = json.Unmarshal(ovRec.Body.Bytes(), &ovResp)
	if len(ovResp.Tools) != 1 || ovResp.Tools[0].Slug != "ws-sec-app-a" {
		t.Fatalf("expected console overview isolated to ws-sec-app-a, got %+v", ovResp.Tools)
	}

	// 2. Read-only unscoped API token can GET workspaces/members, MUST get 403 on mutations.
	roTokRes, err := svc.CreateAPIToken("Read Only", []string{"read"}, &regOwner.User)
	if err != nil {
		t.Fatalf("create read-only token: %v", err)
	}
	roTok := roTokRes.RawToken

	if rec := doJSON(http.MethodGet, "/api/toolbay/workspaces", roTok, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 GET /workspaces with read token, got %d", rec.Code)
	}
	if rec := doJSON(http.MethodGet, "/api/toolbay/workspaces/sec-ws-a", roTok, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 GET /workspaces/{slug} with read token, got %d", rec.Code)
	}
	if rec := doJSON(http.MethodGet, "/api/toolbay/workspaces/sec-ws-a/members", roTok, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 GET /workspaces/{slug}/members with read token, got %d", rec.Code)
	}
	if rec := doJSON(http.MethodPost, "/api/toolbay/workspaces", roTok, map[string]any{
		"slug": "ro-blocked",
		"name": "RO Blocked",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 POST /workspaces with read token, got %d", rec.Code)
	}
	if rec := doJSON(http.MethodPatch, "/api/toolbay/workspaces/sec-ws-a", roTok, map[string]any{
		"name": "Hijacked",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 PATCH /workspaces/{slug} with read token, got %d", rec.Code)
	}
	if rec := doJSON(http.MethodDelete, "/api/toolbay/workspaces/sec-ws-a", roTok, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 DELETE /workspaces/{slug} with read token, got %d", rec.Code)
	}
	if rec := doJSON(http.MethodPost, "/api/toolbay/workspaces/sec-ws-a/members", roTok, map[string]any{
		"email": "ws-sec-member@example.com",
		"role":  "developer",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 POST /workspaces/{slug}/members with read token, got %d", rec.Code)
	}
	if rec := doJSON(http.MethodPatch, "/api/toolbay/workspaces/sec-ws-a/members/"+regMember.User.ID, roTok, map[string]any{
		"role": "viewer",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 PATCH /workspaces/{slug}/members/{id} with read token, got %d", rec.Code)
	}
	if rec := doJSON(http.MethodDelete, "/api/toolbay/workspaces/sec-ws-a/members/"+regMember.User.ID, roTok, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 DELETE /workspaces/{slug}/members/{id} with read token, got %d", rec.Code)
	}

	// Deploy-only token (without delete) can add/remove members & patch workspace, but CANNOT delete workspace.
	deployTokRes, err := svc.CreateAPIToken("Deploy Only", []string{"deploy", "read"}, &regOwner.User)
	if err != nil {
		t.Fatalf("create deploy token: %v", err)
	}
	deployTok := deployTokRes.RawToken
	if rec := doJSON(http.MethodPost, "/api/toolbay/workspaces/sec-ws-a/members", deployTok, map[string]any{
		"email": "ws-sec-member@example.com",
		"role":  "developer",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 adding member with deploy token, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodDelete, "/api/toolbay/workspaces/sec-ws-a", deployTok, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 deleting workspace with deploy-only token (missing delete scope), got %d", rec.Code)
	}
}

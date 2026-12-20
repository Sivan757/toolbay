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

func TestWorkspaceStorageEndpoint(t *testing.T) {
	svc, authProvider, _, mux, _ := makeAPITestEnv(t)

	regOwner, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "stor-owner@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "StorOwner",
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	regOther, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "stor-other@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "StorOther",
	})
	if err != nil {
		t.Fatalf("register other: %v", err)
	}
	_, _ = svc.EnsureUserProfile(&regOwner.User, "")
	_, _ = svc.EnsureUserProfile(&regOther.User, "")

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

	wsRec := doJSON(http.MethodPost, "/api/toolbay/workspaces", regOwner.Token, map[string]any{
		"slug": "api-stor-ws",
		"name": "API Storage WS",
	})
	if wsRec.Code != http.StatusCreated {
		t.Fatalf("create ws: %d %s", wsRec.Code, wsRec.Body.String())
	}
	var wsResp struct {
		Workspace service.WorkspaceDTO `json:"workspace"`
	}
	_ = json.Unmarshal(wsRec.Body.Bytes(), &wsResp)

	pubRec := doJSON(http.MethodPost, "/api/toolbay/tools/publish", regOwner.Token, map[string]any{
		"slug":         "api-stor-app",
		"name":         "API Storage App",
		"visibility":   "public",
		"workspace_id": wsResp.Workspace.ID,
		"html":         "<html><body>hello storage</body></html>",
	})
	if pubRec.Code != http.StatusCreated {
		t.Fatalf("publish tool: %d %s", pubRec.Code, pubRec.Body.String())
	}

	path := "/api/v2/workspaces/" + wsResp.Workspace.ID + "/storage"
	// 1. Unauthenticated -> 401
	if rec := doJSON(http.MethodGet, path, "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauth, got %d", rec.Code)
	}
	// 2. Non-member -> 403
	if rec := doJSON(http.MethodGet, path, regOther.Token, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 non-member, got %d %s", rec.Code, rec.Body.String())
	}
	// 3. Owner -> 200 with exact contract keys
	okRec := doJSON(http.MethodGet, path, regOwner.Token, nil)
	if okRec.Code != http.StatusOK {
		t.Fatalf("expected 200 owner, got %d %s", okRec.Code, okRec.Body.String())
	}
	var sum service.WorkspaceStorageSummary
	if err := json.Unmarshal(okRec.Body.Bytes(), &sum); err != nil {
		t.Fatalf("unmarshal storage summary: %v", err)
	}
	if sum.WorkspaceID != wsResp.Workspace.ID || sum.WorkspaceSlug != "api-stor-ws" {
		t.Fatalf("unexpected workspace summary: %+v", sum)
	}
	if sum.Totals.ToolCount != 1 || sum.Totals.VersionCount != 1 || sum.Totals.CASBytes <= 0 {
		t.Fatalf("unexpected totals: %+v", sum.Totals)
	}
	if len(sum.Apps) != 1 || sum.Apps[0].Slug != "api-stor-app" {
		t.Fatalf("unexpected apps: %+v", sum.Apps)
	}
	if sum.Bindings.APITokens == nil || sum.Bindings.NotifyRules == nil {
		t.Fatalf("expected non-nil binding slices, got %+v", sum.Bindings)
	}

	// 4. OpenAPI contract includes new endpoint
	oaRec := doJSON(http.MethodGet, "/api/v2/openapi.json", "", nil)
	if oaRec.Code != http.StatusOK {
		t.Fatalf("openapi: %d", oaRec.Code)
	}
	var spec struct {
		Paths map[string]any `json:"paths"`
	}
	_ = json.Unmarshal(oaRec.Body.Bytes(), &spec)
	if _, ok := spec.Paths["/api/v2/workspaces/{id}/storage"]; !ok {
		t.Fatalf("expected /api/v2/workspaces/{id}/storage in openapi.json")
	}
}

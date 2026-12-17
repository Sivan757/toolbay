package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/service"
)

func readZIPMap(t *testing.T, data []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open returned zip: %v", err)
	}
	out := make(map[string]string, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open zip entry %s: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read zip entry %s: %v", f.Name, err)
		}
		out[f.Name] = string(b)
	}
	return out
}

func makeMultiFileZIP(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func TestPullToolBundleEndpointsAndPermissions(t *testing.T) {
	svc, authProvider, _, mux, _ := makeAPITestEnv(t)

	regOwner, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "pull-owner@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "PullOwner",
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	regDev, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "pull-dev@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "PullDev",
	})
	if err != nil {
		t.Fatalf("register dev: %v", err)
	}
	regViewer, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "pull-viewer@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "PullViewer",
	})
	if err != nil {
		t.Fatalf("register viewer: %v", err)
	}
	regOutsider, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "pull-outsider@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "PullOutsider",
	})
	if err != nil {
		t.Fatalf("register outsider: %v", err)
	}

	_, _ = svc.EnsureUserProfile(&regOwner.User, "")
	_, _ = svc.EnsureUserProfile(&regDev.User, "")
	_, _ = svc.EnsureUserProfile(&regViewer.User, "")
	_, _ = svc.EnsureUserProfile(&regOutsider.User, "")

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

	// Create team workspace & second isolated workspace.
	wsTeamRec := doJSON(http.MethodPost, "/api/toolbay/workspaces", regOwner.Token, map[string]any{
		"slug": "pull-team",
		"name": "Pull Team",
	})
	if wsTeamRec.Code != http.StatusCreated {
		t.Fatalf("create pull-team: %d %s", wsTeamRec.Code, wsTeamRec.Body.String())
	}
	var wsTeamResp struct {
		Workspace service.WorkspaceDTO `json:"workspace"`
	}
	_ = json.Unmarshal(wsTeamRec.Body.Bytes(), &wsTeamResp)

	wsOtherRec := doJSON(http.MethodPost, "/api/toolbay/workspaces", regOwner.Token, map[string]any{
		"slug": "pull-other",
		"name": "Pull Other",
	})
	if wsOtherRec.Code != http.StatusCreated {
		t.Fatalf("create pull-other: %d %s", wsOtherRec.Code, wsOtherRec.Body.String())
	}
	var wsOtherResp struct {
		Workspace service.WorkspaceDTO `json:"workspace"`
	}
	_ = json.Unmarshal(wsOtherRec.Body.Bytes(), &wsOtherResp)

	if rec := doJSON(http.MethodPost, "/api/toolbay/workspaces/pull-team/members", regOwner.Token, map[string]any{
		"email": "pull-dev@example.com",
		"role":  "developer",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("add developer: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodPost, "/api/toolbay/workspaces/pull-team/members", regOwner.Token, map[string]any{
		"email": "pull-viewer@example.com",
		"role":  "viewer",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("add viewer: %d %s", rec.Code, rec.Body.String())
	}

	rawHTMLV1 := "<!doctype html><html><head><title>Pull v1</title></head><body><h1>Raw v1</h1></body></html>"
	rawHTMLV2 := "<!doctype html><html><head><title>Pull v2</title></head><body><h1>Raw v2</h1></body></html>"
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:        "pull-html",
		Name:        "Pull HTML",
		WorkspaceID: wsTeamResp.Workspace.ID,
		Visibility:  "public",
		HTMLBytes:   []byte(rawHTMLV1),
		Activate:    true,
	}, &regOwner.User); err != nil {
		t.Fatalf("publish html v1: %v", err)
	}
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:      "pull-html",
		Changelog: "v2 html",
		HTMLBytes: []byte(rawHTMLV2),
		Activate:  true,
	}, &regOwner.User); err != nil {
		t.Fatalf("publish html v2: %v", err)
	}

	multiFilesV1 := map[string]string{
		"dist/index.html":    "<html><link rel=\"stylesheet\" href=\"css/app.css\"><body>v1</body></html>",
		"dist/css/app.css":   "body { margin: 0; }",
		"dist/js/bundle.js":  "console.log('v1');",
	}
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:        "pull-zip",
		Name:        "Pull ZIP",
		WorkspaceID: wsTeamResp.Workspace.ID,
		Visibility:  "private",
		ZIPBytes:    makeMultiFileZIP(t, multiFilesV1),
		Activate:    true,
	}, &regOwner.User); err != nil {
		t.Fatalf("publish zip v1: %v", err)
	}

	if _, _, err := svc.Publish(service.PublishInput{
		Slug:        "pull-other-app",
		Name:        "Other App",
		WorkspaceID: wsOtherResp.Workspace.ID,
		Visibility:  "private",
		HTMLBytes:   []byte("<html><body>other</body></html>"),
		Activate:    true,
	}, &regOwner.User); err != nil {
		t.Fatalf("publish other app: %v", err)
	}

	// 1. Default single-HTML active bundle returns raw un-injected HTML + metadata headers.
	recActiveHTML := doJSON(http.MethodGet, "/api/toolbay/tools/pull-html/bundle", regOwner.Token, nil)
	if recActiveHTML.Code != http.StatusOK {
		t.Fatalf("GET active html bundle: %d %s", recActiveHTML.Code, recActiveHTML.Body.String())
	}
	if recActiveHTML.Body.String() != rawHTMLV2 {
		t.Fatalf("expected exact un-injected HTML v2, got %q", recActiveHTML.Body.String())
	}
	if strings.Contains(recActiveHTML.Body.String(), "__TOOLBAY_CTX__") || strings.Contains(recActiveHTML.Body.String(), "/_sdk/toolbay.js") {
		t.Fatalf("source bundle must not contain injected sandbox snippets")
	}
	if cd := recActiveHTML.Header().Get("Content-Disposition"); !strings.Contains(cd, `filename="pull-html-v2.html"`) {
		t.Fatalf("unexpected Content-Disposition: %q", cd)
	}
	if recActiveHTML.Header().Get("X-ToolBay-Version") != "2" || recActiveHTML.Header().Get("X-ToolBay-Source-Type") != "html" {
		t.Fatalf("unexpected metadata headers: ver=%q src=%q", recActiveHTML.Header().Get("X-ToolBay-Version"), recActiveHTML.Header().Get("X-ToolBay-Source-Type"))
	}

	// 2. Single-HTML with ?format=zip returns valid ZIP containing index.html.
	recHTMLZip := doJSON(http.MethodGet, "/api/toolbay/tools/pull-html/bundle?format=zip", regOwner.Token, nil)
	if recHTMLZip.Code != http.StatusOK {
		t.Fatalf("GET html ?format=zip: %d %s", recHTMLZip.Code, recHTMLZip.Body.String())
	}
	if ct := recHTMLZip.Header().Get("Content-Type"); !strings.Contains(ct, "application/zip") {
		t.Fatalf("expected application/zip, got %q", ct)
	}
	if files := readZIPMap(t, recHTMLZip.Body.Bytes()); files["index.html"] != rawHTMLV2 || len(files) != 1 {
		t.Fatalf("unexpected ?format=zip entries: %+v", files)
	}

	// 3. Explicit historical version via /versions/1/bundle and ?version=1 returns v1 raw HTML.
	for _, urlPath := range []string{
		"/api/toolbay/tools/pull-html/versions/1/bundle",
		"/api/toolbay/tools/pull-html/bundle?version=1",
	} {
		recV1 := doJSON(http.MethodGet, urlPath, regDev.Token, nil)
		if recV1.Code != http.StatusOK {
			t.Fatalf("GET %s by developer: %d %s", urlPath, recV1.Code, recV1.Body.String())
		}
		if recV1.Body.String() != rawHTMLV1 {
			t.Fatalf("GET %s expected raw v1, got %q", urlPath, recV1.Body.String())
		}
		if cd := recV1.Header().Get("Content-Disposition"); !strings.Contains(cd, `filename="pull-html-v1.html"`) {
			t.Fatalf("GET %s unexpected filename header: %q", urlPath, cd)
		}
	}

	// 4. Multi-file ZIP bundle exports clean archive with nested paths.
	recMulti := doJSON(http.MethodGet, "/api/toolbay/tools/pull-zip/bundle", regDev.Token, nil)
	if recMulti.Code != http.StatusOK {
		t.Fatalf("GET multi-file bundle: %d %s", recMulti.Code, recMulti.Body.String())
	}
	gotMulti := readZIPMap(t, recMulti.Body.Bytes())
	if len(gotMulti) != 3 ||
		gotMulti["index.html"] != multiFilesV1["dist/index.html"] ||
		gotMulti["css/app.css"] != multiFilesV1["dist/css/app.css"] ||
		gotMulti["js/bundle.js"] != multiFilesV1["dist/js/bundle.js"] {
		t.Fatalf("multi-file ZIP contents mismatch: %+v", gotMulti)
	}

	// 5. RBAC guards: viewer & outsider MUST receive 403 even on public apps.
	if rec := doJSON(http.MethodGet, "/api/toolbay/tools/pull-html/bundle", regViewer.Token, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for workspace viewer, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodGet, "/api/toolbay/tools/pull-html/bundle", regOutsider.Token, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for outsider, got %d: %s", rec.Code, rec.Body.String())
	}

	// 6. Token scope & slug/workspace isolation checks.
	readOnlyTok, err := svc.CreateAPIToken("ReadScoped", []string{"read"}, &regOwner.User)
	if err != nil {
		t.Fatalf("create read token: %v", err)
	}
	if rec := doJSON(http.MethodGet, "/api/toolbay/tools/pull-html/bundle", readOnlyTok.RawToken, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with read token, got %d: %s", rec.Code, rec.Body.String())
	}

	deployNoReadTok, err := svc.CreateAPIToken("DeployWithoutRead", []string{"deploy"}, &regOwner.User)
	if err != nil {
		t.Fatalf("create deploy-only token: %v", err)
	}
	if rec := doJSON(http.MethodGet, "/api/toolbay/tools/pull-html/bundle", deployNoReadTok.RawToken, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for token lacking read scope, got %d: %s", rec.Code, rec.Body.String())
	}

	wsTokRes, err := svc.CreateAPITokenWithWorkspace("WSTeamRead", []string{"read"}, []string{"pull-html"}, wsTeamResp.Workspace.ID, &regOwner.User)
	if err != nil {
		t.Fatalf("create workspace/slug scoped token: %v", err)
	}
	if rec := doJSON(http.MethodGet, "/api/toolbay/tools/pull-html/bundle", wsTokRes.RawToken, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for allowed slug & workspace, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodGet, "/api/toolbay/tools/pull-zip/bundle", wsTokRes.RawToken, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed slug on same workspace, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodGet, "/api/toolbay/tools/pull-other-app/bundle", wsTokRes.RawToken, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for app in another workspace, got %d: %s", rec.Code, rec.Body.String())
	}

	// 7. Validation & 404 errors.
	if rec := doJSON(http.MethodGet, "/api/toolbay/tools/pull-html/bundle?format=tar", regOwner.Token, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid format, got %d", rec.Code)
	}
	if rec := doJSON(http.MethodGet, "/api/toolbay/tools/pull-html/versions/999/bundle", regOwner.Token, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown version, got %d", rec.Code)
	}
	if rec := doJSON(http.MethodGet, "/api/toolbay/tools/no-such-tool/bundle", regOwner.Token, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown tool, got %d", rec.Code)
	}
}

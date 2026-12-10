package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/Sivan757/toolbay/internal/token"
)

func TestParseWildcardDomain(t *testing.T) {
	cases := []struct {
		raw        string
		wantScheme string
		wantDomain string
	}{
		{"app.toolbay.kapukapu.cn", "https", "app.toolbay.kapukapu.cn"},
		{"*.app.toolbay.kapukapu.cn", "https", "app.toolbay.kapukapu.cn"},
		{"https://app.toolbay.kapukapu.cn/", "https", "app.toolbay.kapukapu.cn"},
		{"http://app.local:6081/", "http", "app.local:6081"},
		{"", "", ""},
		{"   ", "", ""},
	}
	for _, tc := range cases {
		gotScheme, gotDomain := config.ParseWildcardDomain(tc.raw)
		if gotScheme != tc.wantScheme || gotDomain != tc.wantDomain {
			t.Errorf("ParseWildcardDomain(%q) = (%q, %q), want (%q, %q)",
				tc.raw, gotScheme, gotDomain, tc.wantScheme, tc.wantDomain)
		}
	}
}

func TestExtractWildcardSlug(t *testing.T) {
	h := &sandboxHandler{wildcardHost: normalizeWildcardHost("https://app.toolbay.kapukapu.cn:6443")}
	cases := []struct {
		host     string
		wantSlug string
		wantOK   bool
	}{
		{"team-lunch.app.toolbay.kapukapu.cn", "team-lunch", true},
		{"team-lunch.app.toolbay.kapukapu.cn:6443", "team-lunch", true},
		{"TEAM-LUNCH.APP.TOOLBAY.KAPUKAPU.CN", "team-lunch", true},
		{"app.toolbay.kapukapu.cn", "", false},
		{"a.b.app.toolbay.kapukapu.cn", "", false},
		{"evil.com", "", false},
	}
	for _, tc := range cases {
		gotSlug, gotOK := h.extractWildcardSlug(tc.host)
		if gotSlug != tc.wantSlug || gotOK != tc.wantOK {
			t.Errorf("extractWildcardSlug(%q) = (%q, %v), want (%q, %v)",
				tc.host, gotSlug, gotOK, tc.wantSlug, tc.wantOK)
		}
	}

	empty := &sandboxHandler{}
	if slug, ok := empty.extractWildcardSlug("team-lunch.app.toolbay.kapukapu.cn"); ok || slug != "" {
		t.Errorf("expected false when wildcardHost is empty, got (%q, %v)", slug, ok)
	}
}

func TestSandboxSDKCacheAndWildcardDataGuard(t *testing.T) {
	srv := NewSandboxServer(":0", nil, token.NewSigner("0123456789abcdef0123456789abcdef"), "app.toolbay.kapukapu.cn", "https://toolbay.kapukapu.cn", nil)

	// Immutable cache when v matches sdkHash
	req := httptest.NewRequest(http.MethodGet, "https://team-lunch.app.toolbay.kapukapu.cn/_sdk/toolbay.js?v="+sdkHash, nil)
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /_sdk/toolbay.js, got %d", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Fatalf("unexpected Cache-Control: %q", cc)
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected non-empty ETag header")
	}

	// 304 on matching If-None-Match
	req304 := httptest.NewRequest(http.MethodGet, "https://team-lunch.app.toolbay.kapukapu.cn/_sdk/toolbay.js?v="+sdkHash, nil)
	req304.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified, got %d", rec304.Code)
	}

	// Cross-slug /_data request on wildcard host is rejected with 403
	reqCross := httptest.NewRequest(http.MethodGet, "/_data/other-tool/kv", nil)
	reqCross.Host = "team-lunch.app.toolbay.kapukapu.cn"
	recCross := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recCross, reqCross)
	if recCross.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-slug wildcard host request, got %d (%s)", recCross.Code, recCross.Body.String())
	}
}

func TestRateLimiter(t *testing.T) {
	rl := newRateLimiter()
	for i := 0; i < 3; i++ {
		if !rl.allow("unlock", "10.0.0.1", 60, 3) {
			t.Fatalf("expected burst request %d to succeed", i)
		}
	}
	if rl.allow("unlock", "10.0.0.1", 60, 3) {
		t.Fatal("expected 4th burst request to be rate-limited")
	}
	if !rl.allow("unlock", "10.0.0.2", 60, 3) {
		t.Fatal("expected separate IP to have independent bucket")
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.1.5:12345"
	if got := ClientIP(req); got != "192.168.1.5" {
		t.Fatalf("ClientIP remote addr = %q, want 192.168.1.5", got)
	}
	req.Header.Set("X-Forwarded-For", "203.0.113.9, 10.0.0.1")
	if got := ClientIP(req); got != "203.0.113.9" {
		t.Fatalf("ClientIP XFF = %q, want 203.0.113.9", got)
	}
}

func newTestSandboxEnv(t *testing.T) (*service.Service, *token.Signer, *http.Server) {
	t.Helper()
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}
	t.Cleanup(func() {
		_ = app.ResetBootstrapState()
	})

	cfg := &config.Config{
		DataDir:       dir,
		AdminEmail:    "admin@toolbay.local",
		AdminPassword: "test-password-123",
		Secret:        "0123456789abcdef0123456789abcdef",
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	casStore, err := cas.New(filepath.Join(dir, "cas"))
	if err != nil {
		t.Fatalf("cas new: %v", err)
	}
	svc := service.New(app, casStore)
	signer := token.NewSigner(cfg.Secret)
	srv := NewSandboxServer(":0", svc, signer, "app.toolbay.kapukapu.cn", "https://toolbay.kapukapu.cn", nil)
	return svc, signer, srv
}

func makeTestZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestSandboxHeadersTrackFeedbackAndPasscode(t *testing.T) {
	svc, signer, srv := newTestSandboxEnv(t)
	actor := &auth.Actor{ID: "u1", Email: "dev@example.com", Name: "Dev", Role: "user", IsAdmin: false}

	zipBytes := makeTestZip(t, map[string]string{
		"index.html": `<!doctype html><html><head><title>Test</title></head><body><h1>Hello</h1><script src="app.js"></script></body></html>`,
		"app.js":     `console.log("ok");`,
	})
	pass := "secret123"
	_, _, err := svc.Publish(service.PublishInput{
		Slug:        "pass-tool",
		Name:        "加密工具 <Demo>",
		Description: "一个测试工具",
		Visibility:  "public",
		Passcode:    &pass,
		ZIPBytes:    zipBytes,
		Activate:    true,
	}, actor)
	if err != nil {
		t.Fatalf("publish tool: %v", err)
	}

	// Set tool data_readonly = true to verify track & feedback still succeed
	readOnly := true
	if _, err := svc.UpdateTool("pass-tool", service.UpdateToolInput{DataReadOnly: &readOnly}, actor); err != nil {
		t.Fatalf("set readonly: %v", err)
	}

	// 1. Unauthenticated HTML request returns 200 passcode prompt with no-store & Permissions-Policy
	reqLocked := httptest.NewRequest(http.MethodGet, "https://pass-tool.app.toolbay.kapukapu.cn/", nil)
	recLocked := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recLocked, reqLocked)
	if recLocked.Code != http.StatusOK {
		t.Fatalf("expected 200 passcode prompt, got %d", recLocked.Code)
	}
	if got := recLocked.Header().Get("Permissions-Policy"); got != "camera=(), microphone=(), geolocation=(), payment=(), usb=()" {
		t.Fatalf("unexpected Permissions-Policy: %q", got)
	}
	if got := recLocked.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %q", got)
	}
	if !strings.Contains(recLocked.Body.String(), "unlockForm") {
		t.Fatalf("expected passcode prompt HTML, got: %s", recLocked.Body.String())
	}

	// 2. Unauthenticated subresource request returns 401
	reqAssetLocked := httptest.NewRequest(http.MethodGet, "https://pass-tool.app.toolbay.kapukapu.cn/app.js", nil)
	recAssetLocked := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recAssetLocked, reqAssetLocked)
	if recAssetLocked.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for locked subresource, got %d", recAssetLocked.Code)
	}

	// 3. Wrong passcode returns 401
	reqWrong := httptest.NewRequest(http.MethodPost, "https://pass-tool.app.toolbay.kapukapu.cn/_unlock", strings.NewReader(`{"passcode":"wrong"}`))
	reqWrong.Header.Set("Content-Type", "application/json")
	recWrong := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recWrong, reqWrong)
	if recWrong.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong passcode, got %d", recWrong.Code)
	}

	// 4. Correct passcode unlocks and sets tb_pass_pass-tool HttpOnly cookie
	reqOK := httptest.NewRequest(http.MethodPost, "https://pass-tool.app.toolbay.kapukapu.cn/_unlock", strings.NewReader(`{"passcode":"secret123"}`))
	reqOK.Header.Set("Content-Type", "application/json")
	recOK := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid passcode, got %d: %s", recOK.Code, recOK.Body.String())
	}
	var passCookie *http.Cookie
	for _, c := range recOK.Result().Cookies() {
		if c.Name == "tb_pass_pass-tool" {
			passCookie = c
		}
	}
	if passCookie == nil || !passCookie.HttpOnly {
		t.Fatalf("expected HttpOnly tb_pass_pass-tool cookie, got %+v", passCookie)
	}

	// 5. Subsequent HTML request with cookie serves real HTML, OG tags, CSP, Permissions-Policy
	reqOpen := httptest.NewRequest(http.MethodGet, "https://pass-tool.app.toolbay.kapukapu.cn/", nil)
	reqOpen.AddCookie(passCookie)
	recOpen := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recOpen, reqOpen)
	if recOpen.Code != http.StatusOK {
		t.Fatalf("expected 200 unlocked HTML, got %d", recOpen.Code)
	}
	body := recOpen.Body.String()
	if !strings.Contains(body, "<h1>Hello</h1>") || !strings.Contains(body, `property="og:title"`) || !strings.Contains(body, `https://toolbay.kapukapu.cn`) {
		t.Fatalf("unexpected unlocked HTML body: %s", body)
	}
	csp := recOpen.Header().Get("Content-Security-Policy")
	for _, want := range []string{"form-action 'self' https://pass-tool.app.toolbay.kapukapu.cn;", "base-uri 'none';", "object-src 'none';"} {
		if !strings.Contains(csp, want) {
			t.Fatalf("expected CSP to contain %q, got %s", want, csp)
		}
	}

	// 6. Changing passcode invalidates old cookie
	newPass := "newsecret456"
	if _, err := svc.UpdateTool("pass-tool", service.UpdateToolInput{Passcode: &newPass}, actor); err != nil {
		t.Fatalf("update passcode: %v", err)
	}
	reqStale := httptest.NewRequest(http.MethodGet, "https://pass-tool.app.toolbay.kapukapu.cn/app.js", nil)
	reqStale.AddCookie(passCookie)
	recStale := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recStale, reqStale)
	if recStale.Code != http.StatusUnauthorized {
		t.Fatalf("expected stale passcode cookie to return 401 after passcode change, got %d", recStale.Code)
	}

	// 7. Preview token bypasses passcode gate & sets cookie
	pt, err := signer.IssuePreviewToken("pass-tool", time.Hour)
	if err != nil {
		t.Fatalf("issue preview token: %v", err)
	}
	reqPrev := httptest.NewRequest(http.MethodGet, "https://pass-tool.app.toolbay.kapukapu.cn/?tb_preview_token="+pt, nil)
	recPrev := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recPrev, reqPrev)
	if recPrev.Code != http.StatusOK || !strings.Contains(recPrev.Body.String(), `"preview":true`) {
		t.Fatalf("expected preview HTML response, got %d: %s", recPrev.Code, recPrev.Body.String())
	}

	// 8. Data API: track & feedback validation + allowed when data_readonly=true
	dataTok, err := signer.IssueSandboxToken("pass-tool", time.Hour)
	if err != nil {
		t.Fatalf("issue sandbox token: %v", err)
	}

	// Invalid event name ("view") -> 400
	reqBadTrack := httptest.NewRequest(http.MethodPost, "/_data/pass-tool/track", strings.NewReader(`{"event":"view"}`))
	reqBadTrack.Header.Set("X-ToolBay-Token", dataTok)
	recBadTrack := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recBadTrack, reqBadTrack)
	if recBadTrack.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for reserved event 'view', got %d", recBadTrack.Code)
	}

	// Valid event -> 202 even when data_readonly=true
	reqTrack := httptest.NewRequest(http.MethodPost, "/_data/pass-tool/track", strings.NewReader(`{"event":"calc_submit"}`))
	reqTrack.Header.Set("X-ToolBay-Token", dataTok)
	recTrack := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recTrack, reqTrack)
	if recTrack.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for valid track event, got %d (%s)", recTrack.Code, recTrack.Body.String())
	}

	// Feedback empty content -> 400
	reqBadFB := httptest.NewRequest(http.MethodPost, "/_data/pass-tool/feedback", strings.NewReader(`{"kind":"idea","content":"   "}`))
	reqBadFB.Header.Set("X-ToolBay-Token", dataTok)
	recBadFB := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recBadFB, reqBadFB)
	if recBadFB.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty feedback content, got %d", recBadFB.Code)
	}

	// Valid feedback -> 201 even when data_readonly=true
	reqFB := httptest.NewRequest(http.MethodPost, "/_data/pass-tool/feedback", strings.NewReader(`{"kind":"praise","rating":5,"content":"很好用！","contact":"@alice"}`))
	reqFB.Header.Set("X-ToolBay-Token", dataTok)
	recFB := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recFB, reqFB)
	if recFB.Code != http.StatusCreated {
		t.Fatalf("expected 201 for valid feedback, got %d (%s)", recFB.Code, recFB.Body.String())
	}
	var fbResp struct {
		Item service.FeedbackDTO `json:"item"`
	}
	if err := json.Unmarshal(recFB.Body.Bytes(), &fbResp); err != nil || fbResp.Item.ID == "" || fbResp.Item.Status != "open" {
		t.Fatalf("unexpected feedback response: %s (%v)", recFB.Body.String(), err)
	}
}

func TestParseCustomDomains(t *testing.T) {
	if got := config.ParseCustomDomains(""); got == nil || len(got) != 0 {
		t.Fatalf("expected non-nil empty map for empty input, got %#v", got)
	}
	raw := " HTTPS://WWW.ToolBay.KapuKapu.CN:8443/ = Home , http://solo.local/=solo-app, malformed, =noslug, nohost=, bad/host=ok, ok=bad/slug "
	got := config.ParseCustomDomains(raw)
	if len(got) != 2 {
		t.Fatalf("expected 2 valid custom domain mappings, got %#v", got)
	}
	if got["www.toolbay.kapukapu.cn"] != "home" {
		t.Fatalf("expected www.toolbay.kapukapu.cn -> home, got %#v", got)
	}
	if got["solo.local"] != "solo-app" {
		t.Fatalf("expected solo.local -> solo-app, got %#v", got)
	}
}

func TestCustomDomainRoutingAndDataIsolation(t *testing.T) {
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	cfg := &config.Config{
		DataDir:       dir,
		AdminEmail:    "admin@toolbay.local",
		AdminPassword: "test-password-123",
		Secret:        "0123456789abcdef0123456789abcdef",
		CustomDomains: map[string]string{"www.custom.example": "home-app"},
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	casStore, err := cas.New(filepath.Join(dir, "cas"))
	if err != nil {
		t.Fatalf("cas new: %v", err)
	}
	svc := service.New(app, casStore)
	signer := token.NewSigner(cfg.Secret)
	srv := NewSandboxServer(":0", svc, signer, "app.toolbay.kapukapu.cn", "https://toolbay.kapukapu.cn", cfg.CustomDomains)

	actor := &auth.Actor{ID: "u1", Email: "u1@example.com", Name: "U1"}
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "home-app",
		Name:       "Home App",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body><h1>Custom Home</h1></body></html>`),
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish home-app: %v", err)
	}
	if _, err := svc.SetKV("home-app", "k1", "v1", "u1"); err != nil {
		t.Fatalf("set kv: %v", err)
	}

	// Custom domain serves home-app at /
	req := httptest.NewRequest(http.MethodGet, "https://www.custom.example/", nil)
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<h1>Custom Home</h1>") {
		t.Fatalf("expected 200 Custom Home on custom domain, got %d: %s", rec.Code, rec.Body.String())
	}

	// /_data/{mappedSlug}/kv succeeds on custom domain host
	tokHome, _ := signer.IssueSandboxToken("home-app", time.Hour)
	reqKV := httptest.NewRequest(http.MethodGet, "https://www.custom.example/_data/home-app/kv", nil)
	reqKV.Header.Set("X-ToolBay-Token", tokHome)
	recKV := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recKV, reqKV)
	if recKV.Code != http.StatusOK {
		t.Fatalf("expected 200 for /_data/home-app/kv on custom domain, got %d: %s", recKV.Code, recKV.Body.String())
	}

	// /_data/{otherSlug}/kv is rejected with 403 on custom domain host
	tokOther, _ := signer.IssueSandboxToken("other-app", time.Hour)
	reqCross := httptest.NewRequest(http.MethodGet, "https://www.custom.example/_data/other-app/kv", nil)
	reqCross.Header.Set("X-ToolBay-Token", tokOther)
	recCross := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recCross, reqCross)
	if recCross.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-slug /_data on custom domain, got %d: %s", recCross.Code, recCross.Body.String())
	}
}

func TestSandboxLifecycleArchivedSunsettingOfflineAndBackup(t *testing.T) {
	svc, signer, srv := newTestSandboxEnv(t)
	actor := &auth.Actor{ID: "u_life", Email: "life@example.com", Name: "LifeUser"}
	admin := &auth.Actor{ID: "a_life", Email: "admin@example.com", Name: "Admin", IsAdmin: true}

	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "lc-app",
		Name:       "LC <Tool>",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body><h1>Running</h1></body></html>`),
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish lc-app: %v", err)
	}
	if _, err := svc.SetKV("lc-app", "config", map[string]any{"mode": "pro"}, "u_life"); err != nil {
		t.Fatalf("set kv: %v", err)
	}
	if _, err := svc.AddRow("lc-app", "items", map[string]any{"title": "task1"}, "u_life"); err != nil {
		t.Fatalf("add row: %v", err)
	}

	// 1. Archived blocks mutations with 403, sets readOnly=true in SDK context, allows backup JSON
	if _, err := svc.SetLifecycle("lc-app", service.SetLifecycleInput{Status: service.LifecycleArchived}, actor); err != nil {
		t.Fatalf("set archived: %v", err)
	}
	reqHTML := httptest.NewRequest(http.MethodGet, "https://lc-app.app.toolbay.kapukapu.cn/", nil)
	recHTML := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recHTML, reqHTML)
	if recHTML.Code != http.StatusOK || !strings.Contains(recHTML.Body.String(), `"readOnly":true`) || !strings.Contains(recHTML.Body.String(), `"status":"archived"`) {
		t.Fatalf("expected archived context in HTML, got %d: %s", recHTML.Code, recHTML.Body.String())
	}

	tok, _ := signer.IssueSandboxToken("lc-app", time.Hour)
	reqWriteKV := httptest.NewRequest(http.MethodPut, "/_data/lc-app/kv/config", strings.NewReader(`{"value":"x"}`))
	reqWriteKV.Header.Set("X-ToolBay-Token", tok)
	recWriteKV := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recWriteKV, reqWriteKV)
	if recWriteKV.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for KV write on archived tool, got %d (%s)", recWriteKV.Code, recWriteKV.Body.String())
	}

	reqWriteRow := httptest.NewRequest(http.MethodPost, "/_data/lc-app/tables/items", strings.NewReader(`{"data":{"title":"t2"}}`))
	reqWriteRow.Header.Set("X-ToolBay-Token", tok)
	recWriteRow := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recWriteRow, reqWriteRow)
	if recWriteRow.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for table write on archived tool, got %d (%s)", recWriteRow.Code, recWriteRow.Body.String())
	}

	reqBackupPost := httptest.NewRequest(http.MethodPost, "/_data/lc-app/backup?token="+tok, nil)
	recBackupPost := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recBackupPost, reqBackupPost)
	if recBackupPost.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for POST /backup, got %d", recBackupPost.Code)
	}

	reqBackup := httptest.NewRequest(http.MethodGet, "/_data/lc-app/backup?token="+tok, nil)
	recBackup := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recBackup, reqBackup)
	if recBackup.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET /backup, got %d (%s)", recBackup.Code, recBackup.Body.String())
	}
	if cd := recBackup.Header().Get("Content-Disposition"); !strings.Contains(cd, `filename="lc-app-backup.json"`) {
		t.Fatalf("unexpected Content-Disposition: %q", cd)
	}
	var backupObj map[string]any
	if err := json.Unmarshal(recBackup.Body.Bytes(), &backupObj); err != nil {
		t.Fatalf("unmarshal backup JSON: %v", err)
	}
	if backupObj["slug"] != "lc-app" || backupObj["lifecycle_status"] != "archived" || backupObj["kv"] == nil || backupObj["tables"] == nil {
		t.Fatalf("unexpected backup JSON fields: %+v", backupObj)
	}

	// 2. Offline returns 410 HTML notice page (and 410 on /_data), bypassed by tb_preview_token
	notice := "迁移到新版 <V2>"
	redir := "https://new.example.com/v2"
	allowRemix := true
	if _, err := svc.SetLifecycle("lc-app", service.SetLifecycleInput{
		Status:       service.LifecycleOffline,
		SunsetNotice: &notice,
		RedirectURL:  &redir,
		AllowRemix:   &allowRemix,
	}, admin); err != nil {
		t.Fatalf("admin set offline: %v", err)
	}

	reqOffline := httptest.NewRequest(http.MethodGet, "https://lc-app.app.toolbay.kapukapu.cn/", nil)
	recOffline := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recOffline, reqOffline)
	if recOffline.Code != http.StatusGone {
		t.Fatalf("expected 410 Gone for offline HTML, got %d", recOffline.Code)
	}
	bodyOffline := recOffline.Body.String()
	for _, want := range []string{
		"「LC &lt;Tool&gt;」已停止服务",
		"迁移到新版 &lt;V2&gt;",
		"https://new.example.com/v2",
		"https://toolbay.kapukapu.cn/?remix=lc-app",
		"服务已下线 · 兔贝 ToolBay",
		"复刻副本到我的 兔贝 ToolBay",
		"返回 兔贝 ToolBay 广场",
		`<link rel="icon" type="image/png" href="/_sdk/favicon.png">`,
		`<img src="/_sdk/logo.png" alt="兔贝 ToolBay" width="44" height="44" style="display:block;border-radius:11px;margin-bottom:14px">`,
	} {
		if !strings.Contains(bodyOffline, want) {
			t.Fatalf("expected offline page to contain %q, got: %s", want, bodyOffline)
		}
	}

	// Offline data API returns 410
	reqOfflineData := httptest.NewRequest(http.MethodGet, "/_data/lc-app/kv", nil)
	reqOfflineData.Header.Set("X-ToolBay-Token", tok)
	recOfflineData := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recOfflineData, reqOfflineData)
	if recOfflineData.Code != http.StatusGone {
		t.Fatalf("expected 410 for /_data on offline tool, got %d", recOfflineData.Code)
	}

	// Preview token bypasses offline gate
	pt, _ := signer.IssuePreviewToken("lc-app", time.Hour)
	reqPreview := httptest.NewRequest(http.MethodGet, "https://lc-app.app.toolbay.kapukapu.cn/?tb_preview_token="+pt, nil)
	recPreview := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recPreview, reqPreview)
	if recPreview.Code != http.StatusOK || !strings.Contains(recPreview.Body.String(), "<h1>Running</h1>") {
		t.Fatalf("expected preview token to bypass offline 410, got %d: %s", recPreview.Code, recPreview.Body.String())
	}
}

func TestManagementLifecycleRemixAndDeleteGuardRoutes(t *testing.T) {
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	cfg := &config.Config{
		DataDir:            dir,
		AdminEmail:         "admin@toolbay.local",
		AdminPassword:      "test-password-123",
		Secret:             "0123456789abcdef0123456789abcdef",
		MaxToolsPerUser:    5,
		MaxVersionsPerTool: 3,
		CustomDomains:      map[string]string{"www.toolbay.kapukapu.cn": "home"},
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	casStore, err := cas.New(filepath.Join(dir, "cas"))
	if err != nil {
		t.Fatalf("cas new: %v", err)
	}
	svc := service.New(app, casStore)
	svc.ConfigureQuotas(cfg.MaxToolsPerUser, cfg.MaxVersionsPerTool, cfg.RequireInviteCode)
	authProvider := auth.NewProvider(app, "")
	signer := token.NewSigner(cfg.Secret)

	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatalf("new router: %v", err)
	}
	RegisterManagementRoutes(router, svc, authProvider, signer, cfg)
	mux, err := router.BuildMux()
	if err != nil {
		t.Fatalf("build mux: %v", err)
	}

	regOwner, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "own@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "Owner",
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	regOther, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "other@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "Other",
	})
	if err != nil {
		t.Fatalf("register other: %v", err)
	}
	adminLogin, err := authProvider.Login(t.Context(), cfg.AdminEmail, cfg.AdminPassword)
	if err != nil {
		t.Fatalf("admin login: %v", err)
	}

	doReq := func(method, path, bearer string, body any) *httptest.ResponseRecorder {
		var rdr *bytes.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = bytes.NewReader(raw)
		} else {
			rdr = bytes.NewReader(nil)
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

	// 1. public/config includes custom_domains
	recCfg := doReq(http.MethodGet, "/api/toolbay/public/config", "", nil)
	if recCfg.Code != http.StatusOK || !strings.Contains(recCfg.Body.String(), `"www.toolbay.kapukapu.cn":"home"`) {
		t.Fatalf("unexpected public/config response %d: %s", recCfg.Code, recCfg.Body.String())
	}

	// 2. Publish source tool with KV usage
	ownerActor := &auth.Actor{ID: regOwner.User.ID, Email: regOwner.User.Email, Name: regOwner.User.Name}
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "src-tool",
		Name:       "Source Tool",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>source</body></html>`),
		Activate:   true,
	}, ownerActor); err != nil {
		t.Fatalf("publish src-tool: %v", err)
	}
	if _, err := svc.SetKV("src-tool", "k", "v", "own"); err != nil {
		t.Fatalf("set kv: %v", err)
	}

	// 3. Delete guard returns 409 with requires_sunset=true (even if non-admin passes ?force=true)
	recDel409 := doReq(http.MethodDelete, "/api/toolbay/tools/src-tool?force=true", regOwner.Token, nil)
	if recDel409.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on delete with usage, got %d: %s", recDel409.Code, recDel409.Body.String())
	}
	var conflictBody map[string]any
	_ = json.Unmarshal(recDel409.Body.Bytes(), &conflictBody)
	if conflictBody["code"] != "sunset_required" || conflictBody["requires_sunset"] != true {
		t.Fatalf("unexpected 409 payload: %+v", conflictBody)
	}

	// Lifecycle immediate offline also returns 409
	recOff409 := doReq(http.MethodPost, "/api/toolbay/tools/src-tool/lifecycle", regOwner.Token, map[string]any{"status": "offline"})
	if recOff409.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on immediate offline, got %d: %s", recOff409.Code, recOff409.Body.String())
	}

	// 4. Remix blocked (403) when allow_remix=false, succeeds (201) after enabling allow_remix via lifecycle endpoint
	recRemixBlocked := doReq(http.MethodPost, "/api/toolbay/tools/src-tool/remix", regOther.Token, map[string]any{"new_slug": "my-copy"})
	if recRemixBlocked.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for remix when allow_remix=false, got %d: %s", recRemixBlocked.Code, recRemixBlocked.Body.String())
	}

	recSunset := doReq(http.MethodPost, "/api/toolbay/tools/src-tool/lifecycle", regOwner.Token, map[string]any{
		"status":      "sunsetting",
		"grace_days":  7,
		"allow_remix": true,
	})
	if recSunset.Code != http.StatusOK {
		t.Fatalf("expected 200 on sunsetting lifecycle, got %d: %s", recSunset.Code, recSunset.Body.String())
	}

	recRemixOK := doReq(http.MethodPost, "/api/toolbay/tools/src-tool/remix", regOther.Token, map[string]any{
		"new_slug":   "my-copy",
		"name":       "My Fork",
		"visibility": "public",
	})
	if recRemixOK.Code != http.StatusCreated {
		t.Fatalf("expected 201 on remix, got %d: %s", recRemixOK.Code, recRemixOK.Body.String())
	}

	// 5. Admin force delete succeeds
	recAdminDel := doReq(http.MethodDelete, "/api/toolbay/tools/src-tool?force=true", adminLogin.Token, nil)
	if recAdminDel.Code != http.StatusOK {
		t.Fatalf("expected 200 on admin delete, got %d: %s", recAdminDel.Code, recAdminDel.Body.String())
	}
}

func TestSandboxFaviconEndpointsAndAutoInjection(t *testing.T) {
	svc, _, srv := newTestSandboxEnv(t)
	actor := &auth.Actor{ID: "u_fav", Email: "fav@example.com", Name: "FavUser"}

	// 1. GET /_sdk/favicon.png returns 200 image/png matching embedded faviconPNG with ETag, immutable cache when ?v=faviconHash, and 304 on If-None-Match
	reqPNG := httptest.NewRequest(http.MethodGet, "https://app.toolbay.kapukapu.cn/_sdk/favicon.png?v="+faviconHash, nil)
	recPNG := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recPNG, reqPNG)
	if recPNG.Code != http.StatusOK {
		t.Fatalf("expected 200 for /_sdk/favicon.png, got %d", recPNG.Code)
	}
	if ct := recPNG.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("unexpected Content-Type for /_sdk/favicon.png: %q", ct)
	}
	if cc := recPNG.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Fatalf("unexpected Cache-Control for /_sdk/favicon.png: %q", cc)
	}
	if !bytes.Equal(recPNG.Body.Bytes(), faviconPNG) {
		t.Fatalf("expected /_sdk/favicon.png body to match embedded faviconPNG (got %d bytes, want %d)", recPNG.Body.Len(), len(faviconPNG))
	}
	etag := recPNG.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected non-empty ETag for /_sdk/favicon.png")
	}

	reqPNG304 := httptest.NewRequest(http.MethodGet, "https://app.toolbay.kapukapu.cn/_sdk/favicon.png", nil)
	reqPNG304.Header.Set("If-None-Match", etag)
	recPNG304 := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recPNG304, reqPNG304)
	if recPNG304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified for /_sdk/favicon.png, got %d", recPNG304.Code)
	}

	// GET /_sdk/logo.png returns 200 image/png matching embedded brandLogoPNG
	reqLogo := httptest.NewRequest(http.MethodGet, "https://app.toolbay.kapukapu.cn/_sdk/logo.png?v="+logoHash, nil)
	recLogo := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recLogo, reqLogo)
	if recLogo.Code != http.StatusOK {
		t.Fatalf("expected 200 for /_sdk/logo.png, got %d", recLogo.Code)
	}
	if ct := recLogo.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("unexpected Content-Type for /_sdk/logo.png: %q", ct)
	}
	if !bytes.Equal(recLogo.Body.Bytes(), brandLogoPNG) {
		t.Fatalf("expected /_sdk/logo.png body to match embedded brandLogoPNG (got %d bytes, want %d)", recLogo.Body.Len(), len(brandLogoPNG))
	}

	// Root /favicon.ico fallback
	reqRootIco := httptest.NewRequest(http.MethodGet, "https://app.toolbay.kapukapu.cn/favicon.ico", nil)
	recRootIco := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recRootIco, reqRootIco)
	if recRootIco.Code != http.StatusOK || recRootIco.Header().Get("Content-Type") != "image/x-icon" {
		t.Fatalf("expected 200 image/x-icon for root /favicon.ico, got %d (%q)", recRootIco.Code, recRootIco.Header().Get("Content-Type"))
	}

	// 2. Hosted tool WITHOUT favicon.ico and WITHOUT <link rel="icon">
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "no-icon-app",
		Name:       "No Icon App",
		Visibility: "public",
		HTMLBytes:  []byte(`<!doctype html><html><head><title>Plain</title></head><body><h1>Plain</h1></body></html>`),
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish no-icon-app: %v", err)
	}

	reqNoIco := httptest.NewRequest(http.MethodGet, "https://no-icon-app.app.toolbay.kapukapu.cn/favicon.ico", nil)
	recNoIco := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recNoIco, reqNoIco)
	if recNoIco.Code != http.StatusOK {
		t.Fatalf("expected 200 fallback for /favicon.ico on hosted tool, got %d", recNoIco.Code)
	}
	if ct := recNoIco.Header().Get("Content-Type"); ct != "image/x-icon" {
		t.Fatalf("expected image/x-icon for /favicon.ico fallback, got %q", ct)
	}
	if cc := recNoIco.Header().Get("Cache-Control"); cc != "public, max-age=86400" {
		t.Fatalf("unexpected Cache-Control for /favicon.ico fallback: %q", cc)
	}
	if !bytes.Equal(recNoIco.Body.Bytes(), faviconICO) {
		t.Fatalf("expected /favicon.ico fallback body to match embedded faviconICO")
	}

	reqHeadIco := httptest.NewRequest(http.MethodHead, "https://no-icon-app.app.toolbay.kapukapu.cn/favicon.ico", nil)
	recHeadIco := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recHeadIco, reqHeadIco)
	if recHeadIco.Code != http.StatusOK || recHeadIco.Body.Len() != 0 {
		t.Fatalf("expected 200 empty body for HEAD /favicon.ico, got %d len=%d", recHeadIco.Code, recHeadIco.Body.Len())
	}

	// Served HTML gets auto-injected <link rel="icon" ...>
	reqHTMLNoIco := httptest.NewRequest(http.MethodGet, "https://no-icon-app.app.toolbay.kapukapu.cn/", nil)
	recHTMLNoIco := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recHTMLNoIco, reqHTMLNoIco)
	if recHTMLNoIco.Code != http.StatusOK {
		t.Fatalf("expected 200 HTML for no-icon-app, got %d", recHTMLNoIco.Code)
	}
	wantLink := `<link rel="icon" type="image/png" sizes="64x64" href="https://no-icon-app.app.toolbay.kapukapu.cn/_sdk/favicon.png?v=` + faviconHash + `">`
	if !strings.Contains(recHTMLNoIco.Body.String(), wantLink) {
		t.Fatalf("expected injected favicon link %q in HTML, got: %s", wantLink, recHTMLNoIco.Body.String())
	}

	// 3. Hosted tool WITH custom <link rel="icon"> and custom favicon.ico does NOT get duplicate injection or fallback override
	customZIP := makeTestZip(t, map[string]string{
		"index.html":  `<!doctype html><html><head><link rel="icon" href="/custom.ico"><title>Custom</title></head><body><h1>Custom</h1></body></html>`,
		"favicon.ico": "CUSTOM_ICO_BYTES",
	})
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "custom-icon-app",
		Name:       "Custom Icon App",
		Visibility: "public",
		ZIPBytes:   customZIP,
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish custom-icon-app: %v", err)
	}

	reqHTMLCustom := httptest.NewRequest(http.MethodGet, "https://custom-icon-app.app.toolbay.kapukapu.cn/", nil)
	recHTMLCustom := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recHTMLCustom, reqHTMLCustom)
	if recHTMLCustom.Code != http.StatusOK {
		t.Fatalf("expected 200 HTML for custom-icon-app, got %d", recHTMLCustom.Code)
	}
	if strings.Contains(recHTMLCustom.Body.String(), "/_sdk/favicon.png") {
		t.Fatalf("did not expect auto-injected /_sdk/favicon.png when HTML already declares icon link: %s", recHTMLCustom.Body.String())
	}

	reqCustomIco := httptest.NewRequest(http.MethodGet, "https://custom-icon-app.app.toolbay.kapukapu.cn/favicon.ico", nil)
	recCustomIco := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recCustomIco, reqCustomIco)
	if recCustomIco.Code != http.StatusOK || recCustomIco.Body.String() != "CUSTOM_ICO_BYTES" {
		t.Fatalf("expected custom favicon.ico bytes, got %d: %q", recCustomIco.Code, recCustomIco.Body.String())
	}
}

func TestAdminMaintenanceEndpoints(t *testing.T) {
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	cfg := &config.Config{
		DataDir:            dir,
		AdminEmail:         "admin@toolbay.local",
		AdminPassword:      "test-password-123",
		Secret:             "0123456789abcdef0123456789abcdef",
		MaxToolsPerUser:    5,
		MaxVersionsPerTool: 3,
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
	signer := token.NewSigner(cfg.Secret)

	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatalf("new router: %v", err)
	}
	RegisterManagementRoutes(router, svc, authProvider, signer, cfg)
	mux, err := router.BuildMux()
	if err != nil {
		t.Fatalf("build mux: %v", err)
	}

	regUser, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "member@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "Member",
	})
	if err != nil {
		t.Fatalf("register member: %v", err)
	}
	adminLogin, err := authProvider.Login(t.Context(), cfg.AdminEmail, cfg.AdminPassword)
	if err != nil {
		t.Fatalf("admin login: %v", err)
	}

	doReq := func(method, path, bearer string, body any) *httptest.ResponseRecorder {
		var rdr *bytes.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = bytes.NewReader(raw)
		} else {
			rdr = bytes.NewReader(nil)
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

	// 1. Health endpoint reflects config.AppVersion
	recHealth := doReq(http.MethodGet, "/api/toolbay/health", "", nil)
	if recHealth.Code != http.StatusOK || !strings.Contains(recHealth.Body.String(), config.AppVersion) {
		t.Fatalf("unexpected /health response %d: %s", recHealth.Code, recHealth.Body.String())
	}

	// 2. Unauthenticated & non-admin callers rejected on admin maintenance routes
	for _, ep := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/toolbay/admin/system"},
		{http.MethodPost, "/api/toolbay/admin/gc"},
		{http.MethodGet, "/api/toolbay/admin/backup"},
	} {
		recUnauth := doReq(ep.method, ep.path, "", nil)
		if recUnauth.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 on unauth %s %s, got %d", ep.method, ep.path, recUnauth.Code)
		}
		recMember := doReq(ep.method, ep.path, regUser.Token, nil)
		if recMember.Code != http.StatusForbidden {
			t.Fatalf("expected 403 on non-admin %s %s, got %d", ep.method, ep.path, recMember.Code)
		}
	}

	// 3. Publish a tool, inject an orphan CAS blob, and buffer analytics
	userActor := &auth.Actor{ID: regUser.User.ID, Email: regUser.User.Email, Name: regUser.User.Name}
	_, ver, err := svc.Publish(service.PublishInput{
		Slug:       "admin-maint-app",
		Name:       "Admin Maint App",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>hello referenced</body></html>`),
		Activate:   true,
	}, userActor)
	if err != nil {
		t.Fatalf("publish tool: %v", err)
	}
	orphanPayload := []byte("unreferenced orphan bytes")
	orphanHash, err := casStore.PutBytes(orphanPayload)
	if err != nil {
		t.Fatalf("put orphan: %v", err)
	}
	svc.RecordPageViewAsync("admin-maint-app", 1, "vh_admin_test")

	// 4. GET /api/toolbay/admin/system
	recSys := doReq(http.MethodGet, "/api/toolbay/admin/system", adminLogin.Token, nil)
	if recSys.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET /admin/system, got %d: %s", recSys.Code, recSys.Body.String())
	}
	var sysStats service.SystemHealthStats
	if err := json.Unmarshal(recSys.Body.Bytes(), &sysStats); err != nil {
		t.Fatalf("decode /admin/system: %v", err)
	}
	if sysStats.Version != config.AppVersion || sysStats.DatabaseBytes <= 0 || sysStats.CASBlobCount != 2 ||
		sysStats.PendingAnalyticsCount == 0 || sysStats.ToolCount != 1 || sysStats.VersionCount != 1 {
		t.Fatalf("unexpected /admin/system stats: %+v", sysStats)
	}

	// 5. POST /api/toolbay/admin/gc with default 15m retains fresh orphan
	recGCDefault := doReq(http.MethodPost, "/api/toolbay/admin/gc", adminLogin.Token, nil)
	if recGCDefault.Code != http.StatusOK {
		t.Fatalf("expected 200 on POST /admin/gc, got %d: %s", recGCDefault.Code, recGCDefault.Body.String())
	}
	var gcDefaultRes cas.GCResult
	if err := json.Unmarshal(recGCDefault.Body.Bytes(), &gcDefaultRes); err != nil {
		t.Fatalf("decode /admin/gc default: %v", err)
	}
	if gcDefaultRes.Deleted != 0 || gcDefaultRes.Scanned != 2 {
		t.Fatalf("expected default 15m GC to retain fresh orphan, got %+v", gcDefaultRes)
	}

	// Negative min_age_minutes returns 400
	recGCBad := doReq(http.MethodPost, "/api/toolbay/admin/gc", adminLogin.Token, map[string]int{"min_age_minutes": -1})
	if recGCBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for negative min_age_minutes, got %d", recGCBad.Code)
	}

	// min_age_minutes=0 sweeps orphan while preserving referenced blob
	recGCNow := doReq(http.MethodPost, "/api/toolbay/admin/gc", adminLogin.Token, map[string]int{"min_age_minutes": 0})
	if recGCNow.Code != http.StatusOK {
		t.Fatalf("expected 200 on POST /admin/gc min_age_minutes=0, got %d: %s", recGCNow.Code, recGCNow.Body.String())
	}
	var gcNowRes cas.GCResult
	if err := json.Unmarshal(recGCNow.Body.Bytes(), &gcNowRes); err != nil {
		t.Fatalf("decode /admin/gc 0: %v", err)
	}
	if gcNowRes.Scanned != 2 || gcNowRes.Deleted != 1 || gcNowRes.ReclaimedBytes != int64(len(orphanPayload)) {
		t.Fatalf("unexpected GC result for min_age_minutes=0: %+v", gcNowRes)
	}
	if _, err := casStore.GetBytes(orphanHash); err == nil {
		t.Fatal("expected orphan hash to be deleted")
	}
	if _, err := casStore.GetBytes(ver.Manifest["index.html"].Hash); err != nil {
		t.Fatalf("expected referenced blob to remain intact: %v", err)
	}

	// Verify /admin/system now includes last_gc
	recSys2 := doReq(http.MethodGet, "/api/toolbay/admin/system", adminLogin.Token, nil)
	var sysStats2 service.SystemHealthStats
	if err := json.Unmarshal(recSys2.Body.Bytes(), &sysStats2); err != nil {
		t.Fatalf("decode /admin/system 2: %v", err)
	}
	if sysStats2.LastGC == nil || sysStats2.LastGC.Deleted != 1 || sysStats2.CASBlobCount != 1 {
		t.Fatalf("expected last_gc and updated cas_blob_count=1, got %+v", sysStats2)
	}

	// 6. GET /api/toolbay/admin/backup returns valid SQLite database stream
	recBackup := doReq(http.MethodGet, "/api/toolbay/admin/backup", adminLogin.Token, nil)
	if recBackup.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET /admin/backup, got %d: %s", recBackup.Code, recBackup.Body.String())
	}
	if ct := recBackup.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Fatalf("unexpected Content-Type for backup: %q", ct)
	}
	if cd := recBackup.Header().Get("Content-Disposition"); !strings.Contains(cd, `attachment; filename="toolbay-backup-`) || !strings.HasSuffix(cd, `.db"`) {
		t.Fatalf("unexpected Content-Disposition for backup: %q", cd)
	}
	const sqliteMagic = "SQLite format 3\x00"
	bodyBytes := recBackup.Body.Bytes()
	if len(bodyBytes) < len(sqliteMagic) || string(bodyBytes[:len(sqliteMagic)]) != sqliteMagic {
		t.Fatalf("expected SQLite magic header in backup response, got %d bytes", len(bodyBytes))
	}
}

func TestBuildToolCanonicalURL(t *testing.T) {
	custom := map[string]string{
		"z.custom.example": "home",
		"a.custom.example": "home",
		"solo.example":     "solo",
	}

	// Priority 1: customDomains (lexicographically smallest host)
	if got := BuildToolCanonicalURL("home", "", "https://toolbay.kapukapu.cn", "https://sb.example", "https", "app.toolbay.kapukapu.cn", custom, "http://127.0.0.1:6081"); got != "https://a.custom.example/" {
		t.Fatalf("custom domain root = %q, want https://a.custom.example/", got)
	}
	if got := BuildToolCanonicalURL("home", "docs/index.html", "https://toolbay.kapukapu.cn", "", "https", "app.toolbay.kapukapu.cn", custom, ""); got != "https://a.custom.example/docs/" {
		t.Fatalf("custom domain subpath = %q, want https://a.custom.example/docs/", got)
	}

	// Priority 2: wildcardDomain
	if got := BuildToolCanonicalURL("lab", "/index.html", "https://toolbay.kapukapu.cn", "https://sb.example", "https", "app.toolbay.kapukapu.cn", custom, ""); got != "https://lab.app.toolbay.kapukapu.cn/" {
		t.Fatalf("wildcard root = %q, want https://lab.app.toolbay.kapukapu.cn/", got)
	}
	if got := BuildToolCanonicalURL("lab", "/guide.html", "https://toolbay.kapukapu.cn", "", "https", "app.toolbay.kapukapu.cn", custom, ""); got != "https://lab.app.toolbay.kapukapu.cn/guide.html" {
		t.Fatalf("wildcard subpath = %q, want https://lab.app.toolbay.kapukapu.cn/guide.html", got)
	}

	// Priority 3: sandboxBaseURL
	if got := BuildToolCanonicalURL("lab", "", "https://toolbay.kapukapu.cn", "https://sb.example", "", "", nil, "http://127.0.0.1:6081"); got != "https://sb.example/t/lab/" {
		t.Fatalf("sandboxBaseURL = %q, want https://sb.example/t/lab/", got)
	}

	// Priority 4: fallbackOrigin
	if got := BuildToolCanonicalURL("lab", "about.html", "", "", "", "", nil, "http://127.0.0.1:6081"); got != "http://127.0.0.1:6081/t/lab/about.html" {
		t.Fatalf("fallbackOrigin = %q, want http://127.0.0.1:6081/t/lab/about.html", got)
	}
}

func TestSandboxSEOCanonicalNoIndexRobotsAndOGImages(t *testing.T) {
	svc, signer, srv := newTestSandboxEnv(t)
	svc.ConfigureQuotas(20, 10, false)
	actor := &auth.Actor{ID: "u_seo", Email: "seo@example.com", Name: "SEO作者", Role: "user"}

	// 1. Indexable public tool (v1 and v2)
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:        "calc-pro",
		Name:        "极速计算器",
		Description: "轻巧好用的在线计算器",
		Category:    "效率工具",
		Visibility:  "public",
		HTMLBytes:   []byte(`<!doctype html><html><head><title>Calc</title></head><body><h1>v1</h1></body></html>`),
		Activate:    true,
	}, actor); err != nil {
		t.Fatalf("publish v1: %v", err)
	}
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "calc-pro",
		Visibility: "public",
		HTMLBytes:  []byte(`<!doctype html><html><head><title>Calc v2</title></head><body><h1>v2</h1></body></html>`),
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish v2: %v", err)
	}

	// Live indexable page
	reqLive := httptest.NewRequest(http.MethodGet, "https://calc-pro.app.toolbay.kapukapu.cn/", nil)
	recLive := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recLive, reqLive)
	if recLive.Code != http.StatusOK {
		t.Fatalf("expected 200 live HTML, got %d", recLive.Code)
	}
	if xrt := recLive.Header().Get("X-Robots-Tag"); xrt != "" {
		t.Fatalf("expected empty X-Robots-Tag for indexable live tool, got %q", xrt)
	}
	liveBody := recLive.Body.String()
	for _, want := range []string{
		`<link rel="canonical" href="https://calc-pro.app.toolbay.kapukapu.cn/">`,
		`<meta name="description" content="轻巧好用的在线计算器">`,
		`<meta property="og:image" content="https://calc-pro.app.toolbay.kapukapu.cn/_sdk/og/calc-pro.png?v=2">`,
		`<meta name="twitter:card" content="summary_large_image">`,
		`<script type="application/ld+json">`,
		`"@type":"WebApplication"`,
	} {
		if !strings.Contains(liveBody, want) {
			t.Fatalf("expected live HTML to contain %q, got: %s", want, liveBody)
		}
	}
	if strings.Contains(liveBody, `name="robots"`) {
		t.Fatalf("did not expect noindex robots meta on live indexable tool: %s", liveBody)
	}

	// Versioned /v/1/ canonicalizes to live URL + noindex
	reqVer := httptest.NewRequest(http.MethodGet, "https://calc-pro.app.toolbay.kapukapu.cn/v/1/", nil)
	recVer := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recVer, reqVer)
	if recVer.Code != http.StatusOK {
		t.Fatalf("expected 200 /v/1/, got %d", recVer.Code)
	}
	if xrt := recVer.Header().Get("X-Robots-Tag"); xrt != "noindex, nofollow" {
		t.Fatalf("expected X-Robots-Tag noindex on /v/1/, got %q", xrt)
	}
	verBody := recVer.Body.String()
	if !strings.Contains(verBody, `<link rel="canonical" href="https://calc-pro.app.toolbay.kapukapu.cn/">`) ||
		!strings.Contains(verBody, `<meta name="robots" content="noindex, nofollow">`) ||
		strings.Contains(verBody, `application/ld+json`) {
		t.Fatalf("unexpected /v/1/ SEO tags: %s", verBody)
	}

	// Preview mode gets noindex
	pt, _ := signer.IssuePreviewToken("calc-pro", time.Hour)
	reqPrev := httptest.NewRequest(http.MethodGet, "https://calc-pro.app.toolbay.kapukapu.cn/?tb_preview_token="+pt, nil)
	recPrev := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recPrev, reqPrev)
	if recPrev.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Fatalf("expected noindex on preview response, got %q", recPrev.Header().Get("X-Robots-Tag"))
	}

	// 2. Author-provided tags are NOT duplicated
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:        "author-seo",
		Name:        "Author SEO",
		Description: "Fallback desc",
		Visibility:  "public",
		HTMLBytes: []byte(`<!doctype html><html><head>
<title>Author</title>
<meta name="description" content="Custom Author Desc">
<link rel="canonical" href="https://author.example.com/">
<meta property="og:title" content="Custom OG">
<meta property="og:image" content="https://author.example.com/og.png">
<meta name="twitter:card" content="summary">
<script type="application/ld+json">{"@type":"WebApplication"}</script>
</head><body><h1>Author</h1></body></html>`),
		Activate: true,
	}, actor); err != nil {
		t.Fatalf("publish author-seo: %v", err)
	}
	reqAuthor := httptest.NewRequest(http.MethodGet, "https://author-seo.app.toolbay.kapukapu.cn/", nil)
	recAuthor := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recAuthor, reqAuthor)
	authorBody := recAuthor.Body.String()
	if strings.Count(authorBody, `name="description"`) != 1 ||
		strings.Count(authorBody, `rel="canonical"`) != 1 ||
		strings.Count(authorBody, `property="og:title"`) != 1 ||
		strings.Count(authorBody, `property="og:image"`) != 1 ||
		strings.Count(authorBody, `name="twitter:card"`) != 1 ||
		strings.Count(authorBody, `application/ld+json`) != 1 {
		t.Fatalf("expected zero duplicate author SEO tags, got: %s", authorBody)
	}

	// 3. Home tool uses SoftwareApplication JSON-LD
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "home",
		Name:       "兔贝 ToolBay 官方首页",
		Visibility: "public",
		HTMLBytes:  []byte(`<!doctype html><html><head><title>Home</title></head><body><h1>Home</h1></body></html>`),
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish home: %v", err)
	}
	reqHome := httptest.NewRequest(http.MethodGet, "https://home.app.toolbay.kapukapu.cn/", nil)
	recHome := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recHome, reqHome)
	if !strings.Contains(recHome.Body.String(), `"@type":"SoftwareApplication"`) {
		t.Fatalf("expected SoftwareApplication JSON-LD for home, got: %s", recHome.Body.String())
	}

	// 4. Private, allow_index=false, passcode, offline tools get noindex & robots disallow & 404 OG
	allowFalse := false
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "hidden-tool",
		Name:       "Hidden Tool",
		Visibility: "public",
		AllowIndex: &allowFalse,
		HTMLBytes:  []byte(`<html><head><title>H</title></head><body>H</body></html>`),
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish hidden-tool: %v", err)
	}
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "priv-tool",
		Name:       "Private Tool",
		Visibility: "private",
		HTMLBytes:  []byte(`<html><head><title>P</title></head><body>P</body></html>`),
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish priv-tool: %v", err)
	}

	for _, s := range []string{"hidden-tool", "priv-tool"} {
		reqH := httptest.NewRequest(http.MethodGet, "https://"+s+".app.toolbay.kapukapu.cn/", nil)
		recH := httptest.NewRecorder()
		srv.Handler.ServeHTTP(recH, reqH)
		if recH.Header().Get("X-Robots-Tag") != "noindex, nofollow" || !strings.Contains(recH.Body.String(), `<meta name="robots" content="noindex, nofollow">`) {
			t.Fatalf("expected noindex on %s, headers=%v body=%s", s, recH.Header(), recH.Body.String())
		}

		reqRob := httptest.NewRequest(http.MethodGet, "https://"+s+".app.toolbay.kapukapu.cn/robots.txt", nil)
		recRob := httptest.NewRecorder()
		srv.Handler.ServeHTTP(recRob, reqRob)
		if recRob.Code != http.StatusOK || !strings.Contains(recRob.Body.String(), "Disallow: /") {
			t.Fatalf("expected Disallow: / robots.txt for %s, got %d: %s", s, recRob.Code, recRob.Body.String())
		}

		for _, ext := range []string{".png", ".svg"} {
			reqOG := httptest.NewRequest(http.MethodGet, "https://"+s+".app.toolbay.kapukapu.cn/_sdk/og/"+s+ext, nil)
			recOG := httptest.NewRecorder()
			srv.Handler.ServeHTTP(recOG, reqOG)
			if recOG.Code != http.StatusNotFound {
				t.Fatalf("expected 404 OG image for non-indexable %s%s, got %d", s, ext, recOG.Code)
			}
		}
	}

	// 5. Robots.txt on indexable wildcard + custom robots.txt + root sandbox
	reqRobLive := httptest.NewRequest(http.MethodGet, "https://calc-pro.app.toolbay.kapukapu.cn/robots.txt", nil)
	recRobLive := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recRobLive, reqRobLive)
	if !strings.Contains(recRobLive.Body.String(), "Allow: /") || !strings.Contains(recRobLive.Body.String(), "Sitemap: https://toolbay.kapukapu.cn/sitemap.xml") {
		t.Fatalf("unexpected wildcard robots.txt: %s", recRobLive.Body.String())
	}

	reqRobRoot := httptest.NewRequest(http.MethodGet, "https://app.toolbay.kapukapu.cn/robots.txt", nil)
	recRobRoot := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recRobRoot, reqRobRoot)
	if !strings.Contains(recRobRoot.Body.String(), "Disallow: /_sdk/") {
		t.Fatalf("unexpected root sandbox robots.txt: %s", recRobRoot.Body.String())
	}

	// Custom robots.txt inside bundle
	customRobotsZip := makeTestZip(t, map[string]string{
		"index.html": `<html><body>custom robots</body></html>`,
		"robots.txt": "User-agent: *\nAllow: /docs/\n",
	})
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "custom-robots",
		Name:       "Custom Robots",
		Visibility: "public",
		ZIPBytes:   customRobotsZip,
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish custom-robots: %v", err)
	}
	reqCustomRob := httptest.NewRequest(http.MethodGet, "https://custom-robots.app.toolbay.kapukapu.cn/robots.txt", nil)
	recCustomRob := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recCustomRob, reqCustomRob)
	if recCustomRob.Body.String() != "User-agent: *\nAllow: /docs/\n" {
		t.Fatalf("expected custom bundle robots.txt, got %q", recCustomRob.Body.String())
	}

	// 6. OG default.png & tool PNG/SVG verification
	reqOGDef := httptest.NewRequest(http.MethodGet, "https://calc-pro.app.toolbay.kapukapu.cn/_sdk/og/default.png", nil)
	recOGDef := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recOGDef, reqOGDef)
	if recOGDef.Code != http.StatusOK || recOGDef.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("unexpected /_sdk/og/default.png response: %d %q", recOGDef.Code, recOGDef.Header().Get("Content-Type"))
	}
	cfgDef, err := png.DecodeConfig(bytes.NewReader(recOGDef.Body.Bytes()))
	if err != nil || cfgDef.Width != 1200 || cfgDef.Height != 630 {
		t.Fatalf("expected 1200x630 default OG PNG, got %+v err=%v", cfgDef, err)
	}

	reqOGToolPNG := httptest.NewRequest(http.MethodGet, "https://calc-pro.app.toolbay.kapukapu.cn/_sdk/og/calc-pro.png", nil)
	recOGToolPNG := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recOGToolPNG, reqOGToolPNG)
	if recOGToolPNG.Code != http.StatusOK || recOGToolPNG.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("unexpected tool OG PNG response: %d", recOGToolPNG.Code)
	}
	cfgTool, err := png.DecodeConfig(bytes.NewReader(recOGToolPNG.Body.Bytes()))
	if err != nil || cfgTool.Width != 1200 || cfgTool.Height != 630 {
		t.Fatalf("expected 1200x630 tool OG PNG, got %+v err=%v", cfgTool, err)
	}

	reqOGToolSVG := httptest.NewRequest(http.MethodGet, "https://calc-pro.app.toolbay.kapukapu.cn/_sdk/og/calc-pro.svg", nil)
	recOGToolSVG := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recOGToolSVG, reqOGToolSVG)
	if recOGToolSVG.Code != http.StatusOK || !strings.Contains(recOGToolSVG.Header().Get("Content-Type"), "image/svg+xml") {
		t.Fatalf("unexpected tool OG SVG response: %d %q", recOGToolSVG.Code, recOGToolSVG.Header().Get("Content-Type"))
	}
	svgStr := recOGToolSVG.Body.String()
	if !strings.Contains(svgStr, "极速计算器") || !strings.Contains(svgStr, "轻巧好用的在线计算器") || !strings.Contains(svgStr, "data:image/png;base64,") {
		t.Fatalf("unexpected SVG card content: %s", svgStr)
	}
}

func TestStudioSEORoutesSSRAndPublishAllowIndex(t *testing.T) {
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	cfg := &config.Config{
		DataDir:               dir,
		AdminEmail:            "admin@toolbay.local",
		AdminPassword:         "test-password-123",
		Secret:                "0123456789abcdef0123456789abcdef",
		StudioURL:             "https://toolbay.kapukapu.cn",
		SandboxWildcardScheme: "https",
		SandboxWildcardDomain: "app.toolbay.kapukapu.cn",
		CustomDomains:         map[string]string{"www.toolbay.kapukapu.cn": "home"},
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
	signer := token.NewSigner(cfg.Secret)

	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatalf("new router: %v", err)
	}
	RegisterManagementRoutes(r, svc, authProvider, signer, cfg)
	RegisterStudioSEORoutes(r, svc, cfg)
	mux, err := r.BuildMux()
	if err != nil {
		t.Fatalf("build mux: %v", err)
	}

	regUser, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "creator@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "Creator",
	})
	if err != nil {
		t.Fatalf("register creator: %v", err)
	}
	adminLogin, err := authProvider.Login(t.Context(), cfg.AdminEmail, cfg.AdminPassword)
	if err != nil {
		t.Fatalf("admin login: %v", err)
	}

	// Publish home (indexable, pinned), lab-demo (indexable), and hidden-demo (allow_index=false via JSON API)
	creatorActor := &auth.Actor{ID: regUser.User.ID, Email: regUser.User.Email, Name: regUser.User.Name}
	adminActor := &auth.Actor{ID: "a1", Email: cfg.AdminEmail, Name: "兔贝官方", Role: "admin", IsAdmin: true}
	pinnedTrue := true
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:        "home",
		Name:        "兔贝 ToolBay 官方首页",
		Description: "官网介绍",
		Category:    "官方展示",
		Visibility:  "public",
		Pinned:      &pinnedTrue,
		HTMLBytes:   []byte(`<html><body>home</body></html>`),
		Activate:    true,
	}, adminActor); err != nil {
		t.Fatalf("publish home: %v", err)
	}
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:        "daily-notes",
		Name:        "每日便签",
		Description: "随手记灵感",
		Category:    "效率工具",
		Visibility:  "public",
		HTMLBytes:   []byte(`<html><body>notes</body></html>`),
		Activate:    true,
	}, creatorActor); err != nil {
		t.Fatalf("publish daily-notes: %v", err)
	}

	// Publish with JSON allow_index=false via management API
	jsonBody := `{"slug":"secret-seo","name":"Secret SEO","category":"效率工具","visibility":"public","allow_index":false,"html":"<html><body>secret</body></html>"}`
	reqPubJSON := httptest.NewRequest(http.MethodPost, "/api/toolbay/tools/publish", strings.NewReader(jsonBody))
	reqPubJSON.Header.Set("Content-Type", "application/json")
	reqPubJSON.Header.Set("Authorization", "Bearer "+regUser.Token)
	recPubJSON := httptest.NewRecorder()
	mux.ServeHTTP(recPubJSON, reqPubJSON)
	if recPubJSON.Code != http.StatusCreated || !strings.Contains(recPubJSON.Body.String(), `"allow_index":false`) {
		t.Fatalf("expected 201 with allow_index=false, got %d: %s", recPubJSON.Code, recPubJSON.Body.String())
	}

	// Publish with multipart allow_index=false via management API
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	_ = mw.WriteField("slug", "mp-noindex")
	_ = mw.WriteField("name", "MP NoIndex")
	_ = mw.WriteField("visibility", "public")
	_ = mw.WriteField("allow_index", "false")
	_ = mw.WriteField("html", "<html><body>mp</body></html>")
	_ = mw.Close()
	reqPubMP := httptest.NewRequest(http.MethodPost, "/api/toolbay/tools/publish", &mpBuf)
	reqPubMP.Header.Set("Content-Type", mw.FormDataContentType())
	reqPubMP.Header.Set("Authorization", "Bearer "+regUser.Token)
	recPubMP := httptest.NewRecorder()
	mux.ServeHTTP(recPubMP, reqPubMP)
	if recPubMP.Code != http.StatusCreated || !strings.Contains(recPubMP.Body.String(), `"allow_index":false`) {
		t.Fatalf("expected 201 multipart with allow_index=false, got %d: %s", recPubMP.Code, recPubMP.Body.String())
	}

	// Toggle allow_index via PATCH /api/toolbay/tools/{slug}
	reqPatch := httptest.NewRequest(http.MethodPatch, "/api/toolbay/tools/mp-noindex", strings.NewReader(`{"allow_index":true}`))
	reqPatch.Header.Set("Content-Type", "application/json")
	reqPatch.Header.Set("Authorization", "Bearer "+adminLogin.Token)
	recPatch := httptest.NewRecorder()
	mux.ServeHTTP(recPatch, reqPatch)
	if recPatch.Code != http.StatusOK || !strings.Contains(recPatch.Body.String(), `"allow_index":true`) {
		t.Fatalf("expected 200 PATCH allow_index=true, got %d: %s", recPatch.Code, recPatch.Body.String())
	}
	// Restore mp-noindex back to allow_index=false for clean sitemap assertions below
	reqPatchBack := httptest.NewRequest(http.MethodPatch, "/api/toolbay/tools/mp-noindex", strings.NewReader(`{"allow_index":false}`))
	reqPatchBack.Header.Set("Content-Type", "application/json")
	reqPatchBack.Header.Set("Authorization", "Bearer "+regUser.Token)
	recPatchBack := httptest.NewRecorder()
	mux.ServeHTTP(recPatchBack, reqPatchBack)
	if recPatchBack.Code != http.StatusOK {
		t.Fatalf("expected 200 PATCH back to false, got %d", recPatchBack.Code)
	}

	// 1. GET /robots.txt
	reqRob := httptest.NewRequest(http.MethodGet, "/robots.txt", nil)
	recRob := httptest.NewRecorder()
	mux.ServeHTTP(recRob, reqRob)
	if recRob.Code != http.StatusOK {
		t.Fatalf("expected 200 /robots.txt, got %d", recRob.Code)
	}
	robBody := recRob.Body.String()
	for _, want := range []string{"Allow: /explore", "Disallow: /api/", "Disallow: /_/", "Disallow: /oauth/", "Disallow: /console", "Sitemap: https://toolbay.kapukapu.cn/sitemap.xml"} {
		if !strings.Contains(robBody, want) {
			t.Fatalf("expected /robots.txt to contain %q, got:\n%s", want, robBody)
		}
	}

	// 2. GET /sitemap.xml
	reqMap := httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil)
	recMap := httptest.NewRecorder()
	mux.ServeHTTP(recMap, reqMap)
	if recMap.Code != http.StatusOK || !strings.Contains(recMap.Header().Get("Content-Type"), "application/xml") {
		t.Fatalf("expected 200 application/xml /sitemap.xml, got %d %q", recMap.Code, recMap.Header().Get("Content-Type"))
	}
	var parsedMap sitemapURLSet
	if err := xml.Unmarshal(recMap.Body.Bytes(), &parsedMap); err != nil {
		t.Fatalf("unmarshal /sitemap.xml: %v\n%s", err, recMap.Body.String())
	}
	mapStr := recMap.Body.String()
	for _, want := range []string{
		"https://toolbay.kapukapu.cn/",
		"https://toolbay.kapukapu.cn/explore",
		"https://www.toolbay.kapukapu.cn/",
		"https://daily-notes.app.toolbay.kapukapu.cn/",
	} {
		if !strings.Contains(mapStr, want) {
			t.Fatalf("expected /sitemap.xml to contain %q, got:\n%s", want, mapStr)
		}
	}
	if strings.Contains(mapStr, "secret-seo") || strings.Contains(mapStr, "mp-noindex") {
		t.Fatalf("expected noindex tools excluded from /sitemap.xml, got:\n%s", mapStr)
	}

	// 3. GET /og-default.png
	reqOG := httptest.NewRequest(http.MethodGet, "/og-default.png", nil)
	recOG := httptest.NewRecorder()
	mux.ServeHTTP(recOG, reqOG)
	if recOG.Code != http.StatusOK || recOG.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("expected 200 image/png /og-default.png, got %d", recOG.Code)
	}
	ogCfg, err := png.DecodeConfig(bytes.NewReader(recOG.Body.Bytes()))
	if err != nil || ogCfg.Width != 1200 || ogCfg.Height != 630 {
		t.Fatalf("expected 1200x630 /og-default.png, got %+v err=%v", ogCfg, err)
	}

	// 4. GET /explore & /explore/{category}
	reqExp := httptest.NewRequest(http.MethodGet, "/explore", nil)
	recExp := httptest.NewRecorder()
	mux.ServeHTTP(recExp, reqExp)
	if recExp.Code != http.StatusOK {
		t.Fatalf("expected 200 /explore, got %d", recExp.Code)
	}
	expBody := recExp.Body.String()
	if !strings.Contains(expBody, "每日便签") || !strings.Contains(expBody, "CollectionPage") || !strings.Contains(expBody, "BreadcrumbList") || !strings.Contains(expBody, "https://daily-notes.app.toolbay.kapukapu.cn/") {
		t.Fatalf("unexpected /explore HTML: %s", expBody)
	}
	if strings.Contains(expBody, "secret-seo") || strings.Contains(expBody, "窥视") {
		t.Fatalf("unexpected hidden or forbidden content in /explore: %s", expBody)
	}

	reqExpCat := httptest.NewRequest(http.MethodGet, "/explore/%E6%95%88%E7%8E%87%E5%B7%A5%E5%85%B7", nil)
	recExpCat := httptest.NewRecorder()
	mux.ServeHTTP(recExpCat, reqExpCat)
	if recExpCat.Code != http.StatusOK || !strings.Contains(recExpCat.Body.String(), "每日便签") {
		t.Fatalf("expected 200 /explore/效率工具 with 每日便签, got %d", recExpCat.Code)
	}

	reqExp404 := httptest.NewRequest(http.MethodGet, "/explore/nonexistent-cat", nil)
	recExp404 := httptest.NewRecorder()
	mux.ServeHTTP(recExp404, reqExp404)
	if recExp404.Code != http.StatusNotFound || recExp404.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Fatalf("expected 404 + noindex for nonexistent category, got %d (%q)", recExp404.Code, recExp404.Header().Get("X-Robots-Tag"))
	}

	// 5. RenderStudioIndexHTML SSR check
	rawIndex := []byte(`<!doctype html><html lang="zh-CN"><head><meta charset="UTF-8"><title>兔贝 ToolBay</title></head><body><div id="root"></div></body></html>`)
	renderedIndex := string(RenderStudioIndexHTML(rawIndex, svc, cfg, httptest.NewRequest(http.MethodGet, "/", nil)))
	for _, want := range []string{
		`<link rel="canonical" href="https://toolbay.kapukapu.cn/">`,
		`<meta property="og:image" content="https://toolbay.kapukapu.cn/og-default.png">`,
		`"@type":"WebSite"`,
		`"@type":"ItemList"`,
		`<div id="root"><noscript>`,
		`https://toolbay.kapukapu.cn/explore`,
		`https://daily-notes.app.toolbay.kapukapu.cn/`,
	} {
		if !strings.Contains(renderedIndex, want) {
			t.Fatalf("expected rendered Studio index.html to contain %q, got:\n%s", want, renderedIndex)
		}
	}
	if strings.Contains(renderedIndex, "secret-seo") || strings.Contains(renderedIndex, "窥视") {
		t.Fatalf("unexpected secret or forbidden content in rendered Studio index.html: %s", renderedIndex)
	}
}

func makeAPITestEnv(t *testing.T) (*service.Service, *auth.Provider, *token.Signer, http.Handler, *http.Server) {
	t.Helper()
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	cfg := &config.Config{
		DataDir:            dir,
		AdminEmail:         "admin@toolbay.local",
		AdminPassword:      "test-password-123",
		Secret:             "0123456789abcdef0123456789abcdef",
		MaxToolsPerUser:    10,
		MaxVersionsPerTool: 5,
		StudioURL:          "https://toolbay.kapukapu.cn",
		SandboxWildcardDomain: "app.toolbay.kapukapu.cn",
		SandboxWildcardScheme: "https",
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	casStore, err := cas.New(filepath.Join(dir, "cas"))
	if err != nil {
		t.Fatalf("cas new: %v", err)
	}
	svc := service.New(app, casStore)
	svc.ConfigureQuotas(cfg.MaxToolsPerUser, cfg.MaxVersionsPerTool, cfg.RequireInviteCode)
	authProvider := auth.NewProvider(app, "")
	signer := token.NewSigner(cfg.Secret)

	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatalf("new router: %v", err)
	}
	RegisterManagementRoutes(r, svc, authProvider, signer, cfg)
	mux, err := r.BuildMux()
	if err != nil {
		t.Fatalf("build mux: %v", err)
	}
	sandboxSrv := NewSandboxServer(":0", svc, signer, cfg.SandboxWildcardDomain, cfg.StudioURL, nil)
	return svc, authProvider, signer, mux, sandboxSrv
}

func TestManagementScopedCITokensAndEndpoints(t *testing.T) {
	svc, authProvider, _, mux, _ := makeAPITestEnv(t)

	regOwner, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "ci-owner@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "CIOwner",
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	adminLogin, err := authProvider.Login(t.Context(), "admin@toolbay.local", "test-password-123")
	if err != nil {
		t.Fatalf("admin login: %v", err)
	}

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

	// Publish two apps as owner and one as admin
	for _, slug := range []string{"ci-app", "other-app"} {
		rec := doJSON(http.MethodPost, "/api/toolbay/tools/publish", regOwner.Token, map[string]any{
			"slug":       slug,
			"name":       slug,
			"visibility": "public",
			"html":       "<html><body>" + slug + "</body></html>",
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("publish %s: %d %s", slug, rec.Code, rec.Body.String())
		}
	}
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "admin-ci-app",
		Name:       "Admin CI App",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>admin</body></html>`),
		Activate:   true,
	}, &adminLogin.User); err != nil {
		t.Fatalf("publish admin-ci-app: %v", err)
	}

	// Mint single-app scoped token with deploy + data:read only
	recMint := doJSON(http.MethodPost, "/api/toolbay/tokens", regOwner.Token, map[string]any{
		"name":   "GitHub Actions CI",
		"slug":   "ci-app",
		"scopes": []string{"deploy", "data:read"},
	})
	if recMint.Code != http.StatusCreated {
		t.Fatalf("mint scoped token: %d %s", recMint.Code, recMint.Body.String())
	}
	var mintResp service.CreateAPITokenResult
	if err := json.Unmarshal(recMint.Body.Bytes(), &mintResp); err != nil {
		t.Fatalf("decode mint response: %v", err)
	}
	if len(mintResp.Token.AllowedSlugs) != 1 || mintResp.Token.AllowedSlugs[0] != "ci-app" {
		t.Fatalf("unexpected allowed_slugs: %+v", mintResp.Token.AllowedSlugs)
	}
	scopedTok := mintResp.RawToken

	// Allowed: deploy ci-app, patch ci-app, read data summary
	if rec := doJSON(http.MethodPost, "/api/toolbay/tools/publish", scopedTok, map[string]any{
		"slug": "ci-app",
		"html": "<html><body>v2</body></html>",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 publishing ci-app with scoped token, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodPatch, "/api/toolbay/tools/ci-app", scopedTok, map[string]any{
		"description": "Updated from CI",
	}); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 patching ci-app, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodGet, "/api/toolbay/tools/ci-app/data/summary", scopedTok, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 reading data summary, got %d: %s", rec.Code, rec.Body.String())
	}

	// Forbidden: other-app publish, data write, analytics read, delete, tokens list
	if rec := doJSON(http.MethodPost, "/api/toolbay/tools/publish", scopedTok, map[string]any{
		"slug": "other-app",
		"html": "<html><body>nope</body></html>",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 publishing other-app with scoped token, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodPut, "/api/toolbay/tools/ci-app/data/kv/k1", scopedTok, map[string]any{"value": "v1"}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 writing KV without data:write scope, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodGet, "/api/toolbay/tools/ci-app/analytics", scopedTok, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 reading analytics without analytics:read scope, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodDelete, "/api/toolbay/tools/ci-app", scopedTok, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 deleting ci-app without delete scope, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodGet, "/api/toolbay/tokens", scopedTok, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 listing tokens with scoped token, got %d: %s", rec.Code, rec.Body.String())
	}

	// Admin scoped token MUST still be rejected on /admin/*
	recAdminMint := doJSON(http.MethodPost, "/api/toolbay/tokens", adminLogin.Token, map[string]any{
		"name":   "Admin Scoped",
		"slug":   "admin-ci-app",
		"scopes": []string{"*"},
	})
	if recAdminMint.Code != http.StatusCreated {
		t.Fatalf("mint admin scoped token: %d %s", recAdminMint.Code, recAdminMint.Body.String())
	}
	var adminMintResp service.CreateAPITokenResult
	_ = json.Unmarshal(recAdminMint.Body.Bytes(), &adminMintResp)
	if rec := doJSON(http.MethodGet, "/api/toolbay/admin/system", adminMintResp.RawToken, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on /admin/system for scoped admin token, got %d: %s", rec.Code, rec.Body.String())
	}

	// Legacy full-account personal token preserves full access including delete
	recFullMint := doJSON(http.MethodPost, "/api/toolbay/tokens", regOwner.Token, map[string]any{
		"name": "Full CLI",
	})
	if recFullMint.Code != http.StatusCreated {
		t.Fatalf("mint full token: %d %s", recFullMint.Code, recFullMint.Body.String())
	}
	var fullMintResp service.CreateAPITokenResult
	_ = json.Unmarshal(recFullMint.Body.Bytes(), &fullMintResp)
	if rec := doJSON(http.MethodDelete, "/api/toolbay/tools/other-app", fullMintResp.RawToken, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting other-app with legacy full token, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSandboxTableAndKVACLEnforcement(t *testing.T) {
	svc, authProvider, signer, mux, sandboxSrv := makeAPITestEnv(t)

	regOwner, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "acl-owner@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "ACLOwner",
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}

	// Publish with kv_readonly=true and table_acl via management API
	pubBody := map[string]any{
		"slug":        "acl-sandbox",
		"name":        "ACL Sandbox",
		"visibility":  "public",
		"kv_readonly": true,
		"table_acl": map[string]string{
			"votes":   service.TableACLAppendOnly,
			"catalog": service.TableACLReadOnly,
		},
		"html": "<html><body><h1>ACL</h1></body></html>",
	}
	rawPub, _ := json.Marshal(pubBody)
	reqPub := httptest.NewRequest(http.MethodPost, "/api/toolbay/tools/publish", bytes.NewReader(rawPub))
	reqPub.Header.Set("Content-Type", "application/json")
	reqPub.Header.Set("Authorization", "Bearer "+regOwner.Token)
	recPub := httptest.NewRecorder()
	mux.ServeHTTP(recPub, reqPub)
	if recPub.Code != http.StatusCreated {
		t.Fatalf("publish acl-sandbox: %d %s", recPub.Code, recPub.Body.String())
	}

	// Creator can still write KV and seed catalog via management API / service
	if _, err := svc.SetKV("acl-sandbox", "config", map[string]any{"theme": "warm"}, "owner"); err != nil {
		t.Fatalf("owner set kv: %v", err)
	}
	catRow, err := svc.AddRow("acl-sandbox", "catalog", map[string]any{"name": "Item 1"}, "owner")
	if err != nil {
		t.Fatalf("owner add catalog row: %v", err)
	}

	// Verify HTML injects kvReadOnly & tableAcl in __TOOLBAY_CTX__ and sdk.js exposes them
	reqHTML := httptest.NewRequest(http.MethodGet, "https://acl-sandbox.app.toolbay.kapukapu.cn/", nil)
	recHTML := httptest.NewRecorder()
	sandboxSrv.Handler.ServeHTTP(recHTML, reqHTML)
	if recHTML.Code != http.StatusOK {
		t.Fatalf("get sandbox html: %d", recHTML.Code)
	}
	htmlBody := recHTML.Body.String()
	if !strings.Contains(htmlBody, `"kvReadOnly":true`) || !strings.Contains(htmlBody, `"votes":"append_only"`) || !strings.Contains(htmlBody, `"catalog":"read_only"`) {
		t.Fatalf("expected kvReadOnly & tableAcl in injected context, got:\n%s", htmlBody)
	}

	reqSDK := httptest.NewRequest(http.MethodGet, "https://acl-sandbox.app.toolbay.kapukapu.cn/_sdk/toolbay.js", nil)
	recSDK := httptest.NewRecorder()
	sandboxSrv.Handler.ServeHTTP(recSDK, reqSDK)
	if recSDK.Code != http.StatusOK || !strings.Contains(recSDK.Body.String(), "kvReadOnly:") || !strings.Contains(recSDK.Body.String(), "tableAcl:") || !strings.Contains(recSDK.Body.String(), "payload.props") {
		t.Fatalf("expected updated sdk.js helpers, got %d", recSDK.Code)
	}

	tok, _ := signer.IssueSandboxToken("acl-sandbox", time.Hour)
	doData := func(method, path string, body string) *httptest.ResponseRecorder {
		var rdr io.Reader
		if body != "" {
			rdr = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, path, rdr)
		req.Header.Set("X-ToolBay-Token", tok)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		sandboxSrv.Handler.ServeHTTP(rec, req)
		return rec
	}

	// KV: GET allowed (200), PUT & DELETE blocked (403)
	if rec := doData(http.MethodGet, "/_data/acl-sandbox/kv/config", ""); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 GET kv when kv_readonly=true, got %d", rec.Code)
	}
	if rec := doData(http.MethodPut, "/_data/acl-sandbox/kv/config", `{"value":"x"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 PUT kv when kv_readonly=true, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doData(http.MethodDelete, "/_data/acl-sandbox/kv/config", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 DELETE kv when kv_readonly=true, got %d: %s", rec.Code, rec.Body.String())
	}

	// catalog (read_only): GET 200, POST/PATCH/DELETE 403
	if rec := doData(http.MethodGet, "/_data/acl-sandbox/tables/catalog", ""); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 GET read_only table, got %d", rec.Code)
	}
	if rec := doData(http.MethodPost, "/_data/acl-sandbox/tables/catalog", `{"data":{"name":"hack"}}`); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 POST read_only table, got %d", rec.Code)
	}
	if rec := doData(http.MethodPatch, "/_data/acl-sandbox/tables/catalog/"+catRow.ID, `{"data":{"name":"hack"}}`); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 PATCH read_only table, got %d", rec.Code)
	}

	// votes (append_only): POST 201, GET 200, PATCH/PUT/DELETE row & DELETE table clear -> 403
	recVote := doData(http.MethodPost, "/_data/acl-sandbox/tables/votes", `{"data":{"choice":"A"}}`)
	if recVote.Code != http.StatusCreated {
		t.Fatalf("expected 201 POST append_only table, got %d: %s", recVote.Code, recVote.Body.String())
	}
	var voteRow service.RowDTO
	_ = json.Unmarshal(recVote.Body.Bytes(), &voteRow)
	if rec := doData(http.MethodPatch, "/_data/acl-sandbox/tables/votes/"+voteRow.ID, `{"data":{"choice":"B"}}`); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 PATCH append_only row, got %d", rec.Code)
	}
	if rec := doData(http.MethodDelete, "/_data/acl-sandbox/tables/votes/"+voteRow.ID, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 DELETE append_only row, got %d", rec.Code)
	}
	if rec := doData(http.MethodDelete, "/_data/acl-sandbox/tables/votes", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 DELETE append_only clear table, got %d", rec.Code)
	}

	// Update table ACL via PUT /api/toolbay/tools/{slug}/table-acl to set wildcard read_only
	reqSetACL := httptest.NewRequest(http.MethodPut, "/api/toolbay/tools/acl-sandbox/table-acl", strings.NewReader(`{"table":"*","mode":"read_only"}`))
	reqSetACL.Header.Set("Content-Type", "application/json")
	reqSetACL.Header.Set("Authorization", "Bearer "+regOwner.Token)
	recSetACL := httptest.NewRecorder()
	mux.ServeHTTP(recSetACL, reqSetACL)
	if recSetACL.Code != http.StatusOK {
		t.Fatalf("PUT table-acl: %d %s", recSetACL.Code, recSetACL.Body.String())
	}
	if rec := doData(http.MethodPost, "/_data/acl-sandbox/tables/unlisted", `{"data":{"x":1}}`); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 POST unlisted table under *:read_only, got %d", rec.Code)
	}
}

func TestSandboxTrackPropsAndAnalyticsGroupBy(t *testing.T) {
	_, authProvider, signer, mux, sandboxSrv := makeAPITestEnv(t)

	regOwner, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "an-owner@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "AnOwner",
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}

	reqPub := httptest.NewRequest(http.MethodPost, "/api/toolbay/tools/publish", strings.NewReader(`{"slug":"props-http","name":"Props HTTP","visibility":"public","html":"<html><body>ok</body></html>"}`))
	reqPub.Header.Set("Content-Type", "application/json")
	reqPub.Header.Set("Authorization", "Bearer "+regOwner.Token)
	recPub := httptest.NewRecorder()
	mux.ServeHTTP(recPub, reqPub)
	if recPub.Code != http.StatusCreated {
		t.Fatalf("publish props-http: %d %s", recPub.Code, recPub.Body.String())
	}

	tok, _ := signer.IssueSandboxToken("props-http", time.Hour)
	for _, payload := range []string{
		`{"event":"share","props":{"channel":"wechat","step":1}}`,
		`{"event":"share","props":{"channel":"wechat","step":1}}`,
		`{"event":"share","props":{"channel":"link","step":2}}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/_data/props-http/track", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-ToolBay-Token", tok)
		rec := httptest.NewRecorder()
		sandboxSrv.Handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("track event: %d %s", rec.Code, rec.Body.String())
		}
	}

	reqAnalytics := httptest.NewRequest(http.MethodGet, "/api/toolbay/tools/props-http/analytics?days=7&event=share&group_by=channel,step&limit=10", nil)
	reqAnalytics.Header.Set("Authorization", "Bearer "+regOwner.Token)
	recAnalytics := httptest.NewRecorder()
	mux.ServeHTTP(recAnalytics, reqAnalytics)
	if recAnalytics.Code != http.StatusOK {
		t.Fatalf("GET analytics: %d %s", recAnalytics.Code, recAnalytics.Body.String())
	}
	var resp service.ToolAnalyticsResponse
	if err := json.Unmarshal(recAnalytics.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode analytics response: %v", err)
	}
	if len(resp.AvailablePropKeys) != 2 || len(resp.Breakdown) != 2 {
		t.Fatalf("unexpected analytics breakdown response: %+v", resp)
	}
	if resp.Breakdown[0].Count != 2 || resp.Breakdown[0].Dimensions["channel"] != "wechat" || resp.Breakdown[0].Dimensions["step"] != "1" {
		t.Fatalf("unexpected top breakdown item: %+v", resp.Breakdown[0])
	}
}

func TestManagementOGImageUploadAndSandboxServing(t *testing.T) {
	_, authProvider, _, mux, sandboxSrv := makeAPITestEnv(t)

	regOwner, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "og-owner@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "OGOwner",
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}

	reqPub := httptest.NewRequest(http.MethodPost, "/api/toolbay/tools/publish", strings.NewReader(`{"slug":"og-http","name":"OG HTTP","visibility":"public","html":"<html><head><title>OG</title></head><body>hi</body></html>"}`))
	reqPub.Header.Set("Content-Type", "application/json")
	reqPub.Header.Set("Authorization", "Bearer "+regOwner.Token)
	recPub := httptest.NewRecorder()
	mux.ServeHTTP(recPub, reqPub)
	if recPub.Code != http.StatusCreated {
		t.Fatalf("publish og-http: %d %s", recPub.Code, recPub.Body.String())
	}

	// Build a valid JPEG cover image
	img := image.NewRGBA(image.Rect(0, 0, 120, 63))
	img.Set(0, 0, color.RGBA{R: 0xF2, G: 0x64, B: 0x30, A: 0xFF})
	var jpegBuf bytes.Buffer
	if err := jpeg.Encode(&jpegBuf, img, nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	jpegBytes := jpegBuf.Bytes()

	// Upload via multipart PUT /api/toolbay/tools/og-http/og-image
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	fw, _ := mw.CreateFormFile("file", "cover.jpg")
	_, _ = fw.Write(jpegBytes)
	_ = mw.Close()

	reqPut := httptest.NewRequest(http.MethodPut, "/api/toolbay/tools/og-http/og-image", &mpBuf)
	reqPut.Header.Set("Content-Type", mw.FormDataContentType())
	reqPut.Header.Set("Authorization", "Bearer "+regOwner.Token)
	recPut := httptest.NewRecorder()
	mux.ServeHTTP(recPut, reqPut)
	if recPut.Code != http.StatusOK {
		t.Fatalf("PUT og-image: %d %s", recPut.Code, recPut.Body.String())
	}
	var putResp struct {
		Tool service.ToolDTO `json:"tool"`
	}
	_ = json.Unmarshal(recPut.Body.Bytes(), &putResp)
	if !putResp.Tool.HasCustomOGImage || len(putResp.Tool.OGImageTag) != 8 {
		t.Fatalf("expected has_custom_og_image=true & 8-char og_image_tag, got %+v", putResp.Tool)
	}

	// HTML includes ?v=1&t=<og_image_tag> in og:image meta tag
	reqHTML := httptest.NewRequest(http.MethodGet, "https://og-http.app.toolbay.kapukapu.cn/", nil)
	recHTML := httptest.NewRecorder()
	sandboxSrv.Handler.ServeHTTP(recHTML, reqHTML)
	if recHTML.Code != http.StatusOK {
		t.Fatalf("GET sandbox html: %d", recHTML.Code)
	}
	wantOGMeta := "/_sdk/og/og-http.png?v=1&amp;t=" + putResp.Tool.OGImageTag
	if !strings.Contains(recHTML.Body.String(), wantOGMeta) {
		t.Fatalf("expected og:image meta URL to contain %q, got:\n%s", wantOGMeta, recHTML.Body.String())
	}

	// GET /_sdk/og/og-http.png serves the uploaded custom JPEG bytes & mime type
	reqOG := httptest.NewRequest(http.MethodGet, "https://og-http.app.toolbay.kapukapu.cn/_sdk/og/og-http.png?v=1&t="+putResp.Tool.OGImageTag, nil)
	recOG := httptest.NewRecorder()
	sandboxSrv.Handler.ServeHTTP(recOG, reqOG)
	if recOG.Code != http.StatusOK || recOG.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("expected 200 image/jpeg for custom OG image, got %d (%q)", recOG.Code, recOG.Header().Get("Content-Type"))
	}
	if !bytes.Equal(recOG.Body.Bytes(), jpegBytes) {
		t.Fatalf("expected custom OG image bytes to match uploaded JPEG")
	}

	// DELETE /api/toolbay/tools/og-http/og-image restores default generated PNG
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/toolbay/tools/og-http/og-image", nil)
	reqDel.Header.Set("Authorization", "Bearer "+regOwner.Token)
	recDel := httptest.NewRecorder()
	mux.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusOK {
		t.Fatalf("DELETE og-image: %d %s", recDel.Code, recDel.Body.String())
	}

	reqOGFallback := httptest.NewRequest(http.MethodGet, "https://og-http.app.toolbay.kapukapu.cn/_sdk/og/og-http.png", nil)
	recOGFallback := httptest.NewRecorder()
	sandboxSrv.Handler.ServeHTTP(recOGFallback, reqOGFallback)
	if recOGFallback.Code != http.StatusOK || recOGFallback.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("expected fallback 200 image/png after deleting custom OG image, got %d (%q)", recOGFallback.Code, recOGFallback.Header().Get("Content-Type"))
	}
	cfgPNG, err := png.DecodeConfig(bytes.NewReader(recOGFallback.Body.Bytes()))
	if err != nil || cfgPNG.Width != 1200 || cfgPNG.Height != 630 {
		t.Fatalf("expected 1200x630 fallback OG PNG, got %+v err=%v", cfgPNG, err)
	}
}

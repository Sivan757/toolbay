package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase"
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
	srv := NewSandboxServer(":0", nil, token.NewSigner("0123456789abcdef0123456789abcdef"), "app.toolbay.kapukapu.cn", "https://toolbay.kapukapu.cn")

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
	srv := NewSandboxServer(":0", svc, signer, "app.toolbay.kapukapu.cn", "https://toolbay.kapukapu.cn")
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

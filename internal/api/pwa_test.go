package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/service"
)

func TestSandboxMicroAppPWADefaultWildcardAndPathMode(t *testing.T) {
	svc, _, srv := newTestSandboxEnv(t)
	actor := &auth.Actor{ID: "u1", Email: "dev@example.com", Name: "Dev", Role: "user", IsAdmin: false}

	htmlBody := `<!doctype html><html><head><meta charset="utf-8"><meta name="theme-color" content="#123456"><title>My App</title></head><body><h1>Hello PWA</h1></body></html>`
	_, _, err := svc.Publish(service.PublishInput{
		Slug:        "demo-pwa",
		Name:        "我的随身效率小工具示例",
		Description: "一个自动支持 PWA 的微应用",
		Visibility:  "public",
		ZIPBytes:    makeTestZip(t, map[string]string{"index.html": htmlBody}),
		Activate:    true,
	}, actor)
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}

	// 1. Wildcard subdomain HTML injection
	reqHTML := httptest.NewRequest(http.MethodGet, "https://demo-pwa.app.toolbay.kapukapu.cn/", nil)
	recHTML := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recHTML, reqHTML)
	if recHTML.Code != http.StatusOK {
		t.Fatalf("wildcard HTML status = %d, want 200", recHTML.Code)
	}
	body := recHTML.Body.String()
	for _, want := range []string{
		`<link rel="manifest" href="/manifest.webmanifest?v=1" crossorigin="use-credentials">`,
		`<meta name="mobile-web-app-capable" content="yes">`,
		`<meta name="apple-mobile-web-app-capable" content="yes">`,
		`<link rel="apple-touch-icon" sizes="180x180" href="https://demo-pwa.app.toolbay.kapukapu.cn/_sdk/pwa/apple-touch-icon.png?v=`,
		`"swUrl":"/sw.js?v=1"`,
		`"scope":"/"`,
		`"enabled":true`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("wildcard HTML missing %q", want)
		}
	}
	// Should NOT duplicate existing theme-color meta tag
	if strings.Count(strings.ToLower(body), `name="theme-color"`) != 1 {
		t.Errorf("expected single theme-color meta tag, got %d", strings.Count(strings.ToLower(body), `name="theme-color"`))
	}

	// 2. Wildcard auto-generated manifest.webmanifest
	reqMan := httptest.NewRequest(http.MethodGet, "https://demo-pwa.app.toolbay.kapukapu.cn/manifest.webmanifest", nil)
	recMan := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recMan, reqMan)
	if recMan.Code != http.StatusOK {
		t.Fatalf("wildcard manifest status = %d, want 200", recMan.Code)
	}
	if ct := recMan.Header().Get("Content-Type"); !strings.Contains(ct, "application/manifest+json") {
		t.Fatalf("manifest Content-Type = %q, want application/manifest+json", ct)
	}
	var man pwaWebManifest
	if err := json.Unmarshal(recMan.Body.Bytes(), &man); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	if man.StartURL != "/" || man.Scope != "/" || man.Display != "standalone" {
		t.Fatalf("unexpected wildcard manifest routing: %+v", man)
	}
	if man.ThemeColor != "#123456" || man.BackgroundColor != "#123456" {
		t.Fatalf("expected extracted theme-color #123456, got theme=%q bg=%q", man.ThemeColor, man.BackgroundColor)
	}
	if len(man.Icons) != 3 {
		t.Fatalf("expected 3 PWA icons, got %d", len(man.Icons))
	}

	// 3. Wildcard auto-generated sw.js
	reqSW := httptest.NewRequest(http.MethodGet, "https://demo-pwa.app.toolbay.kapukapu.cn/sw.js?v=1", nil)
	recSW := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recSW, reqSW)
	if recSW.Code != http.StatusOK {
		t.Fatalf("wildcard sw.js status = %d, want 200", recSW.Code)
	}
	if got := recSW.Header().Get("Service-Worker-Allowed"); got != "/" {
		t.Fatalf("wildcard Service-Worker-Allowed = %q, want /", got)
	}
	if got := recSW.Header().Get("Cache-Control"); !strings.Contains(got, "no-store") {
		t.Fatalf("sw.js Cache-Control = %q, want no-store", got)
	}

	// 4. Path mode (/t/<slug>/) manifest & sw.js
	reqPathMan := httptest.NewRequest(http.MethodGet, "http://sandbox.local/t/demo-pwa/manifest.webmanifest", nil)
	recPathMan := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recPathMan, reqPathMan)
	if recPathMan.Code != http.StatusOK {
		t.Fatalf("path manifest status = %d, want 200", recPathMan.Code)
	}
	var pathMan pwaWebManifest
	if err := json.Unmarshal(recPathMan.Body.Bytes(), &pathMan); err != nil {
		t.Fatalf("unmarshal path manifest: %v", err)
	}
	if pathMan.StartURL != "/t/demo-pwa/" || pathMan.Scope != "/t/demo-pwa/" {
		t.Fatalf("unexpected path manifest scope: %+v", pathMan)
	}

	reqPathSW := httptest.NewRequest(http.MethodGet, "http://sandbox.local/t/demo-pwa/sw.js", nil)
	recPathSW := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recPathSW, reqPathSW)
	if recPathSW.Code != http.StatusOK {
		t.Fatalf("path sw.js status = %d, want 200", recPathSW.Code)
	}
	if got := recPathSW.Header().Get("Service-Worker-Allowed"); got != "/t/demo-pwa/" {
		t.Fatalf("path Service-Worker-Allowed = %q, want /t/demo-pwa/", got)
	}

	// 5. Embedded /_sdk/pwa/* icon assets
	for _, iconPath := range []string{
		"/_sdk/pwa/icon-192.png",
		"/_sdk/pwa/icon-512.png",
		"/_sdk/pwa/icon-maskable-512.png",
		"/_sdk/pwa/apple-touch-icon.png",
	} {
		reqIcon := httptest.NewRequest(http.MethodGet, "https://demo-pwa.app.toolbay.kapukapu.cn"+iconPath, nil)
		recIcon := httptest.NewRecorder()
		srv.Handler.ServeHTTP(recIcon, reqIcon)
		if recIcon.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", iconPath, recIcon.Code)
		}
		if ct := recIcon.Header().Get("Content-Type"); ct != "image/png" {
			t.Fatalf("%s Content-Type = %q, want image/png", iconPath, ct)
		}
	}

	// 6. Preview mode disables SW auto-registration
	reqPreview := httptest.NewRequest(http.MethodGet, "https://demo-pwa.app.toolbay.kapukapu.cn/?_tb_preview=1", nil)
	recPreview := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recPreview, reqPreview)
	if recPreview.Code != http.StatusOK {
		t.Fatalf("preview status = %d, want 200", recPreview.Code)
	}
	if !strings.Contains(recPreview.Body.String(), `"pwa":{"enabled":false`) {
		t.Errorf("expected preview mode to set pwa.enabled=false")
	}
}

func TestSandboxMicroAppPWACustomBundleOverrides(t *testing.T) {
	svc, _, srv := newTestSandboxEnv(t)
	actor := &auth.Actor{ID: "u1", Email: "dev@example.com", Name: "Dev", Role: "user", IsAdmin: false}

	zipBytes := makeTestZip(t, map[string]string{
		"index.html":           `<!doctype html><html><head><link rel="manifest" href="/manifest.webmanifest"><title>Custom</title></head><body>Custom PWA</body></html>`,
		"manifest.webmanifest": `{"name":"Custom Bundled App","start_url":"/","display":"standalone"}`,
		"sw.js":                `self.addEventListener('install', () => self.skipWaiting()); // custom-sw`,
	})
	_, _, err := svc.Publish(service.PublishInput{
		Slug:       "custom-pwa",
		Name:       "Custom PWA",
		Visibility: "public",
		ZIPBytes:   zipBytes,
		Activate:   true,
	}, actor)
	if err != nil {
		t.Fatalf("Publish custom bundle: %v", err)
	}

	// Custom manifest served verbatim with application/manifest+json
	reqMan := httptest.NewRequest(http.MethodGet, "https://custom-pwa.app.toolbay.kapukapu.cn/manifest.webmanifest", nil)
	recMan := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recMan, reqMan)
	if recMan.Code != http.StatusOK {
		t.Fatalf("custom manifest status = %d, want 200", recMan.Code)
	}
	if !strings.Contains(recMan.Body.String(), "Custom Bundled App") {
		t.Fatalf("expected custom manifest content, got %s", recMan.Body.String())
	}
	if ct := recMan.Header().Get("Content-Type"); !strings.Contains(ct, "application/manifest+json") {
		t.Fatalf("custom manifest Content-Type = %q", ct)
	}

	// Custom sw.js served verbatim with Service-Worker-Allowed and no-store
	reqSW := httptest.NewRequest(http.MethodGet, "https://custom-pwa.app.toolbay.kapukapu.cn/sw.js", nil)
	recSW := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recSW, reqSW)
	if recSW.Code != http.StatusOK {
		t.Fatalf("custom sw.js status = %d, want 200", recSW.Code)
	}
	if !strings.Contains(recSW.Body.String(), "custom-sw") {
		t.Fatalf("expected custom sw.js content, got %s", recSW.Body.String())
	}
	if got := recSW.Header().Get("Service-Worker-Allowed"); got != "/" {
		t.Fatalf("custom sw.js Service-Worker-Allowed = %q, want /", got)
	}
	if got := recSW.Header().Get("Cache-Control"); !strings.Contains(got, "no-store") {
		t.Fatalf("custom sw.js Cache-Control = %q, want no-store", got)
	}

	// HTML should not inject duplicate <link rel="manifest">
	reqHTML := httptest.NewRequest(http.MethodGet, "https://custom-pwa.app.toolbay.kapukapu.cn/", nil)
	recHTML := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recHTML, reqHTML)
	if strings.Count(strings.ToLower(recHTML.Body.String()), `rel="manifest"`) != 1 {
		t.Errorf("expected single manifest link tag when HTML already provides one")
	}
}

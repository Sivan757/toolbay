package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/service"
)

func TestStudioSSRPreloadsTopThumbnailsAndDedupsMeta(t *testing.T) {
	svc, _, _ := newTestSandboxEnv(t)
	svc.ConfigureQuotas(20, 10, false)
	cfg := &config.Config{
		StudioURL: "https://toolbay.kapukapu.cn",
	}
	admin := &auth.Actor{ID: "admin-1", Email: "admin@example.com", Name: "兔贝官方", Role: "admin", IsAdmin: true}
	png1x1 := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D,
		0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53, 0xDE, 0x00, 0x00, 0x00,
		0x0C, 0x49, 0x44, 0x41, 0x54, 0x08, 0xD7, 0x63, 0xF8, 0xCF, 0xC0, 0x00,
		0x00, 0x03, 0x01, 0x01, 0x00, 0x18, 0xDD, 0x8D, 0xB0, 0x00, 0x00, 0x00,
		0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE, 0x42, 0x60, 0x82,
	}

	pinned := true
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "alpha-app",
		Name:       "Alpha App",
		Category:   "效率工具",
		Visibility: "public",
		Pinned:     &pinned,
		HTMLBytes:  []byte(`<html><body>alpha</body></html>`),
		Activate:   true,
	}, admin); err != nil {
		t.Fatalf("publish alpha-app: %v", err)
	}
	alpha, err := svc.SetToolThumbnail("alpha-app", 1, png1x1, admin)
	if err != nil {
		t.Fatalf("set alpha thumb: %v", err)
	}
	passcode := "1234"
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "beta-locked",
		Name:       "Beta Locked",
		Category:   "效率",
		Visibility: "public",
		Passcode:   &passcode,
		HTMLBytes:  []byte(`<html><body>beta</body></html>`),
		Activate:   true,
	}, admin); err != nil {
		t.Fatalf("publish beta-locked: %v", err)
	}
	if _, err := svc.SetToolThumbnail("beta-locked", 1, png1x1, admin); err != nil {
		t.Fatalf("set beta thumb: %v", err)
	}

	rawIndex := []byte(`<!doctype html><html lang="zh-CN"><head><meta charset="UTF-8"><meta name="description" content="desc"><meta property="og:type" content="website"><meta property="og:site_name" content="兔贝 ToolBay"><meta property="og:title" content="title"><meta property="og:description" content="desc"><meta name="twitter:card" content="summary_large_image"><meta name="twitter:title" content="title"><meta name="twitter:description" content="desc"></head><body><div id="root"></div></body></html>`)
	rendered := string(RenderStudioIndexHTML(rawIndex, svc, cfg, httptest.NewRequest(http.MethodGet, "/", nil)))

	for _, tag := range []string{`property="og:type"`, `property="og:site_name"`, `property="og:title"`, `property="og:description"`, `name="twitter:card"`, `name="twitter:title"`, `name="twitter:description"`} {
		if got := strings.Count(rendered, tag); got != 1 {
			t.Errorf("expected exactly 1 occurrence of %s, got %d", tag, got)
		}
	}
	wantPreload := `<link rel="preload" as="image" href="/api/toolbay/public/tools/alpha-app/thumbnail?h=` + alpha.ThumbnailTag + `" fetchpriority="high">`
	if !strings.Contains(rendered, wantPreload) {
		t.Fatalf("missing high-priority thumbnail preload %q in:\n%s", wantPreload, rendered)
	}
	if strings.Contains(rendered, "beta-locked/thumbnail") {
		t.Fatalf("passcode-protected tool thumbnail must not be preloaded")
	}

	// Verify serveCachedThumbnailResponse emits Content-Length.
	recThumb := httptest.NewRecorder()
	reqThumb := httptest.NewRequest(http.MethodGet, "/api/toolbay/public/tools/alpha-app/thumbnail?h="+alpha.ThumbnailTag, nil)
	ev := &core.RequestEvent{
		Event: router.Event{
			Response: recThumb,
			Request:  reqThumb,
		},
	}
	if err := serveCachedThumbnailResponse(ev, alpha.ThumbnailTag+"0000", "image/png", png1x1, true); err != nil {
		t.Fatalf("serveCachedThumbnailResponse: %v", err)
	}
	if got := recThumb.Header().Get("Content-Length"); got != strconv.Itoa(len(png1x1)) {
		t.Errorf("Content-Length = %q, want %d", got, len(png1x1))
	}
	if !bytes.Equal(recThumb.Body.Bytes(), png1x1) {
		t.Errorf("thumbnail body mismatch")
	}
}

func TestSandboxLogoVersionRewriteAndPreload(t *testing.T) {
	svc, _, srv := newTestSandboxEnv(t)
	actor := &auth.Actor{ID: "u1", Email: "u1@example.com", Name: "User", Role: "user"}
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "logo-app",
		Name:       "Logo App",
		Category:   "官方",
		Visibility: "public",
		HTMLBytes:  []byte(`<!doctype html><html><head><title>Logo</title></head><body><img src="/_sdk/logo.png" alt="logo"></body></html>`),
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish logo-app: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "https://logo-app.app.toolbay.kapukapu.cn/", nil)
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	wantVersioned := `src="/_sdk/logo.png?v=` + logoHash + `"`
	wantPreload := `<link rel="preload" as="image" href="https://logo-app.app.toolbay.kapukapu.cn/_sdk/logo.png?v=` + logoHash + `">`
	if !strings.Contains(body, wantVersioned) {
		t.Fatalf("expected versioned logo src %q in HTML", wantVersioned)
	}
	if !strings.Contains(body, wantPreload) {
		t.Fatalf("expected logo preload %q in HTML", wantPreload)
	}

	reqLogo := httptest.NewRequest(http.MethodGet, "https://logo-app.app.toolbay.kapukapu.cn/_sdk/logo.png?v="+logoHash, nil)
	recLogo := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recLogo, reqLogo)
	if got := recLogo.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("versioned logo Cache-Control = %q, want immutable", got)
	}

	// Verify existing logo preload in HTML is rewritten in place without emitting a duplicate preload link.
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "logo-preloaded",
		Name:       "Logo Preloaded",
		Category:   "官方",
		Visibility: "public",
		HTMLBytes:  []byte(`<!doctype html><html><head><title>Logo</title><link rel="preload" as="image" href="/_sdk/logo.png" fetchpriority="high"></head><body><img src="/_sdk/logo.png" alt="logo"></body></html>`),
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish logo-preloaded: %v", err)
	}
	reqPre := httptest.NewRequest(http.MethodGet, "https://logo-preloaded.app.toolbay.kapukapu.cn/", nil)
	recPre := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recPre, reqPre)
	if recPre.Code != http.StatusOK {
		t.Fatalf("preloaded status = %d, want 200", recPre.Code)
	}
	preBody := recPre.Body.String()
	if got := strings.Count(preBody, `rel="preload"`); got != 1 {
		t.Fatalf("expected exactly 1 logo preload link, got %d:\n%s", got, preBody)
	}
	if !strings.Contains(preBody, `href="/_sdk/logo.png?v=`+logoHash+`" fetchpriority="high"`) {
		t.Fatalf("expected existing preload href rewritten with ?v=%s", logoHash)
	}
}

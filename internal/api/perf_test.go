package api

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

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

func TestCASGetReadOnlyBytesAndSkeletonCacheParity(t *testing.T) {
	svc, _, srv := newTestSandboxEnv(t)
	actor := &auth.Actor{ID: "u1", Email: "u1@example.com", Name: "User", Role: "user"}
	htmlDoc := []byte(`<!doctype html><html><head><title>Skel</title></head><body><img src="/_sdk/logo.png" alt="logo"></body></html>`)
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "skel-app",
		Name:       "Skeleton App",
		Category:   "效率工具",
		Visibility: "public",
		HTMLBytes:  htmlDoc,
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish skel-app: %v", err)
	}

	toolRec, _, manifest, err := svc.GetVersionAndManifest("skel-app", 1)
	if err != nil {
		t.Fatalf("GetVersionAndManifest: %v", err)
	}
	entry := manifest["index.html"]
	ro, err := svc.CAS().GetReadOnlyBytes(entry.Hash)
	if err != nil {
		t.Fatalf("GetReadOnlyBytes: %v", err)
	}
	cp, err := svc.CAS().GetBytes(entry.Hash)
	if err != nil {
		t.Fatalf("GetBytes: %v", err)
	}
	if !bytes.Equal(ro, cp) {
		t.Fatalf("GetReadOnlyBytes mismatch")
	}

	// Verify cached skeleton produces identical output structure with fresh per-request tokens.
	r1 := injectSDKContextCached(ro, entry.Hash, svc.CatalogVersion(), "https://skel-app.app.toolbay.kapukapu.cn", "https://toolbay.kapukapu.cn", "https://skel-app.app.toolbay.kapukapu.cn/", toolRec, 1, false, true, manifest, "tok-1", false, true)
	r2 := injectSDKContextCached(ro, entry.Hash, svc.CatalogVersion(), "https://skel-app.app.toolbay.kapukapu.cn", "https://toolbay.kapukapu.cn", "https://skel-app.app.toolbay.kapukapu.cn/", toolRec, 1, false, true, manifest, "tok-2", false, true)
	if !bytes.Contains(r1, []byte(`"token":"tok-1"`)) || !bytes.Contains(r2, []byte(`"token":"tok-2"`)) {
		t.Fatalf("expected per-request tokens in cached skeleton renders")
	}
	if !bytes.Equal(bytes.ReplaceAll(r1, []byte("tok-1"), []byte("TOK")), bytes.ReplaceAll(r2, []byte("tok-2"), []byte("TOK"))) {
		t.Fatalf("cached skeleton output diverged between calls")
	}

	// Verify HTTP request succeeds cleanly using GetReadOnlyBytes + skeleton cache.
	req := httptest.NewRequest(http.MethodGet, "https://skel-app.app.toolbay.kapukapu.cn/", nil)
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func benchSyntheticToolRecord() *core.Record {
	col := core.NewBaseCollection("tb_tools")
	col.Fields.Add(
		&core.TextField{Name: "slug"},
		&core.TextField{Name: "name"},
		&core.TextField{Name: "category"},
		&core.TextField{Name: "description"},
		&core.TextField{Name: "visibility"},
		&core.TextField{Name: "lifecycle_status"},
		&core.BoolField{Name: "data_readonly"},
		&core.BoolField{Name: "kv_readonly"},
		&core.BoolField{Name: "allow_remix"},
	)
	rec := core.NewRecord(col)
	rec.Set("slug", "bench-skel")
	rec.Set("name", "Bench Skel")
	rec.Set("category", "效率工具")
	rec.Set("description", "Benchmark synthetic tool")
	rec.Set("visibility", "public")
	rec.Set("lifecycle_status", "active")
	return rec
}

func BenchmarkSandboxInjectSDKContextUncached(b *testing.B) {
	toolRec := benchSyntheticToolRecord()
	htmlDoc := []byte(`<!doctype html><html><head><title>Bench</title></head><body><img src="/_sdk/logo.png" alt="logo"><p>hello world</p></body></html>`)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = injectSDKContext(htmlDoc, "https://bench-skel.app.toolbay.kapukapu.cn", "https://toolbay.kapukapu.cn", "https://bench-skel.app.toolbay.kapukapu.cn/", toolRec, 1, false, true, nil, "tok-bench", false, true)
	}
}

func BenchmarkSandboxInjectSDKContextCached(b *testing.B) {
	toolRec := benchSyntheticToolRecord()
	htmlDoc := []byte(`<!doctype html><html><head><title>Bench</title></head><body><img src="/_sdk/logo.png" alt="logo"><p>hello world</p></body></html>`)
	const fileHash = "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef"
	_ = injectSDKContextCached(htmlDoc, fileHash, 1, "https://bench-skel.app.toolbay.kapukapu.cn", "https://toolbay.kapukapu.cn", "https://bench-skel.app.toolbay.kapukapu.cn/", toolRec, 1, false, true, nil, "tok-warm", false, true)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = injectSDKContextCached(htmlDoc, fileHash, 1, "https://bench-skel.app.toolbay.kapukapu.cn", "https://toolbay.kapukapu.cn", "https://bench-skel.app.toolbay.kapukapu.cn/", toolRec, 1, false, true, nil, "tok-bench", false, true)
	}
}

func TestRenderStudioIndexHTMLSingleflightAndParity(t *testing.T) {
	svc, _, _ := newTestSandboxEnv(t)
	cfg := &config.Config{StudioURL: "https://toolbay.kapukapu.cn"}
	admin := &auth.Actor{ID: "admin-sf", Email: "admin-sf@example.com", Name: "兔贝官方", Role: "admin", IsAdmin: true}
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "sf-demo",
		Name:       "Singleflight Demo",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>ok</body></html>`),
		Activate:   true,
	}, admin); err != nil {
		t.Fatalf("publish: %v", err)
	}

	rawIndex := []byte(`<!doctype html><html><head><title>Studio</title></head><body><div id="root"></div></body></html>`)
	req := httptest.NewRequest(http.MethodGet, "https://toolbay.kapukapu.cn/", nil)

	const goroutines = 8
	etags := make([]string, goroutines)
	htmls := make([][]byte, goroutines)
	gzs := make([][]byte, goroutines)

	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			h, gz, etag := RenderStudioIndexHTMLWithPrecompressed(rawIndex, svc, cfg, req)
			htmls[idx] = h
			gzs[idx] = gz
			etags[idx] = etag
		}(i)
	}
	close(start)
	wg.Wait()

	for i := 1; i < goroutines; i++ {
		if etags[i] != etags[0] || !bytes.Equal(htmls[i], htmls[0]) || !bytes.Equal(gzs[i], gzs[0]) {
			t.Fatalf("goroutine %d diverged from 0: etag %q vs %q", i, etags[i], etags[0])
		}
	}
	if !strings.Contains(string(htmls[0]), "sf-demo") {
		t.Fatalf("expected rendered HTML to contain sf-demo")
	}
}

func buildSyntheticBundleZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestSandboxPreGzippedPublicHTMLCacheWeakETagAnd200ConcurrentBurst(t *testing.T) {
	svc, _, srv := newTestSandboxEnv(t)
	actor := &auth.Actor{ID: "u-burst", Email: "burst@example.com", Name: "Author", Role: "user"}

	// Realistic ~120 KB HTML + ~80 KB hashed JS asset (typical polished year-end summary micro-app).
	htmlDoc := []byte(`<!doctype html><html lang="zh-CN"><head><title>2026 Year End</title><script type="module" src="./assets/app-a1b2c3d4.js"></script></head><body>` +
		strings.Repeat(`<section class="chapter"><h2>2026 Review Milestone</h2><p>ToolBay AI-native micro-app summary content block.</p></section>`, 950) +
		`</body></html>`)
	jsBundle := []byte(`export const summary = ` + strconv.Quote(strings.Repeat("toolbay-year-end-2026-segment-", 2600)) + `;`)
	zipBytes := buildSyntheticBundleZip(t, map[string][]byte{
		"index.html":           htmlDoc,
		"assets/app-a1b2c3d4.js": jsBundle,
	})

	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "year-2026",
		Name:       "2026 年终总结",
		Visibility: "public",
		ZIPBytes:   zipBytes,
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish year-2026: %v", err)
	}

	// 1. Static asset returns pre-gzipped bytes + Content-Length, and weak ETag W/"..." hits 304 Not Modified.
	assetReq := httptest.NewRequest(http.MethodGet, "https://year-2026.app.toolbay.kapukapu.cn/assets/app-a1b2c3d4.js", nil)
	assetReq.Header.Set("Accept-Encoding", "gzip")
	assetRec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(assetRec, assetReq)
	if assetRec.Code != http.StatusOK {
		t.Fatalf("asset status = %d, want 200", assetRec.Code)
	}
	if assetRec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected pre-gzipped asset, got Content-Encoding=%q", assetRec.Header().Get("Content-Encoding"))
	}
	if assetRec.Header().Get("Content-Length") == "" {
		t.Fatalf("expected Content-Length on pre-gzipped static asset")
	}
	etag := assetRec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag on static asset")
	}

	weakReq := httptest.NewRequest(http.MethodGet, "https://year-2026.app.toolbay.kapukapu.cn/assets/app-a1b2c3d4.js", nil)
	weakReq.Header.Set("If-None-Match", "W/"+etag)
	weakRec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(weakRec, weakReq)
	if weakRec.Code != http.StatusNotModified {
		t.Fatalf("expected 304 on weak ETag match, got %d", weakRec.Code)
	}

	// 2. Simulate 200 concurrent WeChat visitors opening the page simultaneously.
	const concurrency = 200
	var (
		wg          sync.WaitGroup
		start       = make(chan struct{})
		mu          sync.Mutex
		totalWire   int64
		errCount    int
	)
	t0 := time.Now()
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			req := httptest.NewRequest(http.MethodGet, "https://year-2026.app.toolbay.kapukapu.cn/", nil)
			req.RemoteAddr = "127.0.0.1:40000"
			req.Header.Set("Accept-Encoding", "gzip")
			req.Header.Set("X-Forwarded-For", "198.51.100."+strconv.Itoa(1+(idx%250)))
			req.Header.Set("User-Agent", "MicroMessenger/8.0."+strconv.Itoa(idx))
			rec := httptest.NewRecorder()
			srv.Handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || rec.Header().Get("Content-Encoding") != "gzip" || rec.Header().Get("Content-Length") == "" {
				mu.Lock()
				errCount++
				mu.Unlock()
				return
			}
			gr, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
			if err != nil {
				mu.Lock()
				errCount++
				mu.Unlock()
				return
			}
			plain, err := io.ReadAll(gr)
			_ = gr.Close()
			if err != nil || !bytes.Contains(plain, []byte("__TOOLBAY_CTX__")) {
				mu.Lock()
				errCount++
				mu.Unlock()
				return
			}
			mu.Lock()
			totalWire += int64(rec.Body.Len())
			mu.Unlock()
		}(i)
	}
	close(start)
	wg.Wait()
	elapsed := time.Since(t0)

	if errCount != 0 {
		t.Fatalf("200-concurrent burst had %d failed responses", errCount)
	}
	if err := svc.FlushAnalytics(); err != nil {
		t.Fatalf("FlushAnalytics: %v", err)
	}
	stats, err := svc.GetToolAnalytics("year-2026", 7)
	if err != nil {
		t.Fatalf("GetToolAnalytics: %v", err)
	}
	if stats.Totals.Views != concurrency || stats.Totals.UV != concurrency {
		t.Fatalf("expected %d views & %d UV with pre-gzipped HTML cache, got views=%d uv=%d", concurrency, concurrency, stats.Totals.Views, stats.Totals.UV)
	}
	avgWire := totalWire / concurrency
	t.Logf("200 concurrent WeChat opens finished in %v (raw HTML %d B -> pre-gzipped wire %d B, JS %d B -> %d B)",
		elapsed, len(htmlDoc), avgWire, len(jsBundle), assetRec.Body.Len())

	// 3. Publishing v2 immediately invalidates the 5s public HTML cache via catalogVersion.
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:       "year-2026",
		Name:       "2026 年终总结 v2",
		Visibility: "public",
		HTMLBytes:  []byte(`<!doctype html><html><head><title>v2</title></head><body>updated-v2-marker</body></html>`),
		Activate:   true,
	}, actor); err != nil {
		t.Fatalf("publish v2: %v", err)
	}
	reqV2 := httptest.NewRequest(http.MethodGet, "https://year-2026.app.toolbay.kapukapu.cn/", nil)
	recV2 := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recV2, reqV2)
	if !strings.Contains(recV2.Body.String(), "updated-v2-marker") {
		t.Fatalf("expected immediate cache invalidation on v2 publish, got %s", recV2.Body.String())
	}
}

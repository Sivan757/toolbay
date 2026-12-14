package api

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestMinifyJSAndPrecompressedAssets(t *testing.T) {
	rawSDK, err := os.ReadFile("sdk.js")
	if err != nil {
		t.Fatalf("read sdk.js: %v", err)
	}
	rawSW, err := os.ReadFile("pwa_sw.js")
	if err != nil {
		t.Fatalf("read pwa_sw.js: %v", err)
	}

	t.Logf("sdk.js: %d -> %d bytes (%.1f%% saved), gzip=%d bytes",
		len(rawSDK), len(sdkJS), 100*float64(len(rawSDK)-len(sdkJS))/float64(len(rawSDK)), len(sdkJSGzip))
	t.Logf("pwa_sw.js: %d -> %d bytes (%.1f%% saved), gzip=%d bytes",
		len(rawSW), len(pwaSWJS), 100*float64(len(rawSW)-len(pwaSWJS))/float64(len(rawSW)), len(pwaSWJSGzip))

	// Lexical minification removes ~24% from sdk.js (bounded by ~8.5 KiB of embedded CSS/UI strings)
	// and >= 30% from pwa_sw.js; combined pre-gzip shrinks by >75%.
	if len(sdkJS) > int(float64(len(rawSDK))*0.78) {
		t.Fatalf("expected sdk.js to shrink >= 22%%: raw=%d minified=%d", len(rawSDK), len(sdkJS))
	}
	if len(pwaSWJS) > int(float64(len(rawSW))*0.72) {
		t.Fatalf("expected pwa_sw.js to shrink >= 28%%: raw=%d minified=%d", len(rawSW), len(pwaSWJS))
	}
	if len(sdkJSGzip) >= len(rawSDK)/3 || len(pwaSWJSGzip) >= len(rawSW)/2 {
		t.Fatalf("expected strong gzip compression: sdkGzip=%d swGzip=%d", len(sdkJSGzip), len(pwaSWJSGzip))
	}

	sdkStr := string(sdkJS)
	for _, tok := range []string{
		"global.ToolBay=ToolBay",
		"info:",
		"track:",
		"feedback:",
		"kv:",
		"table:",
		"auth:",
		"blobs:",
		"proxy:",
		"pwa:",
		"isStandalone:",
		"canInstall:",
		"promptInstall:",
		"onInstallable:",
		"isInstallingPrompt",
		"warmMicroAppPWAAssets",
		"credentials: 'same-origin'",
	} {
		if !strings.Contains(sdkStr, tok) {
			t.Fatalf("minified sdk.js missing %q", tok)
		}
	}
	if strings.Contains(sdkStr, "msg.textContent") {
		t.Fatal("minified sdk.js still contains stale msg.textContent typo")
	}

	swStr := string(pwaSWJS)
	for _, tok := range []string{
		"self.addEventListener('install'",
		"self.addEventListener('activate'",
		"self.addEventListener('fetch'",
		"CACHE_PREFIX",
		"OFFLINE_HTML",
	} {
		if !strings.Contains(swStr, tok) {
			t.Fatalf("minified pwa_sw.js missing %q", tok)
		}
	}

	// Verify lexical edge cases: template literals, regexes with //, strings with URLs, ++/-- ASI.
	edgeInput := []byte(`
		// top comment
		const url = "https://example.com/a//b"; /* block
		comment */
		const re = /^https?:\/\/[^/]+\/foo/i;
		const tmpl = ` + "`" + `hello ${name + /* inner */ "!" } world` + "`" + `;
		let a = 1;
		a++
		let b = a / 2;
		const c = a + +b;
	`)
	edgeMin := MinifyJS(edgeInput)
	edgeStr := string(edgeMin)
	if !strings.Contains(edgeStr, `"https://example.com/a//b"`) {
		t.Fatalf("corrupted URL string: %s", edgeStr)
	}
	if !strings.Contains(edgeStr, `/^https?:\/\/[^/]+\/foo/i`) {
		t.Fatalf("corrupted regex literal: %s", edgeStr)
	}
	if !strings.Contains(edgeStr, "`hello ${") {
		t.Fatalf("corrupted template literal: %s", edgeStr)
	}
	if !strings.Contains(edgeStr, "+ +") {
		t.Fatalf("collapsed unary plus spacing: %s", edgeStr)
	}

	if nodeBin, lookErr := exec.LookPath("node"); lookErr == nil {
		tmpDir := t.TempDir()
		sdkPath := filepath.Join(tmpDir, "sdk.min.js")
		swPath := filepath.Join(tmpDir, "sw.min.js")
		edgePath := filepath.Join(tmpDir, "edge.min.js")
		if err := os.WriteFile(sdkPath, sdkJS, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(swPath, pwaSWJS, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(edgePath, edgeMin, 0o600); err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{sdkPath, swPath, edgePath} {
			if out, err := exec.Command(nodeBin, "--check", p).CombinedOutput(); err != nil {
				t.Fatalf("node --check %s failed: %v\n%s", p, err, string(out))
			}
		}
	}

	// Verify pre-gzipped SDK serving & ETag 304 round-trip
	srv := NewSandboxServer(":0", nil, nil, "", "", nil)
	req := httptest.NewRequest(http.MethodGet, "/_sdk/toolbay.js?v="+sdkHash, nil)
	req.Header.Set("Accept-Encoding", "gzip, deflate")
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected Content-Encoding=gzip, got %q", rec.Header().Get("Content-Encoding"))
	}
	if !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("expected Vary Accept-Encoding, got %q", rec.Header().Get("Vary"))
	}
	gzReader, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	decoded, err := io.ReadAll(gzReader)
	_ = gzReader.Close()
	if err != nil || !bytes.Equal(decoded, sdkJS) {
		t.Fatalf("gunzipped body mismatch: err=%v len=%d want=%d", err, len(decoded), len(sdkJS))
	}

	req304 := httptest.NewRequest(http.MethodGet, "/_sdk/toolbay.js?v="+sdkHash, nil)
	req304.Header.Set("Accept-Encoding", "gzip")
	req304.Header.Set("If-None-Match", rec.Header().Get("ETag"))
	rec304 := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 for gzipped ETag, got %d", rec304.Code)
	}
}

func TestServePrecompressedStaticAndGzipMiddleware(t *testing.T) {
	fsys := fstest.MapFS{
		"assets/app.js":            {Data: []byte("console.log('plain');")},
		"assets/app.js.br":         {Data: []byte("fake-brotli-bytes")},
		"assets/app.js.gz":         {Data: gzipBytes([]byte("console.log('gz');"))},
		"sw.js":                    {Data: []byte("self.skipWaiting();")},
		"sw.js.gz":                 {Data: gzipBytes([]byte("self.skipWaiting();"))},
		"manifest.webmanifest":     {Data: []byte(`{"name":"ToolBay"}`)},
		"manifest.webmanifest.gz":  {Data: gzipBytes([]byte(`{"name":"ToolBay"}`))},
		"other.txt":                {Data: []byte("not-precompressed")},
	}

	// Prefer br over gzip when both accepted
	reqBR := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
	reqBR.Header.Set("Accept-Encoding", "gzip, deflate, br")
	recBR := httptest.NewRecorder()
	if !ServePrecompressedStatic(fsys, "/assets/app.js", recBR, reqBR) {
		t.Fatal("expected ServePrecompressedStatic to handle /assets/app.js")
	}
	if recBR.Header().Get("Content-Encoding") != "br" || recBR.Body.String() != "fake-brotli-bytes" {
		t.Fatalf("expected brotli response, got enc=%q body=%q", recBR.Header().Get("Content-Encoding"), recBR.Body.String())
	}
	if cc := recBR.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Fatalf("unexpected Cache-Control: %q", cc)
	}

	// sw.js gets Service-Worker-Allowed + no-store + gzip fallback
	reqSW := httptest.NewRequest(http.MethodGet, "/sw.js", nil)
	reqSW.Header.Set("Accept-Encoding", "gzip")
	recSW := httptest.NewRecorder()
	if !ServePrecompressedStatic(fsys, "/sw.js", recSW, reqSW) {
		t.Fatal("expected ServePrecompressedStatic to handle /sw.js")
	}
	if recSW.Header().Get("Service-Worker-Allowed") != "/" || recSW.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("unexpected sw.js headers: %+v", recSW.Header())
	}

	// Non-eligible path returns false
	reqOther := httptest.NewRequest(http.MethodGet, "/other.txt", nil)
	reqOther.Header.Set("Accept-Encoding", "gzip, br")
	if ServePrecompressedStatic(fsys, "/other.txt", httptest.NewRecorder(), reqOther) {
		t.Fatal("expected non-eligible path to return false")
	}

	// GzipMiddleware compresses >=512B JSON, skips <512B, skips /downloads/, skips SSE
	largePayload := strings.Repeat(`{"k":"value"},`, 80)
	h := GzipMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/large":
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = w.Write([]byte("[" + largePayload + "{}]"))
		case "/small":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/downloads/toolbay-cli.tgz":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("[" + largePayload + "{}]"))
		case "/sse":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: " + largePayload + "\n\n"))
		}
	}))

	reqLarge := httptest.NewRequest(http.MethodGet, "/large", nil)
	reqLarge.Header.Set("Accept-Encoding", "gzip")
	recLarge := httptest.NewRecorder()
	h.ServeHTTP(recLarge, reqLarge)
	if recLarge.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected gzip on /large, got %q", recLarge.Header().Get("Content-Encoding"))
	}

	reqSmall := httptest.NewRequest(http.MethodGet, "/small", nil)
	reqSmall.Header.Set("Accept-Encoding", "gzip")
	recSmall := httptest.NewRecorder()
	h.ServeHTTP(recSmall, reqSmall)
	if recSmall.Header().Get("Content-Encoding") != "" {
		t.Fatalf("expected small payload uncompressed, got %q", recSmall.Header().Get("Content-Encoding"))
	}

	reqDL := httptest.NewRequest(http.MethodGet, "/downloads/toolbay-cli.tgz", nil)
	reqDL.Header.Set("Accept-Encoding", "gzip")
	recDL := httptest.NewRecorder()
	h.ServeHTTP(recDL, reqDL)
	if recDL.Header().Get("Content-Encoding") != "" {
		t.Fatalf("expected /downloads/ uncompressed, got %q", recDL.Header().Get("Content-Encoding"))
	}

	reqSSE := httptest.NewRequest(http.MethodGet, "/sse", nil)
	reqSSE.Header.Set("Accept-Encoding", "gzip")
	recSSE := httptest.NewRecorder()
	h.ServeHTTP(recSSE, reqSSE)
	if recSSE.Header().Get("Content-Encoding") != "" {
		t.Fatalf("expected SSE uncompressed, got %q", recSSE.Header().Get("Content-Encoding"))
	}
}

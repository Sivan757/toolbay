package api

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/service"
)

func TestSandboxCrossOriginIsolationWasmAndCacheHeaders(t *testing.T) {
	svc, authProvider, _, mux, srv := makeAPITestEnv(t)

	reg, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "wasm-owner@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "WasmOwner",
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	_, _ = svc.EnsureUserProfile(&reg.User, "")

	doJSON := func(method, target, bearer string, body any) *httptest.ResponseRecorder {
		var rdr io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = bytes.NewReader(raw)
		}
		req := httptest.NewRequest(method, target, rdr)
		req.Header.Set("Content-Type", "application/json")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	// Publish a bundle containing HTML, .wasm, Vite-hashed asset, and unhashed assets.
	bundleZIP := makeTestZip(t, map[string]string{
		"index.html":            `<!doctype html><html><head><title>Wasm App</title></head><body><h1>Wasm</h1></body></html>`,
		"engine.wasm":           "\x00asm\x01\x00\x00\x00",
		"assets/index-D9xA1b2c.js": `console.log("hashed");`,
		"assets/worker-A1b2C3d4.js": `console.log("worker");`,
		"assets/my-settings.js": `console.log("unhashed");`,
		"assets/logo.png":       "\x89PNG\r\n\x1a\n",
	})

	// 1. Multipart publish with cross_origin_isolated omitted (defaults to false).
	publishMultipart := func(slug string, extra map[string]string) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		_ = mw.WriteField("slug", slug)
		_ = mw.WriteField("name", slug)
		_ = mw.WriteField("visibility", "public")
		for k, v := range extra {
			_ = mw.WriteField(k, v)
		}
		fw, err := mw.CreateFormFile("file", slug+".zip")
		if err != nil {
			t.Fatalf("create form file: %v", err)
		}
		_, _ = fw.Write(bundleZIP)
		_ = mw.Close()

		req := httptest.NewRequest(http.MethodPost, "/api/toolbay/tools/publish", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+reg.Token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	recPubDefault := publishMultipart("wasm-default", nil)
	if recPubDefault.Code != http.StatusCreated {
		t.Fatalf("publish wasm-default: %d %s", recPubDefault.Code, recPubDefault.Body.String())
	}
	var pubDefaultResp struct {
		Tool map[string]any `json:"tool"`
	}
	_ = json.Unmarshal(recPubDefault.Body.Bytes(), &pubDefaultResp)
	if pubDefaultResp.Tool["cross_origin_isolated"] != false {
		t.Fatalf("expected cross_origin_isolated=false by default, got %v", pubDefaultResp.Tool["cross_origin_isolated"])
	}
	if _, hasThumbVer := pubDefaultResp.Tool["thumbnail_version"]; hasThumbVer {
		t.Fatalf("expected thumbnail_version omitted when has_current_thumbnail=false, got %+v", pubDefaultResp.Tool)
	}

	getSandbox := func(slug, assetPath, ifNoneMatch string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "https://"+slug+".app.toolbay.kapukapu.cn"+assetPath, nil)
		if ifNoneMatch != "" {
			req.Header.Set("If-None-Match", ifNoneMatch)
		}
		rec := httptest.NewRecorder()
		srv.Handler.ServeHTTP(rec, req)
		return rec
	}

	// Default tool: NO COOP/COEP headers on HTML or static assets; HTML no-store.
	htmlDefault := getSandbox("wasm-default", "/", "")
	if htmlDefault.Code != http.StatusOK {
		t.Fatalf("wasm-default HTML: %d", htmlDefault.Code)
	}
	if htmlDefault.Header().Get("Cross-Origin-Opener-Policy") != "" || htmlDefault.Header().Get("Cross-Origin-Embedder-Policy") != "" {
		t.Fatalf("expected no COOP/COEP when cross_origin_isolated=false, got COOP=%q COEP=%q",
			htmlDefault.Header().Get("Cross-Origin-Opener-Policy"), htmlDefault.Header().Get("Cross-Origin-Embedder-Policy"))
	}
	if got := htmlDefault.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("HTML Cache-Control = %q, want no-store", got)
	}

	// .wasm MIME & longer Cache-Control
	wasmDefault := getSandbox("wasm-default", "/engine.wasm", "")
	if wasmDefault.Code != http.StatusOK {
		t.Fatalf("wasm-default engine.wasm: %d", wasmDefault.Code)
	}
	if got := wasmDefault.Header().Get("Content-Type"); got != "application/wasm" {
		t.Fatalf(".wasm Content-Type = %q, want application/wasm", got)
	}
	if got := wasmDefault.Header().Get("Cache-Control"); got != "public, max-age=86400, stale-while-revalidate=604800" {
		t.Fatalf(".wasm Cache-Control = %q", got)
	}
	if wasmDefault.Header().Get("Cross-Origin-Opener-Policy") != "" || wasmDefault.Header().Get("Cross-Origin-Embedder-Policy") != "" {
		t.Fatalf("expected no COOP/COEP on default .wasm")
	}

	// Content-hashed assets/* gets longer Cache-Control; unhashed assets keep max-age=300; pinned /v/1/ stays immutable.
	hashedRes := getSandbox("wasm-default", "/assets/index-D9xA1b2c.js", "")
	if got := hashedRes.Header().Get("Cache-Control"); got != "public, max-age=86400, stale-while-revalidate=604800" {
		t.Fatalf("hashed asset Cache-Control = %q", got)
	}
	unhashedJS := getSandbox("wasm-default", "/assets/my-settings.js", "")
	if got := unhashedJS.Header().Get("Cache-Control"); got != "public, max-age=300" {
		t.Fatalf("unhashed kebab-case asset Cache-Control = %q, want public, max-age=300", got)
	}
	unhashedPNG := getSandbox("wasm-default", "/assets/logo.png", "")
	if got := unhashedPNG.Header().Get("Cache-Control"); got != "public, max-age=300" {
		t.Fatalf("unhashed logo.png Cache-Control = %q, want public, max-age=300", got)
	}
	pinnedRes := getSandbox("wasm-default", "/v/1/assets/logo.png", "")
	if got := pinnedRes.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("pinned asset Cache-Control = %q, want immutable", got)
	}

	// 2. Multipart publish with cross_origin_isolated=true.
	recPubISO := publishMultipart("wasm-iso", map[string]string{"cross_origin_isolated": "true"})
	if recPubISO.Code != http.StatusCreated {
		t.Fatalf("publish wasm-iso: %d %s", recPubISO.Code, recPubISO.Body.String())
	}

	htmlISO := getSandbox("wasm-iso", "/", "")
	if htmlISO.Code != http.StatusOK {
		t.Fatalf("wasm-iso HTML: %d", htmlISO.Code)
	}
	if got := htmlISO.Header().Get("Cross-Origin-Opener-Policy"); got != "same-origin" {
		t.Fatalf("wasm-iso HTML COOP = %q, want same-origin", got)
	}
	if got := htmlISO.Header().Get("Cross-Origin-Embedder-Policy"); got != "require-corp" {
		t.Fatalf("wasm-iso HTML COEP = %q, want require-corp", got)
	}
	if got := htmlISO.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("wasm-iso HTML Cache-Control = %q, want no-store", got)
	}

	workerISO := getSandbox("wasm-iso", "/assets/worker-A1b2C3d4.js", "")
	if workerISO.Header().Get("Cross-Origin-Opener-Policy") != "same-origin" || workerISO.Header().Get("Cross-Origin-Embedder-Policy") != "require-corp" {
		t.Fatalf("expected COOP/COEP on isolated worker script")
	}
	if got := workerISO.Header().Get("Cache-Control"); got != "public, max-age=86400, stale-while-revalidate=604800" {
		t.Fatalf("worker Cache-Control = %q", got)
	}

	// 304 Not Modified preserves COOP/COEP headers.
	worker304 := getSandbox("wasm-iso", "/assets/worker-A1b2C3d4.js", workerISO.Header().Get("ETag"))
	if worker304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 for worker ETag match, got %d", worker304.Code)
	}
	if worker304.Header().Get("Cross-Origin-Opener-Policy") != "same-origin" || worker304.Header().Get("Cross-Origin-Embedder-Policy") != "require-corp" {
		t.Fatalf("expected COOP/COEP preserved on 304 response")
	}

	// 3. Offline page does not emit COOP/COEP.
	if _, err := svc.SetLifecycle("wasm-iso", service.SetLifecycleInput{Status: service.LifecycleOffline}, &reg.User); err != nil {
		t.Fatalf("set offline: %v", err)
	}
	offlineRes := getSandbox("wasm-iso", "/", "")
	if offlineRes.Code != http.StatusGone {
		t.Fatalf("expected 410 offline, got %d", offlineRes.Code)
	}
	if offlineRes.Header().Get("Cross-Origin-Opener-Policy") != "" || offlineRes.Header().Get("Cross-Origin-Embedder-Policy") != "" {
		t.Fatalf("expected no COOP/COEP on offline interstitial")
	}

	// 4. JSON publish + PATCH toggle roundtrip + OpenAPI schema exposure.
	recJSONPub := doJSON(http.MethodPost, "/api/toolbay/tools/publish", reg.Token, map[string]any{
		"slug":                  "json-iso-app",
		"name":                  "JSON ISO",
		"visibility":            "public",
		"cross_origin_isolated": true,
		"html":                  "<!doctype html><html><body>ok</body></html>",
	})
	if recJSONPub.Code != http.StatusCreated {
		t.Fatalf("json publish: %d %s", recJSONPub.Code, recJSONPub.Body.String())
	}
	if got := getSandbox("json-iso-app", "/", "").Header().Get("Cross-Origin-Embedder-Policy"); got != "require-corp" {
		t.Fatalf("expected COEP require-corp after JSON publish, got %q", got)
	}

	recPatch := doJSON(http.MethodPatch, "/api/toolbay/tools/json-iso-app", reg.Token, map[string]any{
		"cross_origin_isolated": false,
	})
	if recPatch.Code != http.StatusOK {
		t.Fatalf("patch cross_origin_isolated=false: %d %s", recPatch.Code, recPatch.Body.String())
	}
	if got := getSandbox("json-iso-app", "/", "").Header().Get("Cross-Origin-Embedder-Policy"); got != "" {
		t.Fatalf("expected COEP cleared after PATCH false, got %q", got)
	}

	oaRec := doJSON(http.MethodGet, "/api/v2/openapi.json", "", nil)
	if oaRec.Code != http.StatusOK {
		t.Fatalf("openapi: %d", oaRec.Code)
	}
	if !bytes.Contains(oaRec.Body.Bytes(), []byte(`"cross_origin_isolated"`)) {
		t.Fatalf("expected cross_origin_isolated documented in /api/v2/openapi.json")
	}
}

func TestSandboxAllowMicrophoneHeader(t *testing.T) {
	_, authProvider, _, mux, srv := makeAPITestEnv(t)

	reg, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "mic-owner@example.com",
		Password:        "password123",
		PasswordConfirm: "password123",
		Name:            "MicOwner",
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	doJSON := func(method, target, bearer string, body any) *httptest.ResponseRecorder {
		var rdr io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = bytes.NewReader(raw)
		}
		req := httptest.NewRequest(method, target, rdr)
		req.Header.Set("Content-Type", "application/json")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	getSandbox := func(slug string, cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "https://"+slug+".app.toolbay.kapukapu.cn/", nil)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		srv.Handler.ServeHTTP(rec, req)
		return rec
	}

	// 1. Default publish keeps microphone=()
	recDef := doJSON(http.MethodPost, "/api/toolbay/tools/publish", reg.Token, map[string]any{
		"slug":       "mic-default",
		"name":       "Mic Default",
		"visibility": "public",
		"html":       "<!doctype html><html><body>ok</body></html>",
	})
	if recDef.Code != http.StatusCreated {
		t.Fatalf("publish mic-default: %d %s", recDef.Code, recDef.Body.String())
	}
	var pubDef struct {
		Tool map[string]any `json:"tool"`
	}
	_ = json.Unmarshal(recDef.Body.Bytes(), &pubDef)
	if pubDef.Tool["allow_microphone"] != false {
		t.Fatalf("expected allow_microphone=false by default, got %v", pubDef.Tool["allow_microphone"])
	}
	if got := getSandbox("mic-default", nil).Header().Get("Permissions-Policy"); got != "camera=(), microphone=(), geolocation=(), payment=(), usb=()" {
		t.Fatalf("default Permissions-Policy = %q", got)
	}

	// 2. Publish with allow_microphone=true and passcode -> locked gate denies microphone, unlocked allows microphone=(self)
	recMic := doJSON(http.MethodPost, "/api/toolbay/tools/publish", reg.Token, map[string]any{
		"slug":             "mic-enabled",
		"name":             "Mic Enabled",
		"visibility":       "private",
		"passcode":         "secret123",
		"allow_microphone": true,
		"html":             "<!doctype html><html><body>mic ok</body></html>",
	})
	if recMic.Code != http.StatusCreated {
		t.Fatalf("publish mic-enabled: %d %s", recMic.Code, recMic.Body.String())
	}
	locked := getSandbox("mic-enabled", nil)
	if got := locked.Header().Get("Permissions-Policy"); got != "camera=(), microphone=(), geolocation=(), payment=(), usb=()" {
		t.Fatalf("locked gate must deny microphone, got %q", got)
	}
	reqUnlock := httptest.NewRequest(http.MethodPost, "https://mic-enabled.app.toolbay.kapukapu.cn/_unlock", bytes.NewReader([]byte(`{"passcode":"secret123"}`)))
	reqUnlock.Header.Set("Content-Type", "application/json")
	recUnlock := httptest.NewRecorder()
	srv.Handler.ServeHTTP(recUnlock, reqUnlock)
	if recUnlock.Code != http.StatusOK {
		t.Fatalf("unlock: %d %s", recUnlock.Code, recUnlock.Body.String())
	}
	var passCookie *http.Cookie
	for _, c := range recUnlock.Result().Cookies() {
		if c.Name == "tb_pass_mic-enabled" {
			passCookie = c
		}
	}
	if passCookie == nil {
		t.Fatalf("missing passcode cookie after unlock")
	}
	unlocked := getSandbox("mic-enabled", passCookie)
	if got := unlocked.Header().Get("Permissions-Policy"); got != "camera=(), microphone=(self), geolocation=(), payment=(), usb=()" {
		t.Fatalf("unlocked Permissions-Policy = %q, want microphone=(self)", got)
	}

	// 3. PATCH allow_microphone=false restores microphone=()
	recPatch := doJSON(http.MethodPatch, "/api/toolbay/tools/mic-enabled", reg.Token, map[string]any{
		"allow_microphone": false,
	})
	if recPatch.Code != http.StatusOK {
		t.Fatalf("patch allow_microphone=false: %d %s", recPatch.Code, recPatch.Body.String())
	}
	if got := getSandbox("mic-enabled", passCookie).Header().Get("Permissions-Policy"); got != "camera=(), microphone=(), geolocation=(), payment=(), usb=()" {
		t.Fatalf("patched Permissions-Policy = %q, want microphone=()", got)
	}

	// 4. OpenAPI documents allow_microphone
	oaRec := doJSON(http.MethodGet, "/api/v2/openapi.json", "", nil)
	if !bytes.Contains(oaRec.Body.Bytes(), []byte(`"allow_microphone"`)) {
		t.Fatalf("expected allow_microphone documented in /api/v2/openapi.json")
	}
}

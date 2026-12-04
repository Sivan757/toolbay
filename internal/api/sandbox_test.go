package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Sivan757/toolbay/internal/config"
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
	srv := NewSandboxServer(":0", nil, token.NewSigner("0123456789abcdef0123456789abcdef"), "app.toolbay.kapukapu.cn")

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

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/skills"
)

func TestSkillReferenceAndManifestEndpoints(t *testing.T) {
	mux, _, _ := setupManagementTestMux(t, false)

	// Entry SKILL.md rewrites links to request origin
	reqEntry := httptest.NewRequest(http.MethodGet, "https://custom.toolbay.test/skills/toolbay/SKILL.md", nil)
	recEntry := httptest.NewRecorder()
	mux.ServeHTTP(recEntry, reqEntry)
	if recEntry.Code != http.StatusOK {
		t.Fatalf("expected 200 for SKILL.md, got %d: %s", recEntry.Code, recEntry.Body.String())
	}
	if ct := recEntry.Header().Get("Content-Type"); !strings.Contains(ct, "text/markdown") {
		t.Fatalf("expected markdown content-type, got %q", ct)
	}
	if !strings.Contains(recEntry.Body.String(), "https://custom.toolbay.test/skills/toolbay/references/api-mcp-webhooks.md") {
		t.Fatalf("expected origin-rewritten reference URL in SKILL.md")
	}

	// Reference with and without .md suffix
	for _, tc := range []struct {
		path       string
		wantOrigin bool
	}{
		{"/skills/toolbay/references/install-and-auth.md", true},
		{"/skills/toolbay/references/sdk-and-app.md", false},
		{"/skills/toolbay/references/api-mcp-webhooks", false},
		{"/skills/toolbay/references/functions.md", false},
	} {
		req := httptest.NewRequest(http.MethodGet, "https://custom.toolbay.test"+tc.path, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d: %s", tc.path, rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/markdown") {
			t.Fatalf("expected markdown content-type for %s, got %q", tc.path, ct)
		}
		if tc.wantOrigin && !strings.Contains(rec.Body.String(), "https://custom.toolbay.test") {
			t.Fatalf("expected rewritten origin in %s", tc.path)
		}
	}

	// Unknown reference -> 404
	reqMiss := httptest.NewRequest(http.MethodGet, "https://custom.toolbay.test/skills/toolbay/references/does-not-exist.md", nil)
	recMiss := httptest.NewRecorder()
	mux.ServeHTTP(recMiss, reqMiss)
	if recMiss.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown reference, got %d", recMiss.Code)
	}

	// Legacy singular /skill/toolbay/* aliases removed in v2.0 -> 404
	for _, legacy := range []string{"/skill/toolbay/SKILL.md", "/skill/toolbay/manifest.json", "/skill/toolbay/references/sdk-and-app.md"} {
		reqLegacy := httptest.NewRequest(http.MethodGet, "https://custom.toolbay.test"+legacy, nil)
		recLegacy := httptest.NewRecorder()
		mux.ServeHTTP(recLegacy, reqLegacy)
		if recLegacy.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for removed legacy alias %s, got %d", legacy, recLegacy.Code)
		}
	}

	// Manifest JSON
	reqMan := httptest.NewRequest(http.MethodGet, "https://custom.toolbay.test/skills/toolbay/manifest.json", nil)
	recMan := httptest.NewRecorder()
	mux.ServeHTTP(recMan, reqMan)
	if recMan.Code != http.StatusOK {
		t.Fatalf("expected 200 for manifest.json, got %d: %s", recMan.Code, recMan.Body.String())
	}
	var manifest skills.ManifestDTO
	if err := json.Unmarshal(recMan.Body.Bytes(), &manifest); err != nil {
		t.Fatalf("decode manifest.json: %v", err)
	}
	if !manifest.Bootstrap || manifest.Version != config.AppVersion || len(manifest.Topics) != 6 {
		t.Fatalf("unexpected manifest payload: %+v", manifest)
	}
	if manifest.EntryURL != "https://custom.toolbay.test/skills/toolbay/SKILL.md" {
		t.Fatalf("unexpected entry_url: %q", manifest.EntryURL)
	}
}

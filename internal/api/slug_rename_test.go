package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/Sivan757/toolbay/internal/token"
)

func TestRenameToolSlugPreservesAllChildDataUpdatesTokensAndRedirects301(t *testing.T) {
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	cfg := &config.Config{
		DataDir:       dir,
		AdminEmail:    "admin@toolbay.local",
		AdminPassword: "test-password-123",
		Secret:        "0123456789abcdef0123456789abcdef",
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}
	casStore, err := cas.New(filepath.Join(dir, "cas"))
	if err != nil {
		t.Fatalf("cas: %v", err)
	}
	svc := service.NewWithOptions(app, casStore, service.OptionsFromConfig(cfg, URLResolver{}))
	authProvider := auth.NewProvider(app, "")
	signer := token.NewSigner(cfg.Secret)
	authProvider.SetSessionSigner(signer)

	r, _ := apis.NewRouter(app)
	RegisterManagementRoutes(r, svc, authProvider, signer, cfg)
	mgmtMux, _ := r.BuildMux()
	sandboxMux := NewSandboxServer(":0", svc, signer, "", "", nil).Handler

	owner, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email:           "rename-owner@example.com",
		Password:        "dltwupq152",
		PasswordConfirm: "dltwupq152",
		Name:            "RenameOwner",
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	// 1. Publish v1 & v2 and populate KV, table rows, feedback, analytics, and a slug-scoped API token.
	for i := 1; i <= 2; i++ {
		pub := doJSONReq(t, mgmtMux, http.MethodPost, "/api/toolbay/tools/publish", owner.Token, map[string]any{
			"slug":       "old-slug",
			"name":       "Old Slug App",
			"visibility": "public",
			"html":       "<html><body>hello renamed app</body></html>",
		})
		if pub.Code != http.StatusCreated {
			t.Fatalf("publish v%d: %d %s", i, pub.Code, pub.Body.String())
		}
	}
	if _, err := svc.SetKV("old-slug", "theme", map[string]any{"color": "cobalt"}, owner.User.ID); err != nil {
		t.Fatalf("SetKV: %v", err)
	}
	if _, err := svc.AddRow("old-slug", "orders", map[string]any{"item": "ramen"}, owner.User.ID); err != nil {
		t.Fatalf("AddRow: %v", err)
	}
	if _, err := svc.CreateFeedback("old-slug", service.CreateFeedbackInput{Kind: "praise", Content: "great", Rating: 5}); err != nil {
		t.Fatalf("CreateFeedback: %v", err)
	}
	svc.RecordPageViewAsync("old-slug", 2, "visitor_hash_1")
	if err := svc.FlushAnalytics(); err != nil {
		t.Fatalf("FlushAnalytics: %v", err)
	}
	scopedTok, err := svc.CreateAPITokenWithOptions("ci-scoped", []string{"read", "data:read"}, []string{"old-slug"}, &owner.User)
	if err != nil {
		t.Fatalf("CreateAPITokenWithOptions: %v", err)
	}

	// 2. Rename old-slug -> new-slug via POST /api/toolbay/tools/{slug}/rename.
	renameRec := doJSONReq(t, mgmtMux, http.MethodPost, "/api/toolbay/tools/old-slug/rename", owner.Token, map[string]any{
		"new_slug": "new-slug",
	})
	if renameRec.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", renameRec.Code, renameRec.Body.String())
	}

	// 3. Verify 100% of versions, KV, rows, feedback, and analytics survived under new-slug.
	vers, err := svc.ListVersions("new-slug", &owner.User)
	if err != nil || len(vers) != 2 {
		t.Fatalf("expected 2 versions under new-slug, got %d err=%v", len(vers), err)
	}
	kv, err := svc.GetKV("new-slug", "theme")
	if err != nil || kv == nil {
		t.Fatalf("expected KV preserved under new-slug: %v", err)
	}
	rows, err := svc.ListRows("new-slug", "orders", 50)
	if err != nil || len(rows) != 1 {
		t.Fatalf("expected 1 row preserved under new-slug, got %d err=%v", len(rows), err)
	}
	fbs, _, err := svc.ListFeedback("new-slug", 0, "")
	if err != nil || len(fbs) != 1 {
		t.Fatalf("expected 1 feedback preserved under new-slug, got %d err=%v", len(fbs), err)
	}
	ana, err := svc.GetToolAnalytics("new-slug", 7)
	if err != nil || ana.Totals.Views < 1 {
		t.Fatalf("expected analytics preserved under new-slug: %+v err=%v", ana, err)
	}

	// 4. Scoped token issued for old-slug now resolves to new-slug automatically via allowed_tool_ids.
	validated, err := svc.ValidateAPIToken(scopedTok.RawToken)
	if err != nil || !validated.AllowsSlug("new-slug") || validated.AllowsSlug("old-slug") {
		t.Fatalf("expected scoped token to follow rename to new-slug: actor=%+v err=%v", validated, err)
	}

	// 5. Old sandbox URLs return 301 Moved Permanently preserving subpath and query string.
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:6081/t/old-slug/sub?foo=bar", nil)
	w := httptest.NewRecorder()
	sandboxMux.ServeHTTP(w, req)
	if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/t/new-slug/sub?foo=bar" {
		t.Fatalf("expected 301 to /t/new-slug/sub?foo=bar, got %d Location=%q", w.Code, w.Header().Get("Location"))
	}

	// 6. Second rename (new-slug -> final-slug) makes old-slug redirect directly in 1 hop to final-slug!
	rename2 := doJSONReq(t, mgmtMux, http.MethodPost, "/api/toolbay/tools/new-slug/rename", owner.Token, map[string]any{
		"new_slug": "final-slug",
	})
	if rename2.Code != http.StatusOK {
		t.Fatalf("rename2: %d %s", rename2.Code, rename2.Body.String())
	}
	req2 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:6081/t/old-slug/", nil)
	w2 := httptest.NewRecorder()
	sandboxMux.ServeHTTP(w2, req2)
	if w2.Code != http.StatusMovedPermanently || w2.Header().Get("Location") != "/t/final-slug/" {
		t.Fatalf("expected single-hop 301 from old-slug to /t/final-slug/, got %d Location=%q", w2.Code, w2.Header().Get("Location"))
	}
}

package seed

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/pocketbase/pocketbase"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/service"
)

func TestEnsureDemosSeedsCleanOfficialMicroApps(t *testing.T) {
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

	if err := EnsureDemos(svc); err != nil {
		t.Fatalf("EnsureDemos first run: %v", err)
	}
	// Second run must be idempotent
	if err := EnsureDemos(svc); err != nil {
		t.Fatalf("EnsureDemos second run: %v", err)
	}

	admin := &auth.Actor{ID: "superuser:1", Role: "admin", IsAdmin: true}
	expectedTools := []struct {
		slug       string
		visibility string
	}{
		{slug: "home", visibility: "public"},
		{slug: "task-board", visibility: "public"},
		{slug: "terms", visibility: "private"},
		{slug: "privacy", visibility: "private"},
	}

	for _, tc := range expectedTools {
		dto, err := svc.GetTool(tc.slug, admin)
		if err != nil {
			t.Fatalf("GetTool(%s): %v", tc.slug, err)
		}
		if dto.ExternalURLCount != 0 {
			t.Fatalf("expected 0 external URLs on %s, got %d: %v", tc.slug, dto.ExternalURLCount, dto.ExternalURLs)
		}
		if dto.SecurityWarningCount != 0 {
			t.Fatalf("expected 0 security warnings on %s, got %d: %+v", tc.slug, dto.SecurityWarningCount, dto.SecurityWarnings)
		}
		if !dto.StrictCSP || dto.AllowExternalCDN {
			t.Fatalf("expected strict CSP & no CDN on %s, got strict=%v cdn=%v", tc.slug, dto.StrictCSP, dto.AllowExternalCDN)
		}
		if dto.Visibility != tc.visibility || dto.ActiveVersion != 1 {
			t.Fatalf("unexpected visibility/version on %s: vis=%s (want %s) ver=%d", tc.slug, dto.Visibility, tc.visibility, dto.ActiveVersion)
		}
	}

	if _, err := svc.GetKV("home", "showcase_stats"); err != nil {
		t.Fatalf("expected showcase_stats KV on home: %v", err)
	}
	guestRows, err := svc.ListRows("home", "guestbook", 20)
	if err != nil || len(guestRows) != 4 {
		t.Fatalf("expected 4 guestbook rows on home, got len=%d err=%v", len(guestRows), err)
	}

	if _, err := svc.GetKV("task-board", "board_meta"); err != nil {
		t.Fatalf("expected board_meta KV on task-board: %v", err)
	}
	taskRows, err := svc.ListRows("task-board", "tasks", 20)
	if err != nil || len(taskRows) != 5 {
		t.Fatalf("expected 5 task rows on task-board, got len=%d err=%v", len(taskRows), err)
	}

	listed, err := svc.ListTools(nil, "all")
	if err != nil || len(listed) != 2 {
		t.Fatalf("expected exactly 2 public tools listed, err=%v len=%d", err, len(listed))
	}
	if listed[0].Slug != "home" || !listed[0].Pinned {
		t.Fatalf("expected pinned home first in gallery, got %+v", listed[0])
	}
	if listed[1].Slug != "task-board" {
		t.Fatalf("expected task-board second in gallery, got %+v", listed[1])
	}

	forbiddenWord := []byte("窥视")
	for _, doc := range []struct {
		name string
		raw  []byte
	}{
		{name: "home.html", raw: homeHTML},
		{name: "terms.html", raw: termsHTML},
		{name: "privacy.html", raw: privacyHTML},
	} {
		if bytes.Contains(doc.raw, forbiddenWord) {
			t.Fatalf("%s must not contain forbidden wording %q", doc.name, string(forbiddenWord))
		}
	}
}

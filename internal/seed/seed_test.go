package seed

import (
	"path/filepath"
	"testing"

	"github.com/pocketbase/pocketbase"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/service"
)

func TestEnsureDemosSeedsCleanOfficialShowcaseAndTaskBoard(t *testing.T) {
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
	for _, slug := range []string{"toolbay-home", "task-board"} {
		dto, err := svc.GetTool(slug, admin)
		if err != nil {
			t.Fatalf("GetTool(%s): %v", slug, err)
		}
		if dto.ExternalURLCount != 0 {
			t.Fatalf("expected 0 external URLs on %s, got %d: %v", slug, dto.ExternalURLCount, dto.ExternalURLs)
		}
		if dto.SecurityWarningCount != 0 {
			t.Fatalf("expected 0 security warnings on %s, got %d: %+v", slug, dto.SecurityWarningCount, dto.SecurityWarnings)
		}
		if !dto.StrictCSP || dto.AllowExternalCDN {
			t.Fatalf("expected strict CSP & no CDN on %s, got strict=%v cdn=%v", slug, dto.StrictCSP, dto.AllowExternalCDN)
		}
		if dto.Visibility != "public" || dto.ActiveVersion != 1 {
			t.Fatalf("unexpected visibility/version on %s: vis=%s ver=%d", slug, dto.Visibility, dto.ActiveVersion)
		}
	}

	if _, err := svc.GetKV("toolbay-home", "showcase_stats"); err != nil {
		t.Fatalf("expected showcase_stats KV on toolbay-home: %v", err)
	}
	guestRows, err := svc.ListRows("toolbay-home", "guestbook", 20)
	if err != nil || len(guestRows) != 4 {
		t.Fatalf("expected 4 guestbook rows on toolbay-home, got len=%d err=%v", len(guestRows), err)
	}

	if _, err := svc.GetKV("task-board", "board_meta"); err != nil {
		t.Fatalf("expected board_meta KV on task-board: %v", err)
	}
	taskRows, err := svc.ListRows("task-board", "tasks", 20)
	if err != nil || len(taskRows) != 5 {
		t.Fatalf("expected 5 task rows on task-board, got len=%d err=%v", len(taskRows), err)
	}

	listed, err := svc.ListTools(nil, "all")
	if err != nil || len(listed) < 2 {
		t.Fatalf("expected public tools listed, err=%v len=%d", err, len(listed))
	}
	if listed[0].Slug != "toolbay-home" || !listed[0].Pinned {
		t.Fatalf("expected pinned toolbay-home first in gallery, got %+v", listed[0])
	}
}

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
		{slug: "lab", visibility: "public"},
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

	// home must be pinned & pure showcase (0 KV entries and 0 tables)
	homeDTO, err := svc.GetTool("home", admin)
	if err != nil {
		t.Fatalf("GetTool(home): %v", err)
	}
	if !homeDTO.Pinned {
		t.Fatalf("expected home to be pinned")
	}
	homeKV, err := svc.ListKV("home")
	if err != nil || len(homeKV) != 0 {
		t.Fatalf("expected 0 KV entries on pure showcase home, got len=%d err=%v", len(homeKV), err)
	}
	homeTables, err := svc.ListTables("home")
	if err != nil || len(homeTables) != 0 {
		t.Fatalf("expected 0 tables on pure showcase home, got len=%d err=%v", len(homeTables), err)
	}

	// lab must have lab_config KV and 5 starter rows in tasks table
	if _, err := svc.GetKV("lab", "lab_config"); err != nil {
		t.Fatalf("expected lab_config KV on lab: %v", err)
	}
	taskRows, err := svc.ListRows("lab", "tasks", 20)
	if err != nil || len(taskRows) != 5 {
		t.Fatalf("expected 5 task rows on lab, got len=%d err=%v", len(taskRows), err)
	}

	listed, err := svc.ListTools(nil, "all")
	if err != nil || len(listed) != 2 {
		t.Fatalf("expected exactly 2 public tools listed, err=%v len=%d", err, len(listed))
	}
	if listed[0].Slug != "home" || !listed[0].Pinned {
		t.Fatalf("expected pinned home first in gallery, got %+v", listed[0])
	}
	if listed[1].Slug != "lab" {
		t.Fatalf("expected lab second in gallery, got %+v", listed[1])
	}

	if bytes.Contains(labHTML, []byte("http://")) || bytes.Contains(labHTML, []byte("https://")) {
		t.Fatalf("lab.html must not contain literal http:// or https:// URLs")
	}
	for _, marker := range []string{
		"sdk.auth.getUser",
		"sdk.auth.login",
		"sdk.auth.logout",
		"sdk.auth.onChange",
		"topbarLoginBtn",
		"topbarLogoutBtn",
		"filterMineBtn",
	} {
		if !bytes.Contains(labHTML, []byte(marker)) {
			t.Fatalf("lab.html missing required auth integration marker %q", marker)
		}
	}

	forbiddenWord := []byte("窥视")
	for _, doc := range []struct {
		name string
		raw  []byte
	}{
		{name: "home.html", raw: homeHTML},
		{name: "lab.html", raw: labHTML},
		{name: "terms.html", raw: termsHTML},
		{name: "privacy.html", raw: privacyHTML},
	} {
		if bytes.Contains(doc.raw, forbiddenWord) {
			t.Fatalf("%s must not contain forbidden wording %q", doc.name, string(forbiddenWord))
		}
	}
}

func TestHomeDemoNoDeadExampleLinks(t *testing.T) {
	// Hero mockup must never display or copy non-existent *.app.<domain> demo subdomains.
	deadPatterns := []string{
		"lunch.app.",
		"copilot.app.",
		"bot.app.",
		`id="mock-copy"`,
		`!/:\d+$/.test(`,
	}
	for _, pat := range deadPatterns {
		if bytes.Contains(homeHTML, []byte(pat)) {
			t.Fatalf("home.html must not contain dead/broken link pattern %q", pat)
		}
	}

	// Hero preview bar must expose a real live link to lab alongside all other lab anchors.
	requiredAnchors := []string{
		`id="mock-lab"`,
		`id="hero-lab"`,
		`id="cases-lab"`,
		`id="ft-lab"`,
		`'/apps/lab'`,
	}
	for _, req := range requiredAnchors {
		if !bytes.Contains(homeHTML, []byte(req)) {
			t.Fatalf("home.html missing required live link marker %q", req)
		}
	}
}

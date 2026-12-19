package service

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/schema"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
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
	return New(app, casStore)
}

func TestStrictCSPLockPasscodeAndSecurityWarnings(t *testing.T) {
	svc := newTestService(t)
	user := &auth.Actor{ID: "u1", Email: "u1@example.com", Name: "User1", Role: "user", IsAdmin: false}
	admin := &auth.Actor{ID: "a1", Email: "admin@example.com", Name: "Admin", Role: "admin", IsAdmin: true}

	falseVal := false
	pass := "1234"
	tool, ver, err := svc.Publish(PublishInput{
		Slug:       "secure-demo",
		Name:       "Secure Demo",
		Visibility: "public",
		StrictCSP:  &falseVal,
		Passcode:   &pass,
		HTMLBytes:  []byte(`<html><body><input type="password"><script>eval("1")</script></body></html>`),
		Activate:   true,
	}, user)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if !tool.StrictCSP {
		t.Fatal("expected non-admin publish to force strict_csp=true")
	}
	if !tool.HasPasscode {
		t.Fatal("expected has_passcode=true")
	}
	if tool.SecurityWarningCount != 2 || len(ver.SecurityWarnings) != 2 {
		t.Fatalf("expected 2 security warnings, got tool=%d ver=%d", tool.SecurityWarningCount, len(ver.SecurityWarnings))
	}

	// Non-admin cannot disable strict_csp via UpdateTool
	if _, err := svc.UpdateTool("secure-demo", UpdateToolInput{StrictCSP: &falseVal}, user); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden when non-admin disables strict_csp, got %v", err)
	}

	// Admin can disable strict_csp
	updated, err := svc.UpdateTool("secure-demo", UpdateToolInput{StrictCSP: &falseVal}, admin)
	if err != nil {
		t.Fatalf("admin update strict_csp: %v", err)
	}
	if updated.StrictCSP {
		t.Fatal("expected admin to disable strict_csp")
	}

	// Invalid passcode length rejected
	shortPass := "123"
	if _, err := svc.UpdateTool("secure-demo", UpdateToolInput{Passcode: &shortPass}, user); err == nil {
		t.Fatal("expected short passcode to be rejected")
	}

	// Empty passcode clears passcode
	emptyPass := ""
	cleared, err := svc.UpdateTool("secure-demo", UpdateToolInput{Passcode: &emptyPass}, user)
	if err != nil {
		t.Fatalf("clear passcode: %v", err)
	}
	if cleared.HasPasscode {
		t.Fatal("expected has_passcode=false after clearing")
	}
}

func TestAnalyticsFeedbackOverviewAndDeleteCascade(t *testing.T) {
	svc := newTestService(t)
	user := &auth.Actor{ID: "u1", Email: "u1@example.com", Name: "User1", Role: "user", IsAdmin: false}
	other := &auth.Actor{ID: "u2", Email: "u2@example.com", Name: "User2", Role: "user", IsAdmin: false}

	if _, _, err := svc.Publish(PublishInput{
		Slug:       "analytics-demo",
		Name:       "统计测试",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body><h1>Hi</h1></body></html>`),
		Activate:   true,
	}, user); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "other-demo",
		Name:       "他人工具",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body><h1>Other</h1></body></html>`),
		Activate:   true,
	}, other); err != nil {
		t.Fatalf("publish other: %v", err)
	}

	svc.RecordPageViewAsync("analytics-demo", 1, "vh1")
	svc.RecordPageViewAsync("analytics-demo", 1, "vh1")
	svc.RecordPageViewAsync("analytics-demo", 1, "vh2")
	svc.RecordEventAsync("analytics-demo", 1, "data_write")
	svc.RecordEventAsync("analytics-demo", 1, "btn_click")

	// Wait briefly for async goroutines to drain
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		res, err := svc.GetToolAnalytics("analytics-demo", 7)
		if err == nil && res.Totals.Views == 3 && res.Totals.UV == 2 && res.Totals.DataWrites == 1 && res.Totals.CustomEvents == 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	fb1, err := svc.CreateFeedback("analytics-demo", CreateFeedbackInput{Kind: "bug", Rating: 3, Content: "Bug 1", Contact: "a@b.c", Version: 1})
	if err != nil {
		t.Fatalf("create feedback 1: %v", err)
	}
	fb2, err := svc.CreateFeedback("analytics-demo", CreateFeedbackInput{Kind: "praise", Rating: 5, Content: "Nice", Version: 1})
	if err != nil {
		t.Fatalf("create feedback 2: %v", err)
	}

	if _, err := svc.UpdateFeedbackStatus("analytics-demo", fb1.ID, "resolved"); err != nil {
		t.Fatalf("resolve feedback: %v", err)
	}

	items, counts, err := svc.ListFeedback("analytics-demo", 0, "open")
	if err != nil {
		t.Fatalf("list feedback: %v", err)
	}
	if counts.Total != 2 || counts.Open != 1 || counts.Resolved != 1 || len(items) != 1 || items[0].ID != fb2.ID {
		t.Fatalf("unexpected feedback list/counts: items=%+v counts=%+v", items, counts)
	}

	analytics, err := svc.GetToolAnalytics("analytics-demo", 7)
	if err != nil {
		t.Fatalf("get analytics: %v", err)
	}
	if analytics.Totals.Views != 3 || analytics.Totals.UV != 2 || analytics.Totals.Interactions != 2 {
		t.Fatalf("unexpected analytics totals: %+v", analytics.Totals)
	}
	if len(analytics.Daily) != 7 || len(analytics.Versions) != 1 || len(analytics.Events) != 2 {
		t.Fatalf("unexpected analytics breakdown lengths: daily=%d versions=%d events=%d",
			len(analytics.Daily), len(analytics.Versions), len(analytics.Events))
	}

	overview, err := svc.GetConsoleOverview(user, 7)
	if err != nil {
		t.Fatalf("console overview: %v", err)
	}
	if overview.Totals.ToolCount != 1 || overview.Totals.Views != 3 || overview.Totals.UV != 2 || overview.Totals.OpenFeedback != 1 {
		t.Fatalf("unexpected console overview totals: %+v", overview.Totals)
	}
	if len(overview.RecentFeedback) != 2 || overview.RecentFeedback[0].ToolName != "统计测试" {
		t.Fatalf("unexpected recent feedback: %+v", overview.RecentFeedback)
	}

	if err := svc.DeleteFeedback("analytics-demo", fb2.ID); err != nil {
		t.Fatalf("delete feedback: %v", err)
	}
	if err := svc.DeleteTool("analytics-demo", user); err != nil {
		t.Fatalf("delete tool: %v", err)
	}
	cntDaily, _ := svc.App().CountRecords(schema.ColAnalyticsDaily)
	cntUV, _ := svc.App().CountRecords(schema.ColAnalyticsVisitors)
	cntFB, _ := svc.App().CountRecords(schema.ColFeedback)
	if cntDaily != 0 || cntUV != 0 || cntFB != 0 {
		t.Fatalf("expected cascade delete of analytics/feedback, remaining daily=%d uv=%d fb=%d", cntDaily, cntUV, cntFB)
	}
}

func TestDataQuotas(t *testing.T) {
	svc := newTestService(t)
	user := &auth.Actor{ID: "u1", Email: "u1@example.com", Name: "User1", Role: "user", IsAdmin: false}
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "quota-demo",
		Name:       "配额测试",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>ok</body></html>`),
		Activate:   true,
	}, user); err != nil {
		t.Fatalf("publish: %v", err)
	}

	for i := 0; i < MaxKVPerTool; i++ {
		if _, err := svc.SetKV("quota-demo", fmt.Sprintf("k_%d", i), i, "test"); err != nil {
			t.Fatalf("set kv %d: %v", i, err)
		}
	}
	// Updating existing key must still succeed
	if _, err := svc.SetKV("quota-demo", "k_0", "updated", "test"); err != nil {
		t.Fatalf("update existing kv at limit: %v", err)
	}
	// Creating 201st key must fail
	if _, err := svc.SetKV("quota-demo", "k_overflow", "nope", "test"); err == nil {
		t.Fatal("expected 201st KV key to fail quota")
	}
}

func TestUserToolCapVersionRollingPruneAndAdminOverrides(t *testing.T) {
	svc := newTestService(t)
	svc.ConfigureQuotas(5, 3, false)

	user := &auth.Actor{ID: "u_cap", Email: "cap@example.com", Name: "CapUser", Role: "user", IsAdmin: false}
	admin := &auth.Actor{ID: "a_cap", Email: "admin@example.com", Name: "Admin", Role: "admin", IsAdmin: true}

	// Publish 5 apps up to the default cap
	for i := 1; i <= 5; i++ {
		_, _, err := svc.Publish(PublishInput{
			Slug:       fmt.Sprintf("cap-app-%d", i),
			Name:       fmt.Sprintf("Cap App %d", i),
			Visibility: "public",
			HTMLBytes:  []byte(fmt.Sprintf("<html><body>app %d</body></html>", i)),
			Activate:   true,
		}, user)
		if err != nil {
			t.Fatalf("publish app %d: %v", i, err)
		}
	}

	// 6th new app must fail with ErrQuotaExceeded
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "cap-app-6",
		Name:       "Cap App 6",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>app 6</body></html>`),
		Activate:   true,
	}, user); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("expected ErrQuotaExceeded on 6th app, got %v", err)
	}

	// Updating an existing app when at cap must succeed and roll 3-version prune
	for v := 2; v <= 3; v++ {
		if _, _, err := svc.Publish(PublishInput{
			Slug:       "cap-app-1",
			Visibility: "public",
			HTMLBytes:  []byte(fmt.Sprintf("<html><body>v%d</body></html>", v)),
			Activate:   true,
		}, user); err != nil {
			t.Fatalf("publish cap-app-1 v%d: %v", v, err)
		}
	}

	// Roll back active version to v1, then publish v4 (draft, activate=false)
	if _, err := svc.ActivateVersion("cap-app-1", 1, user); err != nil {
		t.Fatalf("rollback to v1: %v", err)
	}
	toolDTO, _, err := svc.Publish(PublishInput{
		Slug:       "cap-app-1",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>v4</body></html>`),
		Activate:   false,
	}, user)
	if err != nil {
		t.Fatalf("publish cap-app-1 v4 at cap: %v", err)
	}
	if toolDTO.VersionCount != 3 {
		t.Fatalf("expected version_count=3 after prune, got %d", toolDTO.VersionCount)
	}
	vers, err := svc.ListVersions("cap-app-1", user)
	if err != nil {
		t.Fatalf("list versions: %v", err)
	}
	if len(vers) != 3 {
		t.Fatalf("expected 3 versions remaining, got %d", len(vers))
	}
	// Versions should be v4, v3, v1 (v2 pruned because v1 is active!)
	gotVers := []int{vers[0].Version, vers[1].Version, vers[2].Version}
	if gotVers[0] != 4 || gotVers[1] != 3 || gotVers[2] != 1 {
		t.Fatalf("expected versions [4 3 1] (preserving active v1), got %v", gotVers)
	}

	// Admin quota override: custom max_tools=6
	customTools := 6
	prof, err := svc.UpdateUserProfileQuota(user.ID, UpdateUserProfileQuotaInput{MaxTools: &customTools})
	if err != nil {
		t.Fatalf("override max_tools=6: %v", err)
	}
	if prof.EffectiveMaxTools != 6 || prof.EffectiveMaxVersions != 3 {
		t.Fatalf("unexpected effective limits after custom override: %+v", prof)
	}
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "cap-app-6",
		Name:       "Cap App 6",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>app 6</body></html>`),
		Activate:   true,
	}, user); err != nil {
		t.Fatalf("publish 6th app after override=6: %v", err)
	}

	// Now at 6/6, 7th fails until unlimited (-1)
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "cap-app-7",
		Name:       "Cap App 7",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>app 7</body></html>`),
		Activate:   true,
	}, user); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("expected ErrQuotaExceeded at 6/6, got %v", err)
	}

	unlimited := -1
	prof, err = svc.UpdateUserProfileQuota(user.ID, UpdateUserProfileQuotaInput{MaxTools: &unlimited, MaxVersions: &unlimited})
	if err != nil {
		t.Fatalf("override unlimited (-1): %v", err)
	}
	if prof.EffectiveMaxTools != 0 || prof.EffectiveMaxVersions != 0 {
		t.Fatalf("expected effective limits 0 for -1 override, got %+v", prof)
	}
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "cap-app-7",
		Name:       "Cap App 7",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>app 7</body></html>`),
		Activate:   true,
	}, user); err != nil {
		t.Fatalf("publish 7th app with unlimited override: %v", err)
	}

	overview, err := svc.GetConsoleOverview(user, 7)
	if err != nil {
		t.Fatalf("console overview: %v", err)
	}
	if !overview.Quota.IsUnlimited || overview.Quota.UsedTools != 7 || overview.Quota.MaxTools != 0 {
		t.Fatalf("unexpected overview quota: %+v", overview.Quota)
	}

	// Admins are never capped or version-pruned
	for v := 1; v <= 5; v++ {
		if _, _, err := svc.Publish(PublishInput{
			Slug:       "admin-unlimited",
			Name:       "Admin Unlimited",
			Visibility: "public",
			HTMLBytes:  []byte(fmt.Sprintf("<html><body>av%d</body></html>", v)),
			Activate:   true,
		}, admin); err != nil {
			t.Fatalf("admin publish v%d: %v", v, err)
		}
	}
	adminVers, err := svc.ListVersions("admin-unlimited", admin)
	if err != nil || len(adminVers) != 5 {
		t.Fatalf("expected admin to retain all 5 versions, got len=%d err=%v", len(adminVers), err)
	}
}

func TestInviteCodesMaxUsesAndAttribution(t *testing.T) {
	svc := newTestService(t)

	// Runtime settings toggle
	reqTrue := true
	maxTools := 4
	settings, err := svc.UpdateRuntimeSettings(UpdateRuntimeSettingsInput{
		RequireInvite:   &reqTrue,
		DefaultMaxTools: &maxTools,
	})
	if err != nil {
		t.Fatalf("update runtime settings: %v", err)
	}
	if !settings.RequireInvite || settings.DefaultMaxTools != 4 || settings.DefaultMaxVersions != 3 {
		t.Fatalf("unexpected runtime settings: %+v", settings)
	}

	maxTwo := 2
	item, err := svc.CreateInviteCode(CreateInviteCodeInput{
		Note:    "Beta Cohort",
		MaxUses: &maxTwo,
	}, "admin_1")
	if err != nil {
		t.Fatalf("create invite code: %v", err)
	}
	if item.Code == "" || item.MaxUses != 2 || !item.Enabled || item.Users == nil || len(item.Users) != 0 {
		t.Fatalf("unexpected created invite code: %+v", item)
	}

	// Simulate 2 registrations consuming the invite code
	for i := 1; i <= 2; i++ {
		norm, err := svc.ValidateInviteCode(item.Code)
		if err != nil {
			t.Fatalf("validate invite %d: %v", i, err)
		}
		if err := svc.ConsumeInviteCode(norm); err != nil {
			t.Fatalf("consume invite %d: %v", i, err)
		}
		actor := &auth.Actor{
			ID:    fmt.Sprintf("inv_u_%d", i),
			Email: fmt.Sprintf("inv%d@example.com", i),
			Name:  fmt.Sprintf("Invited %d", i),
		}
		if _, err := svc.EnsureUserProfile(actor, norm); err != nil {
			t.Fatalf("ensure user profile %d: %v", i, err)
		}
	}

	// 3rd use must fail max_uses
	if _, err := svc.ValidateInviteCode(item.Code); err == nil {
		t.Fatal("expected 3rd use of max_uses=2 invite code to fail")
	}

	// Verify attribution in ListInviteCodes and ListUserProfiles
	invites, err := svc.ListInviteCodes()
	if err != nil || len(invites) != 1 {
		t.Fatalf("list invite codes: len=%d err=%v", len(invites), err)
	}
	if invites[0].UsedCount != 2 || len(invites[0].Users) != 2 {
		t.Fatalf("expected used_count=2 and 2 attributed users, got %+v", invites[0])
	}

	profiles, err := svc.ListUserProfiles()
	if err != nil {
		t.Fatalf("list user profiles: err=%v", err)
	}
	invited := make([]AdminUserProfile, 0, 2)
	for _, p := range profiles {
		if p.InvitedByCode == item.Code {
			invited = append(invited, p)
		}
	}
	if len(invited) != 2 || invited[0].EffectiveMaxTools != 4 {
		t.Fatalf("expected 2 invited user profiles with max_tools=4, got %d (%+v)", len(invited), invited)
	}
}

func TestLifecycleSunsetGuardBackupAndOptInRemix(t *testing.T) {
	svc := newTestService(t)
	svc.ConfigureQuotas(2, 3, false)

	owner := &auth.Actor{ID: "u_own", Email: "owner@example.com", Name: "Owner", Role: "user", IsAdmin: false}
	remixer := &auth.Actor{ID: "u_rem", Email: "remixer@example.com", Name: "Remixer", Role: "user", IsAdmin: false}
	admin := &auth.Actor{ID: "a_life", Email: "admin@example.com", Name: "Admin", Role: "admin", IsAdmin: true}

	// 1. Zero-usage draft can be deleted directly by owner
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "zero-draft",
		Name:       "Zero Draft",
		Visibility: "private",
		HTMLBytes:  []byte(`<html><body>draft</body></html>`),
		Activate:   true,
	}, owner); err != nil {
		t.Fatalf("publish zero-draft: %v", err)
	}
	if err := svc.DeleteTool("zero-draft", owner); err != nil {
		t.Fatalf("expected zero-usage draft delete to succeed, got %v", err)
	}

	// 2. Publish active tool with data + >2 UV
	toolDTO, _, err := svc.Publish(PublishInput{
		Slug:       "life-app",
		Name:       "Lifecycle App",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body><h1>Life</h1></body></html>`),
		Activate:   true,
	}, owner)
	if err != nil {
		t.Fatalf("publish life-app: %v", err)
	}
	if toolDTO.LifecycleStatus != LifecycleActive || toolDTO.AllowRemix {
		t.Fatalf("expected default lifecycle_status=active and allow_remix=false, got status=%q allow_remix=%v", toolDTO.LifecycleStatus, toolDTO.AllowRemix)
	}
	if _, err := svc.SetKV("life-app", "theme", "light", "owner"); err != nil {
		t.Fatalf("set kv: %v", err)
	}
	if _, err := svc.AddRow("life-app", "notes", map[string]any{"msg": "hello"}, "owner"); err != nil {
		t.Fatalf("add row: %v", err)
	}

	// Verify ExportFullBackupJSON contains KV & tables
	backupRaw, err := svc.ExportFullBackupJSON("life-app")
	if err != nil {
		t.Fatalf("export backup: %v", err)
	}
	backupStr := string(backupRaw)
	if !containsAll(backupStr, `"slug": "life-app"`, `"theme"`, `"notes"`, `"hello"`, `"lifecycle_status": "active"`) {
		t.Fatalf("unexpected backup JSON: %s", backupStr)
	}

	// 3. Direct delete or immediate offline by owner must return ErrSunsetRequired
	if err := svc.DeleteTool("life-app", owner); !errors.Is(err, ErrSunsetRequired) {
		t.Fatalf("expected ErrSunsetRequired on direct delete, got %v", err)
	}
	if _, err := svc.SetLifecycle("life-app", SetLifecycleInput{Status: LifecycleOffline}, owner); !errors.Is(err, ErrSunsetRequired) {
		t.Fatalf("expected ErrSunsetRequired on immediate offline, got %v", err)
	}

	// 4. Archive & return to active
	archivedDTO, err := svc.SetLifecycle("life-app", SetLifecycleInput{Status: LifecycleArchived}, owner)
	if err != nil || archivedDTO.LifecycleStatus != LifecycleArchived || archivedDTO.SunsetAt != "" {
		t.Fatalf("unexpected archived DTO: %+v err=%v", archivedDTO, err)
	}

	// Invalid redirect URL & invalid grace_days must fail
	badURL := "javascript:alert(1)"
	if _, err := svc.SetLifecycle("life-app", SetLifecycleInput{Status: LifecycleSunsetting, RedirectURL: &badURL}, owner); err == nil {
		t.Fatal("expected invalid redirect_url scheme to fail")
	}
	if _, err := svc.SetLifecycle("life-app", SetLifecycleInput{Status: LifecycleSunsetting, GraceDays: 31}, owner); err == nil {
		t.Fatal("expected grace_days=31 to fail")
	}

	// 5. Start sunsetting (default 7 days), then cancel back to active
	notice := "即将迁移到新工具"
	goodURL := "https://example.com/new-app"
	allowTrue := true
	sunDTO, err := svc.SetLifecycle("life-app", SetLifecycleInput{
		Status:       LifecycleSunsetting,
		SunsetNotice: &notice,
		RedirectURL:  &goodURL,
		AllowRemix:   &allowTrue,
	}, owner)
	if err != nil {
		t.Fatalf("set sunsetting: %v", err)
	}
	if sunDTO.LifecycleStatus != LifecycleSunsetting || sunDTO.SunsetAt == "" || sunDTO.SunsetNotice != notice || sunDTO.RedirectURL != goodURL || !sunDTO.AllowRemix {
		t.Fatalf("unexpected sunsetting DTO: %+v", sunDTO)
	}
	sunsetTime, err := time.Parse(time.RFC3339, sunDTO.SunsetAt)
	if err != nil || time.Until(sunsetTime) < 6*24*time.Hour {
		t.Fatalf("expected sunset_at ~7 days in future, got %q (err=%v)", sunDTO.SunsetAt, err)
	}

	activeDTO, err := svc.SetLifecycle("life-app", SetLifecycleInput{Status: LifecycleActive}, owner)
	if err != nil || activeDTO.LifecycleStatus != LifecycleActive || activeDTO.SunsetAt != "" {
		t.Fatalf("expected cancel to active to clear sunset_at, got %+v err=%v", activeDTO, err)
	}

	// 6. Opt-in remix checks
	allowFalse := false
	if _, err := svc.UpdateTool("life-app", UpdateToolInput{AllowRemix: &allowFalse}, owner); err != nil {
		t.Fatalf("disable allow_remix: %v", err)
	}
	if _, _, err := svc.RemixTool("life-app", RemixInput{NewSlug: "remixed-denied"}, remixer); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden when allow_remix=false, got %v", err)
	}

	// Enable allow_remix, verify passcode blocks remix, then clear passcode
	if _, err := svc.UpdateTool("life-app", UpdateToolInput{AllowRemix: &allowTrue}, owner); err != nil {
		t.Fatalf("enable allow_remix: %v", err)
	}
	pass := "pass1234"
	if _, err := svc.UpdateTool("life-app", UpdateToolInput{Passcode: &pass}, owner); err != nil {
		t.Fatalf("set passcode: %v", err)
	}
	if _, _, err := svc.RemixTool("life-app", RemixInput{NewSlug: "remixed-pass"}, remixer); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden when passcode-protected, got %v", err)
	}
	emptyPass := ""
	if _, err := svc.UpdateTool("life-app", UpdateToolInput{Passcode: &emptyPass}, owner); err != nil {
		t.Fatalf("clear passcode: %v", err)
	}

	// Successful remix creates independent copy with empty data
	remixedTool, remixedVer, err := svc.RemixTool("life-app", RemixInput{NewSlug: "remixed-ok"}, remixer)
	if err != nil {
		t.Fatalf("remix tool: %v", err)
	}
	if remixedTool.OwnerID != remixer.ID || remixedTool.Visibility != "private" || remixedTool.AllowRemix || remixedTool.LifecycleStatus != LifecycleActive {
		t.Fatalf("unexpected remixed tool metadata: %+v", remixedTool)
	}
	if remixedTool.KVCount != 0 || remixedTool.RowCount != 0 {
		t.Fatalf("expected remixed tool to have empty data, got kv=%d rows=%d", remixedTool.KVCount, remixedTool.RowCount)
	}
	if remixedVer.SourceType != "remix" || remixedVer.Version != 1 {
		t.Fatalf("unexpected remixed version: %+v", remixedVer)
	}

	// Quota check on remix: remixer has max_tools=2; create 2nd tool then 3rd remix fails
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "remixer-second",
		Name:       "Second",
		Visibility: "private",
		HTMLBytes:  []byte(`<html><body>2</body></html>`),
		Activate:   true,
	}, remixer); err != nil {
		t.Fatalf("publish remixer-second: %v", err)
	}
	if _, _, err := svc.RemixTool("life-app", RemixInput{NewSlug: "remixed-over-quota"}, remixer); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("expected ErrQuotaExceeded on 3rd tool remix, got %v", err)
	}

	// 7. Lazy offline transition via expired sunset_at allows owner delete
	if _, err := svc.SetLifecycle("life-app", SetLifecycleInput{Status: LifecycleSunsetting, GraceDays: 1}, owner); err != nil {
		t.Fatalf("set sunsetting 1 day: %v", err)
	}
	rec, err := svc.FindToolRecord("life-app")
	if err != nil {
		t.Fatalf("find life-app: %v", err)
	}
	rec.Set("sunset_at", time.Now().UTC().Add(-1*time.Minute).Format(time.RFC3339))
	if err := svc.App().Save(rec); err != nil {
		t.Fatalf("backdate sunset_at: %v", err)
	}
	if eff := EffectiveLifecycle(rec); eff != LifecycleOffline {
		t.Fatalf("expected EffectiveLifecycle=offline after sunset_at passed, got %q", eff)
	}
	if err := svc.DeleteTool("life-app", owner); err != nil {
		t.Fatalf("expected delete after offline to succeed, got %v", err)
	}

	// 8. Admin can force delete tool with active usage directly
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "admin-del-app",
		Name:       "Admin Del",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>x</body></html>`),
		Activate:   true,
	}, owner); err != nil {
		t.Fatalf("publish admin-del-app: %v", err)
	}
	if _, err := svc.SetKV("admin-del-app", "k", "v", "owner"); err != nil {
		t.Fatalf("set kv admin-del-app: %v", err)
	}
	if err := svc.DeleteToolWithOptions("admin-del-app", admin, false); err != nil {
		t.Fatalf("expected admin delete to bypass sunset guard, got %v", err)
	}
}

func TestDefaultOfficialOwnerNameFallback(t *testing.T) {
	svc := newTestService(t)
	tool, _, err := svc.Publish(PublishInput{
		Slug:       "official-demo",
		Name:       "Official Demo",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>ok</body></html>`),
		Activate:   true,
	}, nil)
	if err != nil {
		t.Fatalf("publish official demo: %v", err)
	}
	if tool.OwnerName != "兔贝官方" {
		t.Fatalf("expected default official owner_name to be %q, got %q", "兔贝官方", tool.OwnerName)
	}
}

func TestBatchedAnalyticsBufferFlushAndLimits(t *testing.T) {
	svc := newTestService(t)
	user := &auth.Actor{ID: "u_buf", Email: "buf@example.com", Name: "BufUser", Role: "user"}

	if _, _, err := svc.Publish(PublishInput{
		Slug:       "buf-demo",
		Name:       "Buffer Demo",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>buf</body></html>`),
		Activate:   true,
	}, user); err != nil {
		t.Fatalf("publish: %v", err)
	}

	if got := svc.PendingAnalyticsCount(); got != 0 {
		t.Fatalf("expected 0 pending analytics initially, got %d", got)
	}

	// Concurrent writes into in-memory buffer
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			svc.RecordPageViewAsync("buf-demo", 1, fmt.Sprintf("vh_%d", idx%3))
			svc.RecordEventAsync("buf-demo", 1, "data_write")
			svc.RecordEventAsync("buf-demo", 1, "click_btn")
		}(i)
	}
	wg.Wait()

	if pending := svc.PendingAnalyticsCount(); pending == 0 {
		t.Fatal("expected non-zero PendingAnalyticsCount before flush")
	}

	// Nothing written to SQLite before FlushAnalytics
	if cnt, _ := svc.App().CountRecords(schema.ColAnalyticsDaily); cnt != 0 {
		t.Fatalf("expected 0 analytics_daily rows before flush, got %d", cnt)
	}
	if cnt, _ := svc.App().CountRecords(schema.ColAnalyticsVisitors); cnt != 0 {
		t.Fatalf("expected 0 analytics_visitors rows before flush, got %d", cnt)
	}

	if err := svc.FlushAnalytics(); err != nil {
		t.Fatalf("flush analytics: %v", err)
	}
	if pending := svc.PendingAnalyticsCount(); pending != 0 {
		t.Fatalf("expected 0 PendingAnalyticsCount after flush, got %d", pending)
	}

	// Verify DB rows persisted accurately
	if cnt, _ := svc.App().CountRecords(schema.ColAnalyticsVisitors); cnt != 3 {
		t.Fatalf("expected 3 deduplicated visitor rows after flush, got %d", cnt)
	}

	// Verify custom event cap (maxCustomEventsPerSlugDay = 50); "click_btn" already took 1 slot
	for i := 0; i < maxCustomEventsPerSlugDay+10; i++ {
		svc.RecordEventAsync("buf-demo", 1, fmt.Sprintf("ev_%02d", i))
	}
	// Pre-read flush inside GetToolAnalytics makes buffered data immediately visible
	svc.RecordPageViewAsync("buf-demo", 1, "vh_new")
	res, err := svc.GetToolAnalytics("buf-demo", 7)
	if err != nil {
		t.Fatalf("get tool analytics: %v", err)
	}
	if res.Totals.Views != 11 || res.Totals.UV != 4 || res.Totals.DataWrites != 10 {
		t.Fatalf("unexpected totals after pre-read flush: %+v", res.Totals)
	}
	// 1 data_write + 50 distinct custom events = 51 event rows
	if len(res.Events) != maxCustomEventsPerSlugDay+1 {
		t.Fatalf("expected %d distinct events (data_write + 50 custom), got %d", maxCustomEventsPerSlugDay+1, len(res.Events))
	}

	// Verify GetConsoleOverview also flushes pending data immediately
	svc.RecordPageViewAsync("buf-demo", 1, "vh_overview")
	overview, err := svc.GetConsoleOverview(user, 7)
	if err != nil {
		t.Fatalf("get console overview: %v", err)
	}
	if overview.Totals.Views != 12 || overview.Totals.UV != 5 {
		t.Fatalf("unexpected overview totals after pre-read flush: %+v", overview.Totals)
	}

	// Verify StartBackgroundWorkers & StopBackgroundWorkers flushes on shutdown
	svc.StartBackgroundWorkers(context.Background())
	svc.RecordPageViewAsync("buf-demo", 1, "vh_shutdown")
	svc.StopBackgroundWorkers()
	if pending := svc.PendingAnalyticsCount(); pending != 0 {
		t.Fatalf("expected StopBackgroundWorkers to flush pending analytics, remaining=%d", pending)
	}
	resAfterStop, err := svc.GetToolAnalytics("buf-demo", 7)
	if err != nil {
		t.Fatalf("get tool analytics after stop: %v", err)
	}
	if resAfterStop.Totals.Views != 13 || resAfterStop.Totals.UV != 6 {
		t.Fatalf("unexpected totals after worker shutdown flush: %+v", resAfterStop.Totals)
	}
}

func TestMaintenanceCASGCStatsAndBackupSnapshot(t *testing.T) {
	svc := newTestService(t)
	user := &auth.Actor{ID: "u_maint", Email: "maint@example.com", Name: "MaintUser", Role: "user"}

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	f1, _ := zw.Create("index.html")
	_, _ = f1.Write([]byte(`<html><body><script src="app.js"></script></body></html>`))
	f2, _ := zw.Create("app.js")
	_, _ = f2.Write([]byte(`console.log("referenced");`))
	_ = zw.Close()

	_, ver1, err := svc.Publish(PublishInput{
		Slug:       "maint-app",
		Name:       "Maint App",
		Visibility: "public",
		ZIPBytes:   zipBuf.Bytes(),
		Activate:   true,
	}, user)
	if err != nil {
		t.Fatalf("publish maint-app: %v", err)
	}

	// Put an unreferenced orphan blob into CAS
	orphanBytes := []byte("orphan blob payload 1234567890")
	orphanHash, err := svc.CAS().PutBytes(orphanBytes)
	if err != nil {
		t.Fatalf("put orphan: %v", err)
	}

	referenced, err := svc.CollectReferencedCASHashes()
	if err != nil {
		t.Fatalf("collect referenced hashes: %v", err)
	}
	for _, entry := range ver1.Manifest {
		if _, ok := referenced[entry.Hash]; !ok {
			t.Fatalf("expected referenced hash %s to be collected", entry.Hash)
		}
	}
	if _, ok := referenced[orphanHash]; ok {
		t.Fatalf("did not expect orphan hash %s in referenced set", orphanHash)
	}

	// Fresh orphan retained when minAge = 15m
	gcFresh, err := svc.RunCASGC(15 * time.Minute)
	if err != nil {
		t.Fatalf("run cas gc 15m: %v", err)
	}
	if gcFresh.Deleted != 0 || gcFresh.Scanned != 3 {
		t.Fatalf("expected 0 deleted with 15m minAge, got %+v", gcFresh)
	}

	// Orphan swept when minAge = 0, referenced blobs preserved
	gcNow, err := svc.RunCASGC(0)
	if err != nil {
		t.Fatalf("run cas gc 0: %v", err)
	}
	if gcNow.Scanned != 3 || gcNow.Deleted != 1 || gcNow.ReclaimedBytes != int64(len(orphanBytes)) {
		t.Fatalf("unexpected gcNow result: %+v", gcNow)
	}
	for _, entry := range ver1.Manifest {
		if _, err := svc.CAS().GetBytes(entry.Hash); err != nil {
			t.Fatalf("expected referenced CAS blob %s to survive GC: %v", entry.Hash, err)
		}
	}

	// Buffer one analytics event to verify PendingAnalyticsCount is reported in SystemHealthStats
	svc.RecordPageViewAsync("maint-app", 1, "vh_health")

	stats, err := svc.GetSystemHealthStats()
	if err != nil {
		t.Fatalf("get system health stats: %v", err)
	}
	if stats.Version != config.AppVersion {
		t.Fatalf("expected version %q, got %q", config.AppVersion, stats.Version)
	}
	if stats.DatabaseBytes <= 0 || stats.CASBlobCount != 2 || stats.CASTotalBytes <= 0 {
		t.Fatalf("unexpected storage stats: %+v", stats)
	}
	if stats.PendingAnalyticsCount == 0 {
		t.Fatalf("expected pending_analytics_count > 0, got %d", stats.PendingAnalyticsCount)
	}
	if stats.ToolCount != 1 || stats.VersionCount != 1 || stats.LastGC == nil || stats.LastGC.Deleted != 1 {
		t.Fatalf("unexpected catalog/last_gc stats: %+v", stats)
	}

	// Verify CreateDBBackupSnapshot creates a valid SQLite file with magic header
	snapPath := filepath.Join(t.TempDir(), "nested", "backup.db")
	if err := svc.CreateDBBackupSnapshot(snapPath); err != nil {
		t.Fatalf("create db backup snapshot: %v", err)
	}
	rawSnap, err := os.ReadFile(snapPath)
	if err != nil {
		t.Fatalf("read backup snapshot: %v", err)
	}
	const sqliteMagic = "SQLite format 3\x00"
	if len(rawSnap) < len(sqliteMagic) || string(rawSnap[:len(sqliteMagic)]) != sqliteMagic {
		t.Fatalf("expected SQLite magic header in backup snapshot, got %q", string(rawSnap[:min(len(rawSnap), 32)]))
	}
}

func TestSEOAllowIndexAndListIndexableToolRecords(t *testing.T) {
	svc := newTestService(t)
	svc.ConfigureQuotas(20, 10, false)
	user := &auth.Actor{ID: "u_seo", Email: "seo@example.com", Name: "SEOUser", Role: "user"}
	admin := &auth.Actor{ID: "a_seo", Email: "admin@example.com", Name: "Admin", Role: "admin", IsAdmin: true}

	// 1. Default allow_index is true on publish
	pubDefault, _, err := svc.Publish(PublishInput{
		Slug:       "seo-public",
		Name:       "SEO Public",
		Category:   "效率工具",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>public</body></html>`),
		Activate:   true,
	}, user)
	if err != nil {
		t.Fatalf("publish seo-public: %v", err)
	}
	if !pubDefault.AllowIndex {
		t.Fatal("expected default allow_index=true")
	}

	// 2. Pinned public tool appears before non-pinned
	pinnedTrue := true
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "seo-pinned",
		Name:       "SEO Pinned",
		Category:   "效率工具",
		Visibility: "public",
		Pinned:     &pinnedTrue,
		HTMLBytes:  []byte(`<html><body>pinned</body></html>`),
		Activate:   true,
	}, admin); err != nil {
		t.Fatalf("publish seo-pinned: %v", err)
	}

	// 3. Explicit allow_index=false on publish
	allowFalse := false
	pubNoIndex, _, err := svc.Publish(PublishInput{
		Slug:       "seo-noindex",
		Name:       "SEO NoIndex",
		Visibility: "public",
		AllowIndex: &allowFalse,
		HTMLBytes:  []byte(`<html><body>noindex</body></html>`),
		Activate:   true,
	}, user)
	if err != nil {
		t.Fatalf("publish seo-noindex: %v", err)
	}
	if pubNoIndex.AllowIndex {
		t.Fatal("expected allow_index=false when specified on publish")
	}

	// 4. Private, passcode-protected, archived, sunsetting, and offline tools
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "seo-private",
		Name:       "SEO Private",
		Visibility: "private",
		HTMLBytes:  []byte(`<html><body>private</body></html>`),
		Activate:   true,
	}, user); err != nil {
		t.Fatalf("publish seo-private: %v", err)
	}

	pass := "pass1234"
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "seo-passcode",
		Name:       "SEO Passcode",
		Visibility: "public",
		Passcode:   &pass,
		HTMLBytes:  []byte(`<html><body>pass</body></html>`),
		Activate:   true,
	}, user); err != nil {
		t.Fatalf("publish seo-passcode: %v", err)
	}

	if _, _, err := svc.Publish(PublishInput{
		Slug:       "seo-archived",
		Name:       "SEO Archived",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>archived</body></html>`),
		Activate:   true,
	}, user); err != nil {
		t.Fatalf("publish seo-archived: %v", err)
	}
	if _, err := svc.SetLifecycle("seo-archived", SetLifecycleInput{Status: LifecycleArchived}, user); err != nil {
		t.Fatalf("archive seo-archived: %v", err)
	}

	if _, _, err := svc.Publish(PublishInput{
		Slug:       "seo-sunsetting",
		Name:       "SEO Sunsetting",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>sunsetting</body></html>`),
		Activate:   true,
	}, user); err != nil {
		t.Fatalf("publish seo-sunsetting: %v", err)
	}
	if _, err := svc.SetLifecycle("seo-sunsetting", SetLifecycleInput{Status: LifecycleSunsetting, GraceDays: 7}, user); err != nil {
		t.Fatalf("sunset seo-sunsetting: %v", err)
	}

	if _, _, err := svc.Publish(PublishInput{
		Slug:       "seo-offline",
		Name:       "SEO Offline",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>offline</body></html>`),
		Activate:   true,
	}, user); err != nil {
		t.Fatalf("publish seo-offline: %v", err)
	}
	if _, err := svc.SetLifecycle("seo-offline", SetLifecycleInput{Status: LifecycleOffline}, user); err != nil {
		t.Fatalf("offline seo-offline: %v", err)
	}

	// Verify IsToolIndexable state matrix
	if IsToolIndexable(nil) {
		t.Fatal("expected IsToolIndexable(nil) == false")
	}
	matrixCases := []struct {
		slug string
		want bool
	}{
		{"seo-public", true},
		{"seo-pinned", true},
		{"seo-noindex", false},
		{"seo-private", false},
		{"seo-passcode", false},
		{"seo-archived", false},
		{"seo-sunsetting", false},
		{"seo-offline", false},
	}
	for _, tc := range matrixCases {
		rec, fErr := svc.FindToolRecord(tc.slug)
		if fErr != nil {
			t.Fatalf("find %s: %v", tc.slug, fErr)
		}
		if got := IsToolIndexable(rec); got != tc.want {
			t.Fatalf("IsToolIndexable(%s) = %v, want %v", tc.slug, got, tc.want)
		}
	}

	// Verify ListIndexableToolRecords order (-pinned,-updated) & filtering
	recs, err := svc.ListIndexableToolRecords()
	if err != nil {
		t.Fatalf("ListIndexableToolRecords: %v", err)
	}
	if len(recs) != 2 || recs[0].GetString("slug") != "seo-pinned" || recs[1].GetString("slug") != "seo-public" {
		gotSlugs := make([]string, len(recs))
		for i, r := range recs {
			gotSlugs[i] = r.GetString("slug")
		}
		t.Fatalf("unexpected ListIndexableToolRecords result: %v", gotSlugs)
	}

	// Toggle allow_index via UpdateTool
	allowTrue := true
	updated, err := svc.UpdateTool("seo-noindex", UpdateToolInput{AllowIndex: &allowTrue}, user)
	if err != nil || !updated.AllowIndex {
		t.Fatalf("expected UpdateTool allow_index=true, got %+v err=%v", updated, err)
	}
	recsAfter, err := svc.ListIndexableToolRecords()
	if err != nil || len(recsAfter) != 3 {
		t.Fatalf("expected 3 indexable records after toggle, got len=%d err=%v", len(recsAfter), err)
	}

	// Remix resets seo_noindex=false (AllowIndex=true)
	if _, err := svc.UpdateTool("seo-noindex", UpdateToolInput{AllowIndex: &allowFalse, AllowRemix: &allowTrue}, user); err != nil {
		t.Fatalf("enable remix on seo-noindex: %v", err)
	}
	remixer := &auth.Actor{ID: "u_remixer", Email: "rem@example.com", Name: "Remixer", Role: "user"}
	remixed, _, err := svc.RemixTool("seo-noindex", RemixInput{NewSlug: "seo-remixed", Visibility: "public"}, remixer)
	if err != nil {
		t.Fatalf("remix seo-noindex: %v", err)
	}
	if !remixed.AllowIndex {
		t.Fatal("expected remixed tool to reset allow_index=true")
	}
}

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 0x23, G: 0x47, B: 0xE5, A: 0xFF})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode test png: %v", err)
	}
	return buf.Bytes()
}

func TestScopedTokensAndScopePermissions(t *testing.T) {
	svc := newTestService(t)
	owner := &auth.Actor{ID: "u_tok_1", Email: "tok1@example.com", Name: "Owner", Role: "user"}
	other := &auth.Actor{ID: "u_tok_2", Email: "tok2@example.com", Name: "Other", Role: "user"}

	if _, _, err := svc.Publish(PublishInput{
		Slug:       "tok-app-a",
		Name:       "App A",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>A</body></html>`),
		Activate:   true,
	}, owner); err != nil {
		t.Fatalf("publish app-a: %v", err)
	}
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "tok-app-b",
		Name:       "App B",
		Visibility: "private",
		HTMLBytes:  []byte(`<html><body>B</body></html>`),
		Activate:   true,
	}, owner); err != nil {
		t.Fatalf("publish app-b: %v", err)
	}
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "other-user-app",
		Name:       "Other App",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>Other</body></html>`),
		Activate:   true,
	}, other); err != nil {
		t.Fatalf("publish other-user-app: %v", err)
	}

	// 1. Default legacy full-account token preserves full permissions including delete
	fullRes, err := svc.CreateAPIToken("Legacy CLI", nil, owner)
	if err != nil {
		t.Fatalf("create full token: %v", err)
	}
	if len(fullRes.Token.AllowedSlugs) != 0 {
		t.Fatalf("expected empty allowed_slugs for full token, got %v", fullRes.Token.AllowedSlugs)
	}
	fullActor, err := svc.ValidateAPIToken(fullRes.RawToken)
	if err != nil {
		t.Fatalf("validate full token: %v", err)
	}
	if fullActor.IsScopedToken() {
		t.Fatal("expected full token IsScopedToken() == false")
	}
	for _, sc := range []string{"deploy", "publish", "read", "data", "data:read", "data:write", "analytics:read", "delete"} {
		if !fullActor.HasScope(sc) {
			t.Fatalf("expected legacy full token to have scope %q", sc)
		}
	}

	// 2. Reject unknown scopes & reject minting scoped token for another user's slug
	if _, err := svc.CreateAPITokenWithOptions("Bad Scope", []string{"deploy", "bogus"}, []string{"tok-app-a"}, owner); err == nil {
		t.Fatal("expected unknown scope to be rejected")
	}
	if _, err := svc.CreateAPITokenWithOptions("Steal Slug", []string{"deploy"}, []string{"other-user-app"}, owner); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden when scoping to another user's app, got %v", err)
	}

	// 3. Single-app scoped token with default scopes excludes delete
	ciRes, err := svc.CreateAPITokenWithOptions("CI App A", nil, []string{"tok-app-a", "TOK-APP-A"}, owner)
	if err != nil {
		t.Fatalf("create scoped token: %v", err)
	}
	if len(ciRes.Token.AllowedSlugs) != 1 || ciRes.Token.AllowedSlugs[0] != "tok-app-a" {
		t.Fatalf("expected deduplicated allowed_slugs [tok-app-a], got %v", ciRes.Token.AllowedSlugs)
	}
	ciActor, err := svc.ValidateAPIToken(ciRes.RawToken)
	if err != nil {
		t.Fatalf("validate scoped token: %v", err)
	}
	if !ciActor.IsScopedToken() {
		t.Fatal("expected IsScopedToken() == true")
	}
	if !ciActor.AllowsSlug("tok-app-a") || ciActor.AllowsSlug("tok-app-b") {
		t.Fatal("unexpected AllowsSlug behavior on scoped token")
	}
	if !ciActor.HasScope("deploy") || !ciActor.HasScope("publish") || !ciActor.HasScope("data:read") || !ciActor.HasScope("data:write") || !ciActor.HasScope("analytics:read") {
		t.Fatalf("expected default scoped CI token to allow deploy/data/analytics, got scopes=%v", ciActor.TokenScopes)
	}
	if ciActor.HasScope("delete") {
		t.Fatal("expected default scoped CI token to NOT have delete scope")
	}

	// Scoped token cannot mint/list/delete API tokens
	if _, err := svc.CreateAPITokenWithOptions("SubToken", nil, nil, ciActor); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden creating token from scoped token, got %v", err)
	}
	if _, err := svc.ListAPITokens(ciActor); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden listing tokens from scoped token, got %v", err)
	}
	if err := svc.DeleteAPIToken(fullRes.Token.ID, ciActor); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden deleting token from scoped token, got %v", err)
	}

	// Scoped token can manage/publish tok-app-a, cannot manage/publish tok-app-b
	if _, err := svc.RequireManage("tok-app-a", ciActor); err != nil {
		t.Fatalf("RequireManage tok-app-a: %v", err)
	}
	if _, err := svc.RequireManage("tok-app-b", ciActor); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for tok-app-b, got %v", err)
	}
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "tok-app-b",
		HTMLBytes:  []byte(`<html><body>hack</body></html>`),
		Activate:   true,
	}, ciActor); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden publishing tok-app-b with scoped token, got %v", err)
	}

	// ListTools(scope=mine) filters to allowed_slugs only
	mineTools, err := svc.ListTools(ciActor, "mine")
	if err != nil {
		t.Fatalf("ListTools mine: %v", err)
	}
	if len(mineTools) != 1 || mineTools[0].Slug != "tok-app-a" {
		t.Fatalf("expected ListTools(mine) to return only tok-app-a, got %+v", mineTools)
	}

	// Explicit delete scope on scoped token grants delete
	delRes, err := svc.CreateAPITokenWithOptions("CI Delete", []string{"deploy", "delete"}, []string{"tok-app-a"}, owner)
	if err != nil {
		t.Fatalf("create scoped delete token: %v", err)
	}
	delActor, err := svc.ValidateAPIToken(delRes.RawToken)
	if err != nil {
		t.Fatalf("validate scoped delete token: %v", err)
	}
	if !delActor.HasScope("delete") || delActor.HasScope("data:write") {
		t.Fatalf("unexpected scope resolution on explicit delete token: %v", delActor.TokenScopes)
	}
}

func TestTableAndKVACLValidation(t *testing.T) {
	svc := newTestService(t)
	user := &auth.Actor{ID: "u_acl", Email: "acl@example.com", Name: "ACLUser", Role: "user"}

	parsed, err := ParseTableACLString("votes:append_only, config=read_only, logs:read_write, *:read_only")
	if err != nil {
		t.Fatalf("ParseTableACLString: %v", err)
	}
	if _, hasLogs := parsed["logs"]; hasLogs {
		t.Fatal("expected read_write entry to be omitted during normalization")
	}
	if parsed["votes"] != TableACLAppendOnly || parsed["config"] != TableACLReadOnly || parsed["*"] != TableACLReadOnly {
		t.Fatalf("unexpected parsed table ACL: %+v", parsed)
	}
	if ResolveTableACL(parsed, "votes") != TableACLAppendOnly || ResolveTableACL(parsed, "unknown") != TableACLReadOnly {
		t.Fatal("unexpected ResolveTableACL wildcard/exact behavior")
	}
	if ResolveTableACL(nil, "any") != TableACLReadWrite {
		t.Fatal("expected empty ACL to default to read_write")
	}

	if _, err := ParseTableACLString("bad table:read_only"); err == nil {
		t.Fatal("expected invalid table identifier to fail")
	}
	if _, err := ParseTableACLString("votes:write_only"); err == nil {
		t.Fatal("expected invalid ACL mode to fail")
	}

	kvRO := true
	tool, _, err := svc.Publish(PublishInput{
		Slug:       "acl-app",
		Name:       "ACL App",
		Visibility: "public",
		KVReadOnly: &kvRO,
		TableACL:   map[string]string{"votes": TableACLAppendOnly},
		HTMLBytes:  []byte(`<html><body>ACL</body></html>`),
		Activate:   true,
	}, user)
	if err != nil {
		t.Fatalf("publish acl-app: %v", err)
	}
	if !tool.KVReadOnly || tool.TableACL["votes"] != TableACLAppendOnly {
		t.Fatalf("unexpected published ACL fields: %+v", tool)
	}

	updated, err := svc.SetTableACL("acl-app", "catalog", TableACLReadOnly, user)
	if err != nil {
		t.Fatalf("SetTableACL: %v", err)
	}
	if updated.TableACL["catalog"] != TableACLReadOnly || updated.TableACL["votes"] != TableACLAppendOnly {
		t.Fatalf("unexpected TableACL after SetTableACL: %+v", updated.TableACL)
	}

	// Clearing a table back to read_write removes it from the stored map
	cleared, err := svc.SetTableACL("acl-app", "votes", TableACLReadWrite, user)
	if err != nil {
		t.Fatalf("SetTableACL read_write: %v", err)
	}
	if _, exists := cleared.TableACL["votes"]; exists || cleared.TableACL["catalog"] != TableACLReadOnly {
		t.Fatalf("expected votes omitted after setting read_write, got %+v", cleared.TableACL)
	}
}

func TestAnalyticsPropsSanitizationGroupingAndOverflow(t *testing.T) {
	svc := newTestService(t)
	user := &auth.Actor{ID: "u_props", Email: "props@example.com", Name: "PropsUser", Role: "user"}

	if _, _, err := svc.Publish(PublishInput{
		Slug:       "props-app",
		Name:       "Props App",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>Props</body></html>`),
		Activate:   true,
	}, user); err != nil {
		t.Fatalf("publish props-app: %v", err)
	}

	// Verify SanitizeEventProps rules
	sanitized := SanitizeEventProps(map[string]any{
		"z_last":   "ignore_6th",
		"plan":     "  pro  ",
		"step":     2,
		"ratio":    1.5,
		"active":   true,
		"country":  strings.Repeat("中", 80),
		"bad key!": "drop",
		"empty":    "   ",
		"nil_val":  nil,
		"nested":   map[string]any{"a": 1},
		"arr":      []string{"x"},
	})
	// Alphabetical first 5 valid keys: active, country, plan, ratio, step (z_last dropped)
	if len(sanitized) != 5 {
		t.Fatalf("expected 5 sanitized keys, got %d: %+v", len(sanitized), sanitized)
	}
	if _, hasZ := sanitized["z_last"]; hasZ {
		t.Fatal("expected z_last to be truncated beyond 5 keys")
	}
	if sanitized["plan"] != "pro" || sanitized["step"] != "2" || sanitized["ratio"] != "1.5" || sanitized["active"] != "true" {
		t.Fatalf("unexpected scalar sanitization: %+v", sanitized)
	}
	if len([]rune(sanitized["country"])) != 64 {
		t.Fatalf("expected rune truncation to 64, got %d", len([]rune(sanitized["country"])))
	}

	// Record structured events
	svc.RecordEventWithPropsAsync("props-app", 1, "checkout", map[string]any{"plan": "pro", "channel": "web"})
	svc.RecordEventWithPropsAsync("props-app", 1, "checkout", map[string]any{"plan": "pro", "channel": "web"})
	svc.RecordEventWithPropsAsync("props-app", 1, "checkout", map[string]any{"plan": "free"})
	svc.RecordEventWithPropsAsync("props-app", 1, "share", map[string]any{"channel": "wechat"})

	res, err := svc.GetToolAnalyticsWithOptions("props-app", ToolAnalyticsQuery{
		Days:    7,
		Event:   "checkout",
		GroupBy: []string{"plan", "channel"},
	})
	if err != nil {
		t.Fatalf("GetToolAnalyticsWithOptions: %v", err)
	}
	if len(res.AvailablePropKeys) != 2 || res.AvailablePropKeys[0] != "channel" || res.AvailablePropKeys[1] != "plan" {
		t.Fatalf("unexpected available_prop_keys: %v", res.AvailablePropKeys)
	}
	if len(res.Breakdown) != 2 {
		t.Fatalf("expected 2 breakdown rows, got %+v", res.Breakdown)
	}
	if res.Breakdown[0].Count != 2 || res.Breakdown[0].Dimensions["plan"] != "pro" || res.Breakdown[0].Dimensions["channel"] != "web" {
		t.Fatalf("unexpected first breakdown row: %+v", res.Breakdown[0])
	}
	if res.Breakdown[1].Count != 1 || res.Breakdown[1].Dimensions["plan"] != "free" || res.Breakdown[1].Dimensions["channel"] != "(none)" {
		t.Fatalf("unexpected second breakdown row: %+v", res.Breakdown[1])
	}

	// Verify 200 distinct prop combos cap per (slug, day) -> overflow into __other__
	for i := 0; i < maxPropCombosPerSlugDay+10; i++ {
		svc.RecordEventWithPropsAsync("props-app", 1, "checkout", map[string]any{"bucket": fmt.Sprintf("b_%03d", i)})
	}
	if err := svc.FlushAnalytics(); err != nil {
		t.Fatalf("flush overflow props: %v", err)
	}
	overflowRec, err := svc.App().FindFirstRecordByFilter(
		schema.ColAnalyticsProps,
		"tool_slug = 'props-app' && props_hash = '__other__'",
	)
	if err != nil || overflowRec == nil || overflowRec.GetInt("count") == 0 {
		t.Fatalf("expected overflow record with props_hash='__other__', got rec=%v err=%v", overflowRec, err)
	}

	// Verify DeleteTool cleans up ColAnalyticsProps too
	if err := svc.DeleteToolWithOptions("props-app", user, true); err != nil {
		t.Fatalf("delete props-app: %v", err)
	}
	if cnt, _ := svc.App().CountRecords(schema.ColAnalyticsProps); cnt != 0 {
		t.Fatalf("expected 0 remaining ColAnalyticsProps after delete, got %d", cnt)
	}
}

func TestCustomOGImageAndCASGCProtection(t *testing.T) {
	svc := newTestService(t)
	user := &auth.Actor{ID: "u_og", Email: "og@example.com", Name: "OGUser", Role: "user"}

	if _, _, err := svc.Publish(PublishInput{
		Slug:       "og-app",
		Name:       "OG App",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>OG</body></html>`),
		Activate:   true,
	}, user); err != nil {
		t.Fatalf("publish og-app: %v", err)
	}

	// Reject invalid/empty/oversized OG image
	if _, err := svc.SetToolOGImage("og-app", nil, user); err == nil {
		t.Fatal("expected empty OG image to fail")
	}
	if _, err := svc.SetToolOGImage("og-app", []byte(`<svg></svg>`), user); err == nil {
		t.Fatal("expected SVG to be rejected for OG image")
	}
	if _, err := svc.SetToolOGImage("og-app", make([]byte, MaxOGImageBytes+1), user); err == nil {
		t.Fatal("expected oversized OG image to fail")
	}

	pngBytes := makeTestPNG(t, 120, 63)
	dto, err := svc.SetToolOGImage("og-app", pngBytes, user)
	if err != nil {
		t.Fatalf("SetToolOGImage: %v", err)
	}
	if !dto.HasCustomOGImage || len(dto.OGImageTag) != 8 {
		t.Fatalf("expected custom OG image metadata on ToolDTO, got %+v", dto)
	}

	rec, err := svc.FindToolRecord("og-app")
	if err != nil {
		t.Fatalf("find og-app: %v", err)
	}
	ogHash := rec.GetString("og_image_hash")
	if ogHash == "" || rec.GetString("og_image_mime") != "image/png" {
		t.Fatalf("unexpected og_image fields: hash=%q mime=%q", ogHash, rec.GetString("og_image_mime"))
	}

	// RunCASGC(0) MUST retain custom OG image blob
	gcRes, err := svc.RunCASGC(0)
	if err != nil {
		t.Fatalf("RunCASGC: %v", err)
	}
	if gcRes.Deleted != 0 {
		t.Fatalf("expected 0 deleted blobs while OG image is referenced, got %+v", gcRes)
	}
	if _, err := svc.CAS().GetBytes(ogHash); err != nil {
		t.Fatalf("expected custom OG blob to survive CAS GC: %v", err)
	}

	// Clearing OG image allows subsequent CAS GC to reclaim it
	cleared, err := svc.ClearToolOGImage("og-app", user)
	if err != nil {
		t.Fatalf("ClearToolOGImage: %v", err)
	}
	if cleared.HasCustomOGImage || cleared.OGImageTag != "" {
		t.Fatalf("expected custom OG image metadata cleared, got %+v", cleared)
	}
	gcAfter, err := svc.RunCASGC(0)
	if err != nil {
		t.Fatalf("RunCASGC after clear: %v", err)
	}
	if gcAfter.Deleted != 1 {
		t.Fatalf("expected 1 deleted blob after clearing OG image, got %+v", gcAfter)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if !containsStr(s, sub) {
			return false
		}
	}
	return true
}

func containsStr(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexStr(s, sub) >= 0)
}

func indexStr(s, sub string) int {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func makeBlobZip(t *testing.T, files map[string]string, modeOverrides map[string]os.FileMode) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		hdr := &zip.FileHeader{
			Name:   name,
			Method: zip.Deflate,
		}
		if m, ok := modeOverrides[name]; ok {
			hdr.SetMode(m)
		} else {
			hdr.SetMode(0o644)
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func makeBlobTarGz(t *testing.T, entries []struct {
	name     string
	body     string
	typeflag byte
}) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	for _, e := range entries {
		tf := e.typeflag
		if tf == 0 {
			tf = tar.TypeReg
		}
		hdr := &tar.Header{
			Name:     e.name,
			Mode:     0o644,
			Size:     int64(len(e.body)),
			Typeflag: tf,
		}
		if tf == tar.TypeSymlink {
			hdr.Linkname = "/etc/passwd"
			hdr.Size = 0
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("tar write header %s: %v", e.name, err)
		}
		if tf == tar.TypeReg && len(e.body) > 0 {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatalf("tar write body %s: %v", e.name, err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar close: %v", err)
	}
	if err := gw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buf.Bytes()
}

func TestBlobValidationSecurityAndLifecycle(t *testing.T) {
	svc := newTestService(t)
	owner := &auth.Actor{ID: "u_owner", Email: "owner@example.com", Name: "Owner", Role: "user"}
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "plugin-market",
		Name:       "Plugin Market",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body>market</body></html>`),
		Activate:   true,
	}, owner); err != nil {
		t.Fatalf("publish tool: %v", err)
	}

	// ID & version validation
	for _, badPkg := range []string{"", "a", "BadCase", "../evil", "pkg.name"} {
		if _, err := ValidateBlobPackageID(badPkg); err == nil {
			t.Fatalf("expected invalid package_id %q to fail", badPkg)
		}
	}
	for _, badVer := range []string{"", "versions.json", "latest", "LATEST", "v1/2", "../1"} {
		if _, err := ValidateBlobVersion(badVer); err == nil {
			t.Fatalf("expected invalid version %q to fail", badVer)
		}
	}

	// Reject plain text / non-archive
	if _, _, err := ValidateBlobArchive("plugin.zip", []byte("not a zip"), DefaultMaxBlobBytes); err == nil {
		t.Fatal("expected non-archive bytes to be rejected")
	}

	// Reject zip traversal, backslash, leading slash, symlink, and entry count > 500
	badZipTraversal := makeBlobZip(t, map[string]string{"../evil.txt": "bad"}, nil)
	if _, _, err := ValidateBlobArchive("evil.zip", badZipTraversal, DefaultMaxBlobBytes); err == nil {
		t.Fatal("expected zip traversal to be rejected")
	}
	badZipAbs := makeBlobZip(t, map[string]string{"/etc/passwd": "bad"}, nil)
	if _, _, err := ValidateBlobArchive("abs.zip", badZipAbs, DefaultMaxBlobBytes); err == nil {
		t.Fatal("expected zip leading slash to be rejected")
	}
	badZipBackslash := makeBlobZip(t, map[string]string{`a\b.txt`: "bad"}, nil)
	if _, _, err := ValidateBlobArchive("bs.zip", badZipBackslash, DefaultMaxBlobBytes); err == nil {
		t.Fatal("expected zip backslash to be rejected")
	}
	badZipSymlink := makeBlobZip(t, map[string]string{"sym": "/etc/passwd"}, map[string]os.FileMode{"sym": os.ModeSymlink | 0o777})
	if _, _, err := ValidateBlobArchive("sym.zip", badZipSymlink, DefaultMaxBlobBytes); err == nil {
		t.Fatal("expected zip symlink to be rejected")
	}
	manyEntries := make(map[string]string, MaxBlobArchiveEntries+1)
	for i := 0; i <= MaxBlobArchiveEntries; i++ {
		manyEntries[fmt.Sprintf("f_%03d.txt", i)] = "x"
	}
	if _, _, err := ValidateBlobArchive("many.zip", makeBlobZip(t, manyEntries, nil), DefaultMaxBlobBytes); err == nil {
		t.Fatal("expected >500 entries zip to be rejected")
	}

	// Zip bomb check (>60MB uncompressed even when compressed small)
	zeros := strings.Repeat("A", 31*1024*1024)
	bombZip := makeBlobZip(t, map[string]string{"a.txt": zeros, "b.txt": zeros}, nil)
	if _, _, err := ValidateBlobArchive("bomb.zip", bombZip, DefaultMaxBlobBytes); err == nil {
		t.Fatal("expected >60MB uncompressed zip bomb to be rejected")
	}

	// Tar.gz security checks (symlink, traversal, fifo)
	badTarSymlink := makeBlobTarGz(t, []struct {
		name     string
		body     string
		typeflag byte
	}{{name: "link", typeflag: tar.TypeSymlink}})
	if _, _, err := ValidateBlobArchive("sym.tgz", badTarSymlink, DefaultMaxBlobBytes); err == nil {
		t.Fatal("expected tar symlink to be rejected")
	}
	badTarTraversal := makeBlobTarGz(t, []struct {
		name     string
		body     string
		typeflag byte
	}{{name: "../escape", body: "x", typeflag: tar.TypeReg}})
	if _, _, err := ValidateBlobArchive("trav.tgz", badTarTraversal, DefaultMaxBlobBytes); err == nil {
		t.Fatal("expected tar traversal to be rejected")
	}

	// Valid zip & tgz filename normalization
	validZip := makeBlobZip(t, map[string]string{"manifest.json": `{"name":"demo"}`}, nil)
	fnZip, mimeZip, err := ValidateBlobArchive("../my plugin.bin", validZip, DefaultMaxBlobBytes)
	if err != nil || fnZip != "my-plugin.zip" || mimeZip != "application/zip" {
		t.Fatalf("unexpected valid zip normalization: fn=%q mime=%q err=%v", fnZip, mimeZip, err)
	}
	validTgz := makeBlobTarGz(t, []struct {
		name     string
		body     string
		typeflag byte
	}{{name: "./manifest.json", body: `{"name":"demo"}`, typeflag: tar.TypeReg}})
	fnTgz, mimeTgz, err := ValidateBlobArchive("demo.tar.gz", validTgz, DefaultMaxBlobBytes)
	if err != nil || fnTgz != "demo.tar.gz" || mimeTgz != "application/gzip" {
		t.Fatalf("unexpected valid tgz normalization: fn=%q mime=%q err=%v", fnTgz, mimeTgz, err)
	}

	// UploadBlobRelease requires non-nil visitor
	if _, err := svc.UploadBlobRelease("plugin-market", "demo-plugin", "1.0.0", "demo.zip", validZip, "init", "desc", nil, "https://plugin-market.app.example.com"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for nil visitor, got %v", err)
	}

	visitorA := &VisitorIdentity{ID: "v_a", Name: "Alice", Handle: "alice"}
	visitorB := &VisitorIdentity{ID: "v_b", Name: "Bob", Handle: "bob"}

	rel1, err := svc.UploadBlobRelease("plugin-market", "demo-plugin", "1.0.0", "demo.zip", validZip, "Initial release", "My Demo Plugin", visitorA, "https://plugin-market.app.example.com")
	if err != nil {
		t.Fatalf("upload v1.0.0: %v", err)
	}
	if rel1.PackageID != "demo-plugin" || rel1.Version != "1.0.0" || rel1.MIME != "application/zip" || rel1.OwnerID != "v_a" {
		t.Fatalf("unexpected rel1: %+v", rel1)
	}

	// Duplicate version conflict
	if _, err := svc.UploadBlobRelease("plugin-market", "demo-plugin", "1.0.0", "demo.zip", validZip, "dup", "", visitorA, "https://plugin-market.app.example.com"); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected ErrVersionConflict, got %v", err)
	}

	// Visitor B cannot publish to Visitor A's package
	if _, err := svc.UploadBlobRelease("plugin-market", "demo-plugin", "1.1.0", "demo.tgz", validTgz, "hijack", "", visitorB, "https://plugin-market.app.example.com"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden when non-owner uploads to package, got %v", err)
	}

	// Visitor A uploads v1.1.0 -> updates latest_version
	rel2, err := svc.UploadBlobRelease("plugin-market", "demo-plugin", "1.1.0", "demo.tgz", validTgz, "Second release", "", visitorA, "https://plugin-market.app.example.com")
	if err != nil {
		t.Fatalf("upload v1.1.0: %v", err)
	}
	if rel2.MIME != "application/gzip" {
		t.Fatalf("expected application/gzip, got %q", rel2.MIME)
	}

	// CAS GC must retain both blob hashes!
	gcRes, err := svc.RunCASGC(0)
	if err != nil {
		t.Fatalf("RunCASGC: %v", err)
	}
	if gcRes.Deleted != 0 {
		t.Fatalf("expected 0 deleted blobs while blob releases exist, got %+v", gcRes)
	}

	versResp, err := svc.GetBlobPackageVersions("plugin-market", "demo-plugin", "https://plugin-market.app.example.com")
	if err != nil {
		t.Fatalf("GetBlobPackageVersions: %v", err)
	}
	if versResp.Latest != "1.1.0" || len(versResp.Versions) != 2 {
		t.Fatalf("unexpected versions.json: %+v", versResp)
	}

	// Total blob quota enforcement
	svc.ConfigureBlobLimits(1024*1024, int64(len(validZip)+len(validTgz)+5))
	if _, err := svc.UploadBlobRelease("plugin-market", "demo-plugin", "1.2.0", "demo.zip", validZip, "over quota", "", visitorA, ""); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("expected ErrQuotaExceeded, got %v", err)
	}
	svc.ConfigureBlobLimits(DefaultMaxBlobBytes, DefaultMaxBlobTotalBytes)

	// DeleteBlobRelease ownership and latest rollback
	if err := svc.DeleteBlobRelease("plugin-market", "demo-plugin", "1.1.0", nil, visitorB); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for visitorB delete, got %v", err)
	}
	if err := svc.DeleteBlobRelease("plugin-market", "demo-plugin", "1.1.0", nil, visitorA); err != nil {
		t.Fatalf("delete v1.1.0 by owner: %v", err)
	}
	versAfterDel, err := svc.GetBlobPackageVersions("plugin-market", "demo-plugin", "")
	if err != nil {
		t.Fatalf("GetBlobPackageVersions after delete: %v", err)
	}
	if versAfterDel.Latest != "1.0.0" || len(versAfterDel.Versions) != 1 {
		t.Fatalf("expected latest rolled back to 1.0.0, got %+v", versAfterDel)
	}

	// Deleting last release removes package record & allows CAS GC to reclaim
	if err := svc.DeleteBlobRelease("plugin-market", "demo-plugin", "1.0.0", owner, nil); err != nil {
		t.Fatalf("delete last release as tool owner: %v", err)
	}
	if _, err := svc.GetBlobPackageVersions("plugin-market", "demo-plugin", ""); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected sql.ErrNoRows after deleting last release, got %v", err)
	}
	gcAfterDel, err := svc.RunCASGC(0)
	if err != nil {
		t.Fatalf("RunCASGC after deleting releases: %v", err)
	}
	if gcAfterDel.Deleted < 2 {
		t.Fatalf("expected deleted >= 2 orphaned blob files, got %+v", gcAfterDel)
	}

	// Cascade delete via DeleteToolWithOptions
	if _, err := svc.UploadBlobRelease("plugin-market", "cascade-pkg", "0.1.0", "c.zip", validZip, "", "", visitorA, ""); err != nil {
		t.Fatalf("upload cascade-pkg: %v", err)
	}
	if err := svc.DeleteToolWithOptions("plugin-market", owner, true); err != nil {
		t.Fatalf("DeleteToolWithOptions: %v", err)
	}
	pkgCount, _ := svc.App().CountRecords(schema.ColBlobPackages)
	relCount, _ := svc.App().CountRecords(schema.ColBlobReleases)
	if pkgCount != 0 || relCount != 0 {
		t.Fatalf("expected cascade delete of blob packages/releases, remaining pkg=%d rel=%d", pkgCount, relCount)
	}
}

func TestProxyAllowNormalizationAndToolWiring(t *testing.T) {
	svc := newTestService(t)
	owner := &auth.Actor{ID: "u_pa", Email: "pa@example.com", Name: "PA", Role: "user"}

	if _, err := NormalizeProxyAllow([]string{"evil.com"}); err == nil {
		t.Fatal("expected arbitrary domain in proxy_allow to be rejected")
	}
	norm, err := ParseProxyAllowString("github, none, api.github.com/repos/*")
	if err != nil || len(norm) != 1 || norm[0] != ProxyAllowGitHubRepos {
		t.Fatalf("unexpected ParseProxyAllowString result: %v err=%v", norm, err)
	}
	normJSON, err := ParseProxyAllowString(`["github:repos"]`)
	if err != nil || len(normJSON) != 1 || normJSON[0] != ProxyAllowGitHubRepos {
		t.Fatalf("unexpected ParseProxyAllowString JSON result: %v err=%v", normJSON, err)
	}

	tool, _, err := svc.Publish(PublishInput{
		Slug:       "proxy-tool",
		Name:       "Proxy Tool",
		Visibility: "public",
		ProxyAllow: []string{"github"},
		HTMLBytes:  []byte(`<html><body>ok</body></html>`),
		Activate:   true,
	}, owner)
	if err != nil {
		t.Fatalf("publish with proxy_allow: %v", err)
	}
	if len(tool.ProxyAllow) != 1 || tool.ProxyAllow[0] != ProxyAllowGitHubRepos {
		t.Fatalf("expected normalized proxy_allow on ToolDTO, got %+v", tool.ProxyAllow)
	}

	updated, err := svc.UpdateTool("proxy-tool", UpdateToolInput{ProxyAllow: []string{}}, owner)
	if err != nil {
		t.Fatalf("clear proxy_allow: %v", err)
	}
	if len(updated.ProxyAllow) != 0 {
		t.Fatalf("expected empty proxy_allow after clear, got %+v", updated.ProxyAllow)
	}
}

func makeTestWebP(t *testing.T) []byte {
	t.Helper()
	// Standard 1x1 VP8 WebP
	raw, err := base64.StdEncoding.DecodeString("UklGRiQAAABXRUJQVlA4IBgAAAAwAQCdASoBAAEAAwA0JaQAA3AA/vuUAAA=")
	if err != nil {
		t.Fatalf("decode base64 webp: %v", err)
	}
	return raw
}

func makeTestJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 0x23, G: 0x47, B: 0xE5, A: 0xFF})
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func TestCachedCardThumbnailVersionsAndCASGC(t *testing.T) {
	svc := newTestService(t)
	user := &auth.Actor{ID: "u_thumb", Email: "thumb@example.com", Name: "ThumbUser", Role: "user"}
	remixUser := &auth.Actor{ID: "u_remix_thumb", Email: "remix-thumb@example.com", Name: "RemixThumb", Role: "user"}

	// Validation rejects empty, invalid/SVG, and >2MiB payloads
	if _, err := validateAndDetectThumbnailImage(nil); err == nil {
		t.Fatal("expected empty thumbnail to fail")
	}
	if _, err := validateAndDetectThumbnailImage([]byte(`<svg></svg>`)); err == nil {
		t.Fatal("expected SVG thumbnail to fail")
	}
	if _, err := validateAndDetectThumbnailImage(make([]byte, MaxThumbnailBytes+1)); err == nil {
		t.Fatal("expected oversized thumbnail to fail")
	}

	pngBytes := makeTestPNG(t, 160, 100)
	jpegBytes := makeTestJPEG(t, 160, 100)
	webpBytes := makeTestWebP(t)
	if mime, err := validateAndDetectThumbnailImage(jpegBytes); err != nil || mime != "image/jpeg" {
		t.Fatalf("expected jpeg validation pass, got mime=%q err=%v", mime, err)
	}
	if mime, err := validateAndDetectThumbnailImage(webpBytes); err != nil || mime != "image/webp" {
		t.Fatalf("expected webp validation pass, got mime=%q err=%v", mime, err)
	}

	// Publish v1 with PNG thumbnail
	toolV1, verV1, err := svc.Publish(PublishInput{
		Slug:           "thumb-app",
		Name:           "Thumb App",
		Visibility:     "public",
		ThumbnailBytes: pngBytes,
		HTMLBytes:      []byte(`<html><body><h1>v1</h1></body></html>`),
		Activate:       true,
	}, user)
	if err != nil {
		t.Fatalf("publish v1: %v", err)
	}
	if !toolV1.HasCustomThumbnail || len(toolV1.ThumbnailTag) != 8 {
		t.Fatalf("expected ToolDTO thumbnail metadata on v1, got %+v", toolV1)
	}
	if !verV1.HasThumbnail || verV1.ThumbnailTag != toolV1.ThumbnailTag {
		t.Fatalf("expected VersionDTO v1 thumbnail metadata, got %+v", verV1)
	}

	// Publish v2 without explicit thumbnail: v2 has no thumbnail yet, active tool retains v1 thumbnail
	toolV2, verV2, err := svc.Publish(PublishInput{
		Slug:       "thumb-app",
		Name:       "Thumb App",
		Visibility: "public",
		HTMLBytes:  []byte(`<html><body><h1>v2</h1></body></html>`),
		Activate:   true,
	}, user)
	if err != nil {
		t.Fatalf("publish v2: %v", err)
	}
	if verV2.HasThumbnail {
		t.Fatalf("expected v2 VersionDTO to have no thumbnail yet, got %+v", verV2)
	}
	if toolV2.ThumbnailTag != toolV1.ThumbnailTag {
		t.Fatalf("expected active tool thumbnail to remain preserved (%s), got %s", toolV1.ThumbnailTag, toolV2.ThumbnailTag)
	}

	// Set WebP thumbnail explicitly on v2 (active version)
	toolV2Thumb, err := svc.SetToolThumbnail("thumb-app", 2, webpBytes, user)
	if err != nil {
		t.Fatalf("SetToolThumbnail v2: %v", err)
	}
	if !toolV2Thumb.HasCustomThumbnail || len(toolV2Thumb.ThumbnailTag) != 8 || toolV2Thumb.ThumbnailTag == toolV1.ThumbnailTag {
		t.Fatalf("expected updated v2 WebP thumbnail tag, got %+v", toolV2Thumb)
	}

	// Remix preserves active thumbnail
	allowRemix := true
	if _, err := svc.UpdateTool("thumb-app", UpdateToolInput{AllowRemix: &allowRemix}, user); err != nil {
		t.Fatalf("enable remix: %v", err)
	}
	remixedTool, remixedVer, err := svc.RemixTool("thumb-app", RemixInput{
		NewSlug:    "thumb-app-remix",
		Visibility: "public",
	}, remixUser)
	if err != nil {
		t.Fatalf("RemixTool: %v", err)
	}
	if remixedTool.ThumbnailTag != toolV2Thumb.ThumbnailTag || remixedVer.ThumbnailTag != toolV2Thumb.ThumbnailTag {
		t.Fatalf("expected remixed tool/version to inherit thumbnail tag %q, got tool=%q ver=%q",
			toolV2Thumb.ThumbnailTag, remixedTool.ThumbnailTag, remixedVer.ThumbnailTag)
	}
	// Delete remixed tool so CAS GC counts on thumb-app alone remain exact below
	if err := svc.DeleteToolWithOptions("thumb-app-remix", remixUser, true); err != nil {
		t.Fatalf("delete remixed tool: %v", err)
	}

	// Activate v1 rollback automatically restores v1's PNG thumbnail
	rolledBack, err := svc.ActivateVersion("thumb-app", 1, user)
	if err != nil {
		t.Fatalf("ActivateVersion(1): %v", err)
	}
	if rolledBack.ThumbnailTag != toolV1.ThumbnailTag {
		t.Fatalf("expected rollback to v1 to restore thumbnail %q, got %q", toolV1.ThumbnailTag, rolledBack.ThumbnailTag)
	}

	recV1, _, err := svc.GetVersion("thumb-app", 1)
	if err != nil {
		t.Fatalf("GetVersion(1): %v", err)
	}
	_, verV2Rec, err := svc.GetVersion("thumb-app", 2)
	if err != nil {
		t.Fatalf("GetVersion(2): %v", err)
	}
	v1ThumbHash := recV1.GetString("thumbnail_hash")
	v2ThumbHash := verV2Rec.GetString("thumbnail_hash")
	if v1ThumbHash == "" || v2ThumbHash == "" || v1ThumbHash == v2ThumbHash {
		t.Fatalf("expected distinct thumbnail hashes on tool and v2: v1=%q v2=%q", v1ThumbHash, v2ThumbHash)
	}

	// RunCASGC(0) must retain BOTH active v1 and non-active historical v2 thumbnails
	gcBefore, err := svc.RunCASGC(0)
	if err != nil {
		t.Fatalf("RunCASGC before clear: %v", err)
	}
	if gcBefore.Deleted != 0 {
		t.Fatalf("expected 0 deleted blobs while thumbnails are referenced, got %+v", gcBefore)
	}
	if _, err := svc.CAS().GetBytes(v2ThumbHash); err != nil {
		t.Fatalf("expected historical v2 thumbnail blob to survive CAS GC: %v", err)
	}

	// Clear active thumbnail (v1) and historical v2 thumbnail -> CAS GC reclaims both blobs
	cleared, err := svc.ClearToolThumbnail("thumb-app", 0, user)
	if err != nil {
		t.Fatalf("ClearToolThumbnail(0): %v", err)
	}
	if cleared.HasCustomThumbnail || cleared.ThumbnailTag != "" {
		t.Fatalf("expected cleared active thumbnail, got %+v", cleared)
	}
	if _, err := svc.ClearToolThumbnail("thumb-app", 2, user); err != nil {
		t.Fatalf("ClearToolThumbnail(2): %v", err)
	}
	gcAfter, err := svc.RunCASGC(0)
	if err != nil {
		t.Fatalf("RunCASGC after clear: %v", err)
	}
	if gcAfter.Deleted != 2 {
		t.Fatalf("expected 2 thumbnail blobs reclaimed after clearing both versions, got %+v", gcAfter)
	}
}

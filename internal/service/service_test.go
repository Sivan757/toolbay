package service

import (
	"errors"
	"fmt"
	"path/filepath"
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
	if err != nil || len(profiles) != 2 {
		t.Fatalf("list user profiles: len=%d err=%v", len(profiles), err)
	}
	if profiles[0].InvitedByCode != item.Code || profiles[0].EffectiveMaxTools != 4 {
		t.Fatalf("unexpected user profile: %+v", profiles[0])
	}
}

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

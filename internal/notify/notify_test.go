package notify

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/netguard"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/secretbox"
)

func newTestApp(t *testing.T) core.App {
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
		t.Fatalf("ensure base schema: %v", err)
	}
	if err := schema.EnsureNotificationSchema(app); err != nil {
		t.Fatalf("ensure notification schema: %v", err)
	}
	// Ensure idempotent second call succeeds cleanly.
	if err := schema.EnsureNotificationSchema(app); err != nil {
		t.Fatalf("ensure notification schema (2nd): %v", err)
	}
	return app
}

func seedTestWorkspaceSchema(t *testing.T, app core.App) {
	t.Helper()
	// Add workspace_id to tb_tools if not yet added by auth-backend's schema.go.
	toolsCol, err := app.FindCollectionByNameOrId(schema.ColTools)
	if err != nil {
		t.Fatalf("find tb_tools: %v", err)
	}
	if toolsCol.Fields.GetByName("workspace_id") == nil {
		toolsCol.Fields.Add(&core.TextField{Name: "workspace_id", Max: 80})
		if err := app.Save(toolsCol); err != nil {
			t.Fatalf("save tb_tools workspace_id: %v", err)
		}
	}
	if _, err := app.FindCollectionByNameOrId("tb_workspaces"); err != nil {
		wsCol := core.NewBaseCollection("tb_workspaces")
		wsCol.Fields.Add(
			&core.TextField{Name: "slug", Required: true, Max: 64},
			&core.TextField{Name: "name", Required: true, Max: 120},
			&core.SelectField{Name: "kind", Values: []string{"personal", "team"}, MaxSelect: 1, Required: true},
		)
		if err := app.Save(wsCol); err != nil {
			t.Fatalf("save tb_workspaces: %v", err)
		}
	}
	if _, err := app.FindCollectionByNameOrId("tb_workspace_members"); err != nil {
		mCol := core.NewBaseCollection("tb_workspace_members")
		mCol.Fields.Add(
			&core.TextField{Name: "workspace_id", Required: true, Max: 80},
			&core.TextField{Name: "user_id", Required: true, Max: 80},
			&core.SelectField{Name: "role", Values: []string{"owner", "admin", "developer", "viewer"}, MaxSelect: 1, Required: true},
		)
		if err := app.Save(mCol); err != nil {
			t.Fatalf("save tb_workspace_members: %v", err)
		}
	}
}

func createTestWorkspace(t *testing.T, app core.App, slug, name string) string {
	t.Helper()
	col, err := app.FindCollectionByNameOrId("tb_workspaces")
	if err != nil {
		t.Fatalf("find tb_workspaces: %v", err)
	}
	rec := core.NewRecord(col)
	rec.Set("slug", slug)
	rec.Set("name", name)
	rec.Set("kind", "team")
	if err := app.Save(rec); err != nil {
		t.Fatalf("save workspace %s: %v", slug, err)
	}
	return rec.Id
}

type testWorkspaceAccess struct {
	app core.App
}

func (a testWorkspaceAccess) WorkspaceRole(actor *auth.Actor, workspaceID string) (string, error) {
	if actor == nil || a.app == nil || workspaceID == "" {
		return "", nil
	}
	if _, err := a.app.FindCollectionByNameOrId("tb_workspace_members"); err != nil {
		return "", nil
	}
	rec, err := a.app.FindFirstRecordByFilter(
		"tb_workspace_members",
		"workspace_id = {:ws} && user_id = {:uid}",
		dbx.Params{"ws": workspaceID, "uid": actor.ID},
	)
	if err != nil || rec == nil {
		return "", err
	}
	return rec.GetString("role"), nil
}

func (a testWorkspaceAccess) CanViewTool(actor *auth.Actor, toolRec *core.Record) bool {
	if toolRec == nil {
		return false
	}
	if toolRec.GetString("visibility") == "public" {
		return true
	}
	return a.CanManageTool(actor, toolRec)
}

func (a testWorkspaceAccess) CanManageTool(actor *auth.Actor, toolRec *core.Record) bool {
	if actor == nil || toolRec == nil {
		return false
	}
	if actor.IsAdmin {
		return true
	}
	if wsID := toolRec.GetString("workspace_id"); wsID != "" {
		role, _ := a.WorkspaceRole(actor, wsID)
		if role == "owner" || role == "admin" || role == "developer" {
			return true
		}
	}
	ownerID := toolRec.GetString("owner_id")
	return ownerID != "" && ownerID == actor.ID
}

func addTestWorkspaceMember(t *testing.T, app core.App, wsID, userID, role string) {
	t.Helper()
	col, err := app.FindCollectionByNameOrId("tb_workspace_members")
	if err != nil {
		t.Fatalf("find tb_workspace_members: %v", err)
	}
	rec := core.NewRecord(col)
	rec.Set("workspace_id", wsID)
	rec.Set("user_id", userID)
	rec.Set("role", role)
	if err := app.Save(rec); err != nil {
		t.Fatalf("save member: %v", err)
	}
}

func createTestTool(t *testing.T, app core.App, slug, name, ownerID, workspaceID string) *core.Record {
	t.Helper()
	col, err := app.FindCollectionByNameOrId(schema.ColTools)
	if err != nil {
		t.Fatalf("find tb_tools: %v", err)
	}
	rec := core.NewRecord(col)
	rec.Set("slug", slug)
	rec.Set("name", name)
	rec.Set("owner_id", ownerID)
	rec.Set("visibility", "public")
	if col.Fields.GetByName("workspace_id") != nil {
		if workspaceID == "" {
			workspaceID = "ws_test_default"
		}
		rec.Set("workspace_id", workspaceID)
	}
	if err := app.Save(rec); err != nil {
		t.Fatalf("save tool %s: %v", slug, err)
	}
	return rec
}

func seedTestKV(t *testing.T, app core.App, slug, key string, val any) {
	t.Helper()
	col, err := app.FindCollectionByNameOrId(schema.ColKV)
	if err != nil {
		t.Fatalf("find tb_kv: %v", err)
	}
	rec := core.NewRecord(col)
	rec.Set("tool_slug", slug)
	rec.Set("key", key)
	rec.Set("value", val)
	if err := app.Save(rec); err != nil {
		t.Fatalf("save kv %s/%s: %v", slug, key, err)
	}
}

func seedTestRow(t *testing.T, app core.App, slug, table string, data map[string]any) {
	t.Helper()
	col, err := app.FindCollectionByNameOrId(schema.ColRows)
	if err != nil {
		t.Fatalf("find tb_rows: %v", err)
	}
	rec := core.NewRecord(col)
	rec.Set("tool_slug", slug)
	rec.Set("table_name", table)
	rec.Set("data", data)
	if err := app.Save(rec); err != nil {
		t.Fatalf("save row %s/%s: %v", slug, table, err)
	}
}

func TestCryptoAndMasking(t *testing.T) {
	box, err := secretbox.New("super-secret-master-key-0123456789")
	if err != nil {
		t.Fatalf("secretbox.New: %v", err)
	}
	otherBox, err := secretbox.New("different-secret-key-9876543210")
	if err != nil {
		t.Fatalf("secretbox.New other: %v", err)
	}

	orig := map[string]any{
		"webhook_url": "https://open.feishu.cn/open-apis/bot/v2/hook/9a8b7c6d-1234-5678-abcd-ef0123456789",
		"sign_secret": "feishu-sign-secret-xyz",
	}

	enc1, err := box.EncryptJSON(orig)
	if err != nil {
		t.Fatalf("EncryptJSON #1: %v", err)
	}
	enc2, err := box.EncryptJSON(orig)
	if err != nil {
		t.Fatalf("EncryptJSON #2: %v", err)
	}
	if !secretbox.IsEncrypted(enc1) || !strings.HasPrefix(enc1, "enc:v1:") {
		t.Fatalf("expected enc:v1: prefix, got %q", enc1)
	}
	if enc1 == enc2 {
		t.Fatal("expected random nonces to produce distinct ciphertexts")
	}

	// Verify wire format uses base64.RawStdEncoding without '=' padding.
	if strings.Contains(enc1, "=") {
		t.Fatalf("expected RawStdEncoding without padding, got %q", enc1)
	}
	rawBytes, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(enc1, "enc:v1:"))
	if err != nil {
		t.Fatalf("decode wire bytes: %v", err)
	}
	if len(rawBytes) < 12+16 {
		t.Fatalf("unexpected short wire payload: %d bytes", len(rawBytes))
	}

	var decoded map[string]any
	if err := box.DecryptJSON(enc1, &decoded); err != nil {
		t.Fatalf("DecryptJSON: %v", err)
	}
	if decoded["webhook_url"] != orig["webhook_url"] || decoded["sign_secret"] != orig["sign_secret"] {
		t.Fatalf("decrypted payload mismatch: got %+v want %+v", decoded, orig)
	}

	// Wrong key must fail.
	if _, err := otherBox.Decrypt(enc1); err == nil {
		t.Fatal("expected wrong secret to fail decryption")
	}

	// Tampered ciphertext must fail authentication tag verification.
	rawBytes[len(rawBytes)-1] ^= 0xFF
	tampered := "enc:v1:" + base64.RawStdEncoding.EncodeToString(rawBytes)
	if _, err := box.Decrypt(tampered); err == nil {
		t.Fatal("expected tampered ciphertext to fail GCM authentication")
	}

	// Invalid prefix must fail.
	if _, err := box.Decrypt("plain:abc"); err == nil {
		t.Fatal("expected non-enc:v1: prefix to fail")
	}

	// Masking rules per ADR-0002 §4.2.
	feishuMasked := secretbox.MaskFeishuWebhookURL("https://open.feishu.cn/open-apis/bot/v2/hook/9a8b7c6d-1234-5678-abcd-ef0123456789?foo=bar")
	if want := "https://open.feishu.cn/open-apis/bot/v2/hook/••••6789"; feishuMasked != want {
		t.Fatalf("MaskFeishuWebhookURL = %q, want %q", feishuMasked, want)
	}
	genericMasked := secretbox.MaskURL("https://hooks.example.com:8443/secret/path?token=123")
	if want := "https://hooks.example.com:8443/••••"; genericMasked != want {
		t.Fatalf("MaskURL = %q, want %q", genericMasked, want)
	}
}

type fakeResolver struct {
	ips []net.IPAddr
	err error
}

func (f fakeResolver) LookupIPAddr(_ context.Context, _ string) ([]net.IPAddr, error) {
	return f.ips, f.err
}

func TestSSRFProtection(t *testing.T) {
	blockedIPs := []string{
		"127.0.0.1",
		"127.255.255.254",
		"::1",
		"10.0.0.1",
		"172.16.0.1",
		"172.31.255.254",
		"192.168.3.179",
		"169.254.169.254", // cloud metadata
		"fe80::1",
		"100.64.0.1", // CGNAT
		"100.127.255.254",
		"fc00::1", // IPv6 ULA
		"fd12:3456:789a::1",
		"0.0.0.0",
		"0.1.2.3",
		"::",
		"224.0.0.1",
		"::ffff:127.0.0.1",
		"::ffff:192.168.1.5",
	}
	for _, s := range blockedIPs {
		ip := net.ParseIP(s)
		if !netguard.IsBlockedIP(ip) {
			t.Errorf("expected IP %s to be blocked", s)
		}
	}

	allowedIPs := []string{
		"180.127.36.12", // open.feishu.cn public range
		"1.1.1.1",
		"8.8.8.8",
		"2606:4700:4700::1111",
	}
	for _, s := range allowedIPs {
		ip := net.ParseIP(s)
		if netguard.IsBlockedIP(ip) {
			t.Errorf("expected public IP %s to be allowed", s)
		}
	}

	// URL validation with allowPrivate=false.
	badURLs := []string{
		"",
		"ftp://example.com/hook",
		"https://user:pass@example.com/hook",
		"http://localhost:6080/api",
		"http://sub.localhost/hook",
		"http://internal.local/hook",
		"http://metadata.internal/latest",
		"http://127.0.0.1:8080/hook",
		"http://192.168.3.179/hook",
		"http://169.254.169.254/latest/meta-data/",
		"http://100.64.1.2/hook",
		"http://[::1]:8080/hook",
		"http://[fd00::1]/hook",
	}
	for _, u := range badURLs {
		if _, err := ValidateOutboundURL(u, false); !errors.Is(err, ErrValidation) {
			t.Errorf("expected ValidateOutboundURL(%q, false) to fail with ErrValidation, got %v", u, err)
		}
	}
	if _, err := ValidateOutboundURL("https://hooks.example.com/notify", false); err != nil {
		t.Fatalf("expected public URL to pass: %v", err)
	}

	// Feishu domain allowlist validation.
	if _, err := ValidateFeishuWebhookURL("https://open.feishu.cn/open-apis/bot/v2/hook/abc-1234", false); err != nil {
		t.Fatalf("expected official feishu URL to pass: %v", err)
	}
	if _, err := ValidateFeishuWebhookURL("https://open.larksuite.com/open-apis/bot/v2/hook/abc-1234", false); err != nil {
		t.Fatalf("expected official lark URL to pass: %v", err)
	}
	for _, badFeishu := range []string{
		"http://open.feishu.cn/open-apis/bot/v2/hook/abc-1234",
		"https://open.feishu.cn/open-apis/bot/v2/hook/",
		"https://evil.example.com/open-apis/bot/v2/hook/abc-1234",
		"https://127.0.0.1/open-apis/bot/v2/hook/abc-1234",
	} {
		if _, err := ValidateFeishuWebhookURL(badFeishu, false); !errors.Is(err, ErrValidation) {
			t.Errorf("expected ValidateFeishuWebhookURL(%q, false) to fail, got %v", badFeishu, err)
		}
	}
	// Even with allowPrivate=true, arbitrary non-loopback domains are rejected for feishu_webhook.
	if _, err := ValidateFeishuWebhookURL("https://evil.example.com/hook/123", true); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected non-feishu non-loopback host to still fail when allowPrivate=true, got %v", err)
	}

	// DNS rebinding / mixed public+private resolution MUST be rejected at dial time.
	dialFn := netguard.SafeDialContext(&net.Dialer{Timeout: time.Second}, fakeResolver{
		ips: []net.IPAddr{
			{IP: net.ParseIP("1.1.1.1")},
			{IP: net.ParseIP("192.168.3.179")},
		},
	})
	if _, err := dialFn(context.Background(), "tcp", "rebind.example.com:443"); err == nil || !strings.Contains(err.Error(), "blocked private") {
		t.Fatalf("expected DNS rebinding mixed IP dial to be blocked, got %v", err)
	}
}

func TestFeishuWebhookAdapterSignAndPayloads(t *testing.T) {
	ts := time.Date(2026, 12, 15, 2, 30, 0, 0, time.UTC) // 10:30 Asia/Shanghai
	secret := "my-feishu-bot-secret"

	// Independent reference calculation of Feishu Bot v2 HMAC-SHA256 signature.
	mac := hmac.New(sha256.New, []byte(fmt.Sprintf("%d\n%s", ts.Unix(), secret)))
	wantSign := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	if got := GenFeishuSign(secret, ts.Unix()); got != wantSign {
		t.Fatalf("GenFeishuSign = %q, want %q", got, wantSign)
	}

	// 1. Interactive card with @all and action link button.
	cardPayload := BuildFeishuPayload(RenderedMessage{
		Format:     "card",
		Title:      "🍱 拼好饭提醒 · 周二",
		Body:       "今天（2026-12-15）记得及时登记拼好饭哦！",
		LinkURL:    "https://toolbay-app.platform.zealwon.com/t/meal/",
		LinkText:   "立即打开拼好饭",
		MentionAll: true,
		Timestamp:  ts,
	}, secret)

	if cardPayload["msg_type"] != "interactive" {
		t.Fatalf("expected interactive card msg_type, got %v", cardPayload["msg_type"])
	}
	if cardPayload["timestamp"] != strconv.FormatInt(ts.Unix(), 10) || cardPayload["sign"] != wantSign {
		t.Fatalf("unexpected signature fields: ts=%v sign=%v", cardPayload["timestamp"], cardPayload["sign"])
	}
	rawCard, err := marshalJSONNoEscape(cardPayload)
	if err != nil {
		t.Fatalf("marshalJSONNoEscape card: %v", err)
	}
	cardJSON := string(rawCard)
	if !strings.Contains(cardJSON, `<at id=all></at>`) {
		t.Fatalf("expected card mention_all tag, got %s", cardJSON)
	}
	if !strings.Contains(cardJSON, `"url":"https://toolbay-app.platform.zealwon.com/t/meal/"`) ||
		!strings.Contains(cardJSON, `"content":"立即打开拼好饭"`) {
		t.Fatalf("expected card action button, got %s", cardJSON)
	}

	// 2. Plain text with @all.
	textPayload := BuildFeishuPayload(RenderedMessage{
		Format:     "text",
		Title:      "提醒",
		Body:       "开饭了",
		LinkURL:    "https://toolbay-app.platform.zealwon.com/t/meal/",
		MentionAll: true,
		Timestamp:  ts,
	}, "")
	if _, hasSign := textPayload["sign"]; hasSign {
		t.Fatal("expected no sign field when sign_secret is empty")
	}
	textContent := textPayload["content"].(map[string]any)["text"].(string)
	if !strings.Contains(textContent, `<at user_id="all">所有人</at>`) || !strings.Contains(textContent, "https://toolbay-app.platform.zealwon.com/t/meal/") {
		t.Fatalf("unexpected text content: %q", textContent)
	}

	// 3. Markdown (Feishu post) with @all and link.
	postPayload := BuildFeishuPayload(RenderedMessage{
		Format:     "markdown",
		Title:      "日报",
		Body:       "第一行\n第二行",
		LinkURL:    "https://toolbay-app.platform.zealwon.com/t/meal/",
		LinkText:   "查看详情",
		MentionAll: true,
		Timestamp:  ts,
	}, "")
	if postPayload["msg_type"] != "post" {
		t.Fatalf("expected post msg_type, got %v", postPayload["msg_type"])
	}
	rawPost, _ := json.Marshal(postPayload)
	if !strings.Contains(string(rawPost), `"tag":"at"`) || !strings.Contains(string(rawPost), `"tag":"a"`) {
		t.Fatalf("expected at and a tags in post payload: %s", string(rawPost))
	}

	// 4. Feishu business response validation & non-retryable codes.
	adapter := &FeishuWebhookAdapter{}
	cases := []struct {
		name      string
		status    int
		body      string
		wantOK    bool
		wantRetry bool
	}{
		{"v2_ok", http.StatusOK, `{"code":0,"msg":"success"}`, true, false},
		{"legacy_ok", http.StatusOK, `{"StatusCode":0,"StatusMessage":"success"}`, true, false},
		{"bad_sign_no_retry", http.StatusOK, `{"code":19021,"msg":"sign match fail"}`, false, false},
		{"http_500_retryable", http.StatusInternalServerError, `internal error`, false, true},
		{"http_400_no_retry", http.StatusBadRequest, `bad request`, false, false},
		{"http_302_no_retry", http.StatusFound, ``, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.status == http.StatusFound {
					http.Redirect(w, r, "http://127.0.0.1:1/blocked", http.StatusFound)
					return
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			client := netguard.NewSafeHTTPClient(5*time.Second, true)
			res := adapter.Send(context.Background(), client, map[string]any{
				"webhook_url": srv.URL,
				"sign_secret": secret,
			}, RenderedMessage{
				Format:    "card",
				Title:     "Test",
				Body:      "Body",
				Timestamp: ts,
			})
			if res.Success != tc.wantOK || res.Retryable != tc.wantRetry {
				t.Fatalf("case %s: got ok=%v retry=%v err=%q; want ok=%v retry=%v",
					tc.name, res.Success, res.Retryable, res.Error, tc.wantOK, tc.wantRetry)
			}
		})
	}

	// 5. Reserved feishu_app_bot adapter returns ErrNotImplemented.
	appBot := &FeishuAppBotAdapter{}
	if _, _, err := appBot.ValidateAndNormalize(map[string]any{}, nil, true); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("expected ErrNotImplemented for feishu_app_bot, got %v", err)
	}
}

func TestCronParserAndSchedulerIdempotency(t *testing.T) {
	// 1. Meal Mon/Tue/Thu 10:30 Asia/Shanghai schedule verification.
	sched, loc, normTZ, err := ValidateCronExpression("30 10 * * 1,2,4", "Asia/Shanghai")
	if err != nil {
		t.Fatalf("ValidateCronExpression: %v", err)
	}
	if normTZ != "Asia/Shanghai" {
		t.Fatalf("unexpected normTZ %q", normTZ)
	}

	// Mon 2026-12-14 10:29:30 +08:00 -> Mon 2026-12-14 10:30:00 +08:00 (02:30:00Z).
	t1 := time.Date(2026, 12, 14, 10, 29, 30, 0, loc)
	n1 := sched.Next(t1, loc)
	if got, want := n1.UTC().Format(time.RFC3339), "2026-12-14T02:30:00Z"; got != want {
		t.Fatalf("n1 = %s, want %s", got, want)
	}
	// After Mon 10:30 -> Tue 2026-12-15 10:30 +08:00.
	n2 := sched.Next(n1, loc)
	if got, want := n2.UTC().Format(time.RFC3339), "2026-12-15T02:30:00Z"; got != want {
		t.Fatalf("n2 = %s, want %s", got, want)
	}
	// After Tue 10:30 -> skips Wed, hits Thu 2026-12-17 10:30 +08:00.
	n3 := sched.Next(n2, loc)
	if got, want := n3.UTC().Format(time.RFC3339), "2026-12-17T02:30:00Z"; got != want {
		t.Fatalf("n3 = %s, want %s", got, want)
	}
	// After Thu 10:30 -> skips Fri/Sat/Sun, hits Mon 2026-12-21 10:30 +08:00.
	n4 := sched.Next(n3, loc)
	if got, want := n4.UTC().Format(time.RFC3339), "2026-12-21T02:30:00Z"; got != want {
		t.Fatalf("n4 = %s, want %s", got, want)
	}

	// 2. Sunday 7 == 0 == SUN, step & range parsing, named weekdays/months.
	sunSched, err := ParseCron("0 8 * * 7")
	if err != nil {
		t.Fatalf("ParseCron sunday=7: %v", err)
	}
	sat := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC) // Saturday
	nextSun := sunSched.Next(sat, time.UTC)
	if nextSun.Weekday() != time.Sunday || nextSun.Format("2006-01-02 15:04") != "2026-12-20 08:00" {
		t.Fatalf("unexpected sunday next: %v (%s)", nextSun, nextSun.Weekday())
	}

	if _, err := ParseCron("*/15 9-17/2 * jan,jun mon-fri"); err != nil {
		t.Fatalf("expected complex valid cron to parse: %v", err)
	}

	// 3. Invalid cron expressions and invalid timezones.
	for _, bad := range []string{
		"",
		"* * * *",
		"0 * * * * *",
		"60 * * * *",
		"0 24 * * *",
		"0 0 32 * *",
		"0 0 * 13 *",
		"0 0 * * 8",
		"*/0 * * * *",
		"10-5 * * * *",
		"0 0 31 2 *", // Feb 31 never exists
	} {
		if _, _, _, err := ValidateCronExpression(bad, "Asia/Shanghai"); !errors.Is(err, ErrValidation) {
			t.Errorf("expected ValidateCronExpression(%q) to fail, got %v", bad, err)
		}
	}
	if _, _, _, err := ValidateCronExpression("30 10 * * *", "Mars/Olympus"); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected invalid timezone to fail, got %v", err)
	}
	if _, _, _, err := ValidateCronExpression("30 10 * * *", "Local"); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected Local timezone to be rejected, got %v", err)
	}

	// 4. End-to-end scheduler idempotency & missed-run grace window (> 5m skip).
	app := newTestApp(t)
	owner := &auth.Actor{ID: "u1", Email: "u1@example.com", Name: "Owner"}
	createTestTool(t, app, "meal", "拼好饭", owner.ID, "")

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":0,"msg":"success"}`))
	}))
	defer srv.Close()

	svc := NewService(app, ServiceOptions{
		Secret:               "test-secret-0123456789abcdef012345",
		AllowPrivateWebhooks: true,
		Access:               testWorkspaceAccess{app: app},
		RetryBackoffs:        []time.Duration{5 * time.Millisecond, 10 * time.Millisecond},
		ToolURLBuilder: func(slug string) string {
			return "https://toolbay-app.platform.zealwon.com/t/" + slug + "/"
		},
	})
	svc.Start(context.Background())
	defer svc.Stop()

	conn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "拼好饭群机器人",
		Scope:        "user",
		ProviderType: ProviderTypeFeishuWebhook,
		Config:       map[string]any{"webhook_url": srv.URL},
	}, owner)
	if err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}

	rule, err := svc.CreateRule("meal", CreateRuleInput{
		Name:         "拼好饭定时提醒",
		ConnectionID: conn.ID,
		TriggerType:  "cron",
		CronExpr:     "30 10 * * 1,2,4",
		Timezone:     "Asia/Shanghai",
		Template: NotifyTemplate{
			Format:   "card",
			Title:    "拼好饭提醒",
			Body:     "记得点餐 {{app.url}}",
			LinkURL:  "{{app.url}}",
			LinkText: "打开拼好饭",
		},
	}, owner)
	if err != nil {
		t.Fatalf("CreateRule: %v", err)
	}

	// Force rule due at Monday 2026-12-14 02:30:00Z (10:30 +08:00).
	scheduledDue := time.Date(2026, 12, 14, 2, 30, 0, 0, time.UTC)
	ruleRec, err := app.FindRecordById(schema.ColNotifyRules, rule.ID)
	if err != nil {
		t.Fatalf("find rule: %v", err)
	}
	ruleRec.Set("next_run_at", scheduledDue.Format(time.RFC3339))
	if err := app.Save(ruleRec); err != nil {
		t.Fatalf("save forced next_run_at: %v", err)
	}

	// Tick at +2m (within 5-minute grace window) -> must execute ONCE and advance next_run_at to Tuesday.
	svc.ProcessDueCronRules(context.Background(), scheduledDue.Add(2*time.Minute))
	// Immediate second tick 15s later -> MUST be idempotent no-op!
	svc.ProcessDueCronRules(context.Background(), scheduledDue.Add(2*time.Minute+15*time.Second))

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && hits.Load() < 1 {
		time.Sleep(15 * time.Millisecond)
	}
	// Give workers a brief moment to confirm no duplicate delivery occurs.
	time.Sleep(80 * time.Millisecond)
	if got := hits.Load(); got != 1 {
		t.Fatalf("expected exactly 1 delivery for due cron run, got %d", got)
	}

	reloaded, err := app.FindRecordById(schema.ColNotifyRules, rule.ID)
	if err != nil {
		t.Fatalf("reload rule: %v", err)
	}
	if got, want := reloaded.GetString("next_run_at"), "2026-12-15T02:30:00Z"; got != want {
		t.Fatalf("advanced next_run_at = %q, want %q", got, want)
	}
	if reloaded.GetString("last_run_at") == "" {
		t.Fatal("expected last_run_at to be persisted after due cron run")
	}

	// Simulate outage > 5m: set next_run_at back to Tue 02:30Z, tick at Tue 03:00Z (+30m).
	tueDue := time.Date(2026, 12, 15, 2, 30, 0, 0, time.UTC)
	reloaded.Set("next_run_at", tueDue.Format(time.RFC3339))
	if err := app.Save(reloaded); err != nil {
		t.Fatalf("save tue due: %v", err)
	}
	svc.ProcessDueCronRules(context.Background(), tueDue.Add(30*time.Minute))
	time.Sleep(80 * time.Millisecond)
	if got := hits.Load(); got != 1 {
		t.Fatalf("missed window (>5m) must NOT send outbound HTTP request, hits=%d", got)
	}

	reloaded2, _ := app.FindRecordById(schema.ColNotifyRules, rule.ID)
	if got, want := reloaded2.GetString("next_run_at"), "2026-12-17T02:30:00Z"; got != want {
		t.Fatalf("missed run should advance next_run_at to Thursday %q, got %q", want, got)
	}
	if reloaded2.GetString("last_status") != "skipped" || reloaded2.GetString("last_error") != "missed_window_exceeded" {
		t.Fatalf("unexpected missed-run rule status: status=%q err=%q", reloaded2.GetString("last_status"), reloaded2.GetString("last_error"))
	}

	deliveries, err := svc.ListDeliveries("meal", rule.ID, 10, owner)
	if err != nil {
		t.Fatalf("ListDeliveries: %v", err)
	}
	foundMissed := false
	for _, d := range deliveries {
		if d.Status == "skipped" && d.Error == "missed_window_exceeded" && d.TriggerSource == "cron" {
			foundMissed = true
		}
	}
	if !foundMissed {
		t.Fatalf("expected skipped missed_window_exceeded delivery log, got %+v", deliveries)
	}
}

func TestMealDynamicWeekdayConditionAndTemplate(t *testing.T) {
	app := newTestApp(t)
	owner := &auth.Actor{ID: "u1", Email: "u1@example.com", Name: "Owner"}
	createTestTool(t, app, "meal", "拼好饭", owner.ID, "")

	// Seed live meal-shaped KV and orders table.
	seedTestKV(t, app, "meal", "config", map[string]any{
		"days": []int{1, 2, 4}, // Mon, Tue, Thu
	})
	seedTestKV(t, app, "meal", "defaults", map[string]any{
		"group":   "whazkzmnb056hiu",
		"members": 10,
	})
	seedTestRow(t, app, "meal", "orders", map[string]any{"member": "张三", "dish": "黄焖鸡", "group": "whazkzmnb056hiu"})
	seedTestRow(t, app, "meal", "orders", map[string]any{"member": "李四", "dish": "猪脚饭", "group": "whazkzmnb056hiu"})
	seedTestRow(t, app, "meal", "orders", map[string]any{"member": "王五", "dish": "轻食沙拉", "group": "other"})

	loc, _, err := LoadTimezone("Asia/Shanghai")
	if err != nil {
		t.Fatalf("LoadTimezone: %v", err)
	}

	// Verify LoadDataContext auto-loads condition KV ("config") even if kv_keys only lists "defaults".
	dcSpec := &NotifyDataContext{
		KVKeys: []string{"defaults"},
		TableSummary: &NotifyTableSummarySpec{
			Table: "orders",
			Where: map[string]string{"group": "whazkzmnb056hiu"},
			Limit: 5,
		},
	}
	dataVals, err := LoadDataContext(app, "meal", dcSpec, "config")
	if err != nil {
		t.Fatalf("LoadDataContext: %v", err)
	}
	if dataVals.TableCount != 2 {
		t.Fatalf("expected 2 filtered orders, got %d", dataVals.TableCount)
	}
	if !strings.Contains(dataVals.TableSummary, "张三") || !strings.Contains(dataVals.TableSummary, "黄焖鸡") || strings.Contains(dataVals.TableSummary, "王五") {
		t.Fatalf("unexpected table summary: %q", dataVals.TableSummary)
	}

	cond := &NotifyCondition{
		Kind: "kv_contains_today_weekday",
		Key:  "config",
		Path: "days",
	}

	// Mon/Tue/Thu in Asia/Shanghai match; Wed/Fri/Sat/Sun skip.
	dayChecks := []struct {
		date time.Time
		want bool
	}{
		{time.Date(2026, 12, 14, 10, 30, 0, 0, loc), true},  // Mon (1)
		{time.Date(2026, 12, 15, 10, 30, 0, 0, loc), true},  // Tue (2)
		{time.Date(2026, 12, 16, 10, 30, 0, 0, loc), false}, // Wed (3)
		{time.Date(2026, 12, 17, 10, 30, 0, 0, loc), true},  // Thu (4)
		{time.Date(2026, 12, 18, 10, 30, 0, 0, loc), false}, // Fri (5)
		{time.Date(2026, 12, 19, 10, 30, 0, 0, loc), false}, // Sat (6)
		{time.Date(2026, 12, 20, 10, 30, 0, 0, loc), false}, // Sun (7)
	}
	for _, dc := range dayChecks {
		ok, reason := EvaluateCondition(cond, dataVals, dc.date, loc)
		if ok != dc.want {
			t.Errorf("date %s (%s): EvaluateCondition=%v (reason=%q), want %v",
				dc.date.Format("2006-01-02"), dc.date.Weekday(), ok, reason, dc.want)
		}
	}

	// Verify string weekday names ("mon", "sun") and Sunday 0/7 both work.
	sunDate := time.Date(2026, 12, 20, 10, 30, 0, 0, loc)
	for _, rawDays := range []any{[]any{7.0}, []any{0.0}, []any{"sun"}, []any{"周日"}} {
		ok, _ := EvaluateCondition(
			&NotifyCondition{Kind: "kv_contains_today_weekday", Key: "config", Path: "days"},
			&DataContextValues{KV: map[string]any{"config": map[string]any{"days": rawDays}}},
			sunDate,
			loc,
		)
		if !ok {
			t.Errorf("expected Sunday to match %v", rawDays)
		}
	}

	// Verify kv_equals & row_count_gt conditions.
	if ok, _ := EvaluateCondition(&NotifyCondition{Kind: "kv_equals", Key: "defaults", Path: "members", Expected: 10}, dataVals, dayChecks[0].date, loc); !ok {
		t.Fatal("expected kv_equals members==10 to pass")
	}
	if ok, _ := EvaluateCondition(&NotifyCondition{Kind: "row_count_gt", Threshold: 1}, dataVals, dayChecks[0].date, loc); !ok {
		t.Fatal("expected row_count_gt(1) with count=2 to pass")
	}
	if ok, _ := EvaluateCondition(&NotifyCondition{Kind: "row_count_gt", Threshold: 2}, dataVals, dayChecks[0].date, loc); ok {
		t.Fatal("expected row_count_gt(2) with count=2 to skip")
	}

	// Verify safe placeholder template rendering & injection immunity.
	rendered := RenderTemplate(NotifyTemplate{
		Format:     "card",
		Title:      "🍱 {{app.name}}提醒 · {{now.weekday}}",
		Body:       "日期 {{now.date}} {{now.time}} | 默认群 {{kv.defaults.group}} ({{kv.defaults.members}}人) | 已登记 {{table.count}} 条\n{{table.summary}}\n恶意尝试 {{printf \"%s\" .}} {{unknown.var}}",
		LinkURL:    "{{app.url}}",
		LinkText:   "打开 {{app.slug}}",
		MentionAll: false,
	}, RenderVars{
		DeliveryID:    "ntf_test",
		RuleID:        "r1",
		ToolID:        "t1",
		ToolSlug:      "meal",
		ToolName:      "拼好饭",
		ToolURL:       "https://toolbay-app.platform.zealwon.com/t/meal/",
		TriggerSource: "cron",
		Now:           time.Date(2026, 12, 15, 2, 30, 0, 0, time.UTC),
		Loc:           loc,
		Data:          dataVals,
	})

	if rendered.Title != "🍱 拼好饭提醒 · 周二" {
		t.Fatalf("unexpected rendered title: %q", rendered.Title)
	}
	if rendered.LinkURL != "https://toolbay-app.platform.zealwon.com/t/meal/" || rendered.LinkText != "打开 meal" {
		t.Fatalf("unexpected rendered link: url=%q text=%q", rendered.LinkURL, rendered.LinkText)
	}
	if !strings.Contains(rendered.Body, "2026-12-15 10:30") ||
		!strings.Contains(rendered.Body, "whazkzmnb056hiu (10人)") ||
		!strings.Contains(rendered.Body, "已登记 2 条") ||
		!strings.Contains(rendered.Body, "黄焖鸡") {
		t.Fatalf("unexpected rendered body: %q", rendered.Body)
	}
	// Non-whitelisted Go template syntax must never be evaluated.
	if !strings.Contains(rendered.Body, `{{printf "%s" .}}`) {
		t.Fatalf("expected non-matching syntax to remain literal text (never executed), got %q", rendered.Body)
	}

	// Unsafe interpolated LinkURL (e.g. javascript:) is stripped after rendering.
	unsafeLink := RenderTemplate(NotifyTemplate{
		Format:  "card",
		Title:   "T",
		Body:    "B",
		LinkURL: "{{kv.evil.url}}",
	}, RenderVars{
		Data: &DataContextValues{
			KV: map[string]any{"evil": map[string]any{"url": "javascript:alert(1)"}},
		},
	})
	if unsafeLink.LinkURL != "" {
		t.Fatalf("expected javascript: link_url to be stripped, got %q", unsafeLink.LinkURL)
	}

	// Execute cron job on Wednesday -> must skip via kv_contains_today_weekday with zero HTTP calls.
	var wedHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wedHits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":0,"msg":"success"}`))
	}))
	defer srv.Close()

	svc := NewService(app, ServiceOptions{
		Secret:               "test-secret-0123456789abcdef012345",
		AllowPrivateWebhooks: true,
		Access:               testWorkspaceAccess{app: app},
		ToolURLBuilder:       func(slug string) string { return "https://toolbay-app.platform.zealwon.com/t/" + slug + "/" },
	})
	conn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "Meal Bot",
		Scope:        "user",
		ProviderType: ProviderTypeFeishuWebhook,
		Config:       map[string]any{"webhook_url": srv.URL, "sign_secret": "meal-sec"},
	}, owner)
	if err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}
	rule, err := svc.CreateRule("meal", CreateRuleInput{
		Name:         "动态开饭提醒",
		ConnectionID: conn.ID,
		TriggerType:  "cron",
		CronExpr:     "30 10 * * *",
		Timezone:     "Asia/Shanghai",
		DataContext:  dcSpec,
		Condition:    cond,
		Template: NotifyTemplate{
			Format:   "card",
			Title:    "🍱 {{app.name}}提醒 · {{now.weekday}}",
			Body:     "当前已登记：{{table.count}} 条",
			LinkURL:  "{{app.url}}",
			LinkText: "立即打开拼好饭",
		},
	}, owner)
	if err != nil {
		t.Fatalf("CreateRule dynamic meal: %v", err)
	}

	// Override clock to Wednesday 2026-12-16 10:30 Asia/Shanghai and run with respectCondition=true -> skipped!
	svc.clockFunc = func() time.Time { return time.Date(2026, 12, 16, 2, 30, 0, 0, time.UTC) }
	skipDeliv, err := svc.TestRuleWithOptions("meal", rule.ID, owner, true)
	if err != nil {
		t.Fatalf("TestRuleWithOptions(respectCondition=true): %v", err)
	}
	if skipDeliv.Status != "skipped" || wedHits.Load() != 0 {
		t.Fatalf("expected skipped on Wednesday with 0 HTTP hits, got deliv=%+v hits=%d", skipDeliv, wedHits.Load())
	}

	// Default manual test (respectCondition=false) bypasses skip condition so devs can verify delivery on any day!
	okDeliv, err := svc.TestRule("meal", rule.ID, owner)
	if err != nil {
		t.Fatalf("TestRule: %v", err)
	}
	if okDeliv.Status != "success" || wedHits.Load() != 1 {
		t.Fatalf("expected manual test to send regardless of weekday, got deliv=%+v hits=%d", okDeliv, wedHits.Load())
	}

	// Verify PATCH with explicit JSON null clears condition and data_context cleanly.
	var patchIn UpdateRuleInput
	if err := json.Unmarshal([]byte(`{"condition":null,"data_context":null}`), &patchIn); err != nil {
		t.Fatalf("unmarshal null patch: %v", err)
	}
	updatedRule, err := svc.UpdateRule("meal", rule.ID, patchIn, owner)
	if err != nil {
		t.Fatalf("UpdateRule clear condition/data_context: %v", err)
	}
	if updatedRule.Condition != nil || updatedRule.DataContext != nil {
		t.Fatalf("expected explicit JSON null to clear condition & data_context, got cond=%+v dc=%+v", updatedRule.Condition, updatedRule.DataContext)
	}
}

func TestEndToEndConnectionsRulesEventsRetriesAndRBAC(t *testing.T) {
	app := newTestApp(t)
	seedTestWorkspaceSchema(t, app)

	admin := &auth.Actor{ID: "admin1", Email: "admin@zealwon.com", Name: "Admin", Role: "admin", IsAdmin: true}
	wsOwner := &auth.Actor{ID: "u_owner", Email: "owner@zealwon.com", Name: "WS Owner"}
	wsDev := &auth.Actor{ID: "u_dev", Email: "dev@zealwon.com", Name: "WS Dev"}
	wsViewer := &auth.Actor{ID: "u_viewer", Email: "viewer@zealwon.com", Name: "WS Viewer"}
	outsider := &auth.Actor{ID: "u_other", Email: "other@zealwon.com", Name: "Outsider"}

	wsID := createTestWorkspace(t, app, "team-alpha", "Alpha Team")
	addTestWorkspaceMember(t, app, wsID, wsOwner.ID, "owner")
	addTestWorkspaceMember(t, app, wsID, wsDev.ID, "developer")
	addTestWorkspaceMember(t, app, wsID, wsViewer.ID, "viewer")

	toolRec := createTestTool(t, app, "meal", "拼好饭", wsOwner.ID, wsID)
	seedTestRow(t, app, "meal", "orders", map[string]any{"member": "Alice", "dish": "牛肉面"})

	// 1. Mock Feishu endpoint verifying HMAC signature & payload.
	var (
		feishuMu       sync.Mutex
		feishuPayloads []map[string]any
	)
	feishuSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var p map[string]any
		_ = json.Unmarshal(raw, &p)
		feishuMu.Lock()
		feishuPayloads = append(feishuPayloads, p)
		feishuMu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":0,"msg":"success"}`))
	}))
	defer feishuSrv.Close()

	// 2. Mock generic webhook server testing 503 retry -> 200 success & HMAC verification.
	var (
		genericAttempts atomic.Int32
		genericMu       sync.Mutex
		genericSigs     []string
		genericBodies   [][]byte
		genericTS       []string
		genericCustom   []string
	)
	genericSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := genericAttempts.Add(1)
		body, _ := io.ReadAll(r.Body)
		if n <= 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("temporary upstream outage"))
			return
		}
		genericMu.Lock()
		genericSigs = append(genericSigs, r.Header.Get("X-ToolBay-Signature"))
		genericTS = append(genericTS, r.Header.Get("X-ToolBay-Timestamp"))
		genericCustom = append(genericCustom, r.Header.Get("X-Custom-Team"))
		genericBodies = append(genericBodies, body)
		genericMu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer genericSrv.Close()

	// 3. Mock 400 server verifying NO retries on HTTP 4xx.
	var badReqHits atomic.Int32
	badReqSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		badReqHits.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad payload"}`))
	}))
	defer badReqSrv.Close()

	svc := NewService(app, ServiceOptions{
		Secret:               "master-secret-0123456789abcdef0123",
		AllowPrivateWebhooks: true,
		Access:               testWorkspaceAccess{app: app},
		RetryBackoffs:        []time.Duration{5 * time.Millisecond, 10 * time.Millisecond},
		ToolURLBuilder: func(slug string) string {
			return "https://toolbay-app.platform.zealwon.com/t/" + slug + "/"
		},
	})
	svc.Start(context.Background())
	defer svc.Stop()

	// --- RBAC checks for Connections ---
	// Non-admin cannot create platform connection.
	if _, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "Platform Bot",
		Scope:        "platform",
		ProviderType: ProviderTypeFeishuWebhook,
		Config:       map[string]any{"webhook_url": feishuSrv.URL},
	}, wsOwner); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for non-admin platform connection, got %v", err)
	}
	// Developer cannot create workspace connection.
	if _, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "Dev WS Bot",
		Scope:        "workspace",
		WorkspaceID:  "team-alpha",
		ProviderType: ProviderTypeFeishuWebhook,
		Config:       map[string]any{"webhook_url": feishuSrv.URL},
	}, wsDev); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for developer workspace connection create, got %v", err)
	}

	// Platform admin creates platform connection.
	platConn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "平台默认通知",
		Scope:        "platform",
		ProviderType: ProviderTypeGenericWebhook,
		Config: map[string]any{
			"url":            genericSrv.URL + "/hook",
			"secret":         "plat-hmac-secret",
			"custom_headers": map[string]any{"X-Custom-Team": "alpha"},
		},
	}, admin)
	if err != nil {
		t.Fatalf("create platform conn: %v", err)
	}
	if platConn.ConfigPreview["has_secret"] != true {
		t.Fatalf("expected has_secret=true in preview: %+v", platConn.ConfigPreview)
	}

	// Workspace owner creates workspace Feishu connection by slug ("team-alpha").
	wsConn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "Alpha 拼好饭群",
		Scope:        "workspace",
		WorkspaceID:  "team-alpha",
		ProviderType: ProviderTypeFeishuWebhook,
		Config: map[string]any{
			"webhook_url": feishuSrv.URL + "/open-apis/bot/v2/hook/secret-token-9988",
			"sign_secret": "initial-feishu-secret",
		},
	}, wsOwner)
	if err != nil {
		t.Fatalf("create workspace conn: %v", err)
	}
	if wsConn.WorkspaceID != wsID {
		t.Fatalf("expected resolved workspace_id=%q, got %q", wsID, wsConn.WorkspaceID)
	}
	if wsConn.ConfigPreview["has_sign_secret"] != true {
		t.Fatalf("expected has_sign_secret=true, got %+v", wsConn.ConfigPreview)
	}

	// Personal connection created by outsider must NOT be visible to wsDev.
	outsiderConn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "Outsider Personal",
		Scope:        "user",
		ProviderType: ProviderTypeGenericWebhook,
		Config:       map[string]any{"url": badReqSrv.URL},
	}, outsider)
	if err != nil {
		t.Fatalf("create outsider conn: %v", err)
	}

	// ListConnections for wsDev sees platConn (can_manage=false) and wsConn (can_manage=false), NOT outsiderConn.
	devConns, err := svc.ListConnections(wsDev, "", "")
	if err != nil {
		t.Fatalf("ListConnections(wsDev): %v", err)
	}
	if len(devConns) != 2 {
		t.Fatalf("expected wsDev to see 2 connections (platform + workspace), got %d: %+v", len(devConns), devConns)
	}
	for _, c := range devConns {
		if c.ID == outsiderConn.ID {
			t.Fatal("wsDev must not see outsider's user connection")
		}
		if c.CanManage {
			t.Fatalf("wsDev should have can_manage=false for %s", c.ID)
		}
	}

	// PATCH workspace connection omitting sign_secret MUST preserve existing encrypted sign_secret!
	newName := "Alpha 拼好饭群 (已更新)"
	patchedConn, err := svc.UpdateConnection(wsConn.ID, UpdateConnectionInput{
		Name: &newName,
		Config: map[string]any{
			"webhook_url": feishuSrv.URL + "/open-apis/bot/v2/hook/secret-token-9988",
			"sign_secret": "", // empty -> preserve existing
		},
	}, wsOwner)
	if err != nil {
		t.Fatalf("UpdateConnection preserve secret: %v", err)
	}
	if patchedConn.Name != newName || patchedConn.ConfigPreview["has_sign_secret"] != true {
		t.Fatalf("expected preserved sign_secret after PATCH, got %+v", patchedConn)
	}

	// Sync TestConnection verifies signature using preserved "initial-feishu-secret".
	testConnDeliv, err := svc.TestConnection(wsConn.ID, wsOwner)
	if err != nil {
		t.Fatalf("TestConnection: %v", err)
	}
	if testConnDeliv.Status != "success" || testConnDeliv.TriggerSource != "connection_test" {
		t.Fatalf("unexpected TestConnection delivery: %+v", testConnDeliv)
	}
	feishuMu.Lock()
	if len(feishuPayloads) != 1 {
		feishuMu.Unlock()
		t.Fatalf("expected 1 feishu test payload, got %d", len(feishuPayloads))
	}
	tsNum, _ := strconv.ParseInt(fmt.Sprint(feishuPayloads[0]["timestamp"]), 10, 64)
	if feishuPayloads[0]["sign"] != GenFeishuSign("initial-feishu-secret", tsNum) {
		feishuMu.Unlock()
		t.Fatalf("preserved feishu sign_secret mismatch in TestConnection payload: %+v", feishuPayloads[0])
	}
	feishuMu.Unlock()

	// Developer binds workspace connection to tool rule (allowed per ADR-0002 §2.2),
	// but CANNOT bind outsider's personal connection.
	if _, err := svc.CreateRule("meal", CreateRuleInput{
		Name:         "Forbidden Bind",
		ConnectionID: outsiderConn.ID,
		TriggerType:  "cron",
		CronExpr:     "0 9 * * *",
		Template:     NotifyTemplate{Format: "text", Body: "hi"},
	}, wsDev); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden binding outsider connection, got %v", err)
	}

	// Viewer cannot create rules.
	if _, err := svc.CreateRule("meal", CreateRuleInput{
		Name:         "Viewer Forbidden",
		ConnectionID: wsConn.ID,
		TriggerType:  "cron",
		CronExpr:     "0 9 * * *",
		Template:     NotifyTemplate{Format: "text", Body: "hi"},
	}, wsViewer); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for viewer creating rule, got %v", err)
	}

	// Developer creates a cron Feishu rule on meal.
	feishuRule, err := svc.CreateRule("meal", CreateRuleInput{
		Name:         "拼好饭提醒",
		ConnectionID: wsConn.ID,
		TriggerType:  "cron",
		CronExpr:     "30 10 * * 1,2,4",
		Timezone:     "Asia/Shanghai",
		DataContext:  &NotifyDataContext{TableSummary: &NotifyTableSummarySpec{Table: "orders", Limit: 5}},
		Template: NotifyTemplate{
			Format:     "card",
			Title:      "🍱 {{app.name}}点餐",
			Body:       "已登记 {{table.count}} 份\n{{table.summary}}",
			LinkURL:    "{{app.url}}",
			LinkText:   "立即打开拼好饭",
			MentionAll: true,
		},
	}, wsDev)
	if err != nil {
		t.Fatalf("CreateRule(wsDev): %v", err)
	}

	// DELETE connection while bound to rule MUST return ErrConflict (HTTP 409).
	if err := svc.DeleteConnection(wsConn.ID, wsOwner); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict deleting bound connection, got %v", err)
	}

	// Sync TestRule delivers card with table summary and link.
	ruleTestDeliv, err := svc.TestRule("meal", feishuRule.ID, wsDev)
	if err != nil {
		t.Fatalf("TestRule: %v", err)
	}
	if ruleTestDeliv.Status != "success" || !strings.Contains(ruleTestDeliv.RenderedExcerpt, "牛肉面") {
		t.Fatalf("unexpected TestRule delivery: %+v", ruleTestDeliv)
	}

	// Viewer CAN view delivery logs, outsider CANNOT!
	viewerLogs, err := svc.ListDeliveries("meal", "", 20, wsViewer)
	if err != nil || len(viewerLogs) == 0 {
		t.Fatalf("expected workspace viewer to read deliveries, got len=%d err=%v", len(viewerLogs), err)
	}
	if _, err := svc.ListDeliveries("meal", "", 20, outsider); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected outsider to get ErrForbidden on ListDeliveries, got %v", err)
	}

	// --- Event Trigger + Event Filter + 5xx Retry + HMAC Signature ---
	eventRule, err := svc.CreateRule("meal", CreateRuleInput{
		Name:         "新订单通知",
		ConnectionID: platConn.ID,
		TriggerType:  "event",
		Events:       []string{"row.created"},
		EventFilter:  map[string]string{"table_name": "orders"},
		Template: NotifyTemplate{
			Format: "text",
			Title:  "新订单 · {{event.table}}",
			Body:   "成员 {{event.row.data.member}} 点了 {{event.row.data.dish}}",
		},
	}, wsDev)
	if err != nil {
		t.Fatalf("CreateRule event: %v", err)
	}

	// Non-matching table should NOT fire.
	svc.EmitEvent(toolRec.Id, "meal", "row.created", map[string]any{
		"table": "audit_logs",
		"row":   map[string]any{"data": map[string]any{"member": "Ignored"}},
	})
	// Matching table fires -> 2x HTTP 503 then 1x HTTP 200 (3 attempts total)!
	svc.EmitEvent(toolRec.Id, "meal", "row.created", map[string]any{
		"table": "orders",
		"row":   map[string]any{"data": map[string]any{"member": "Bob", "dish": "麻辣烫"}},
	})

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		genericMu.Lock()
		n := len(genericBodies)
		genericMu.Unlock()
		if n >= 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	if got := genericAttempts.Load(); got != 3 {
		t.Fatalf("expected 3 attempts (2 retries on 503 + 1 success), got %d", got)
	}
	genericMu.Lock()
	if len(genericBodies) != 1 {
		genericMu.Unlock()
		t.Fatalf("expected 1 successful generic delivery, got %d", len(genericBodies))
	}
	tsVal, _ := strconv.ParseInt(genericTS[0], 10, 64)
	wantGenericSig := SignGenericPayload("plat-hmac-secret", tsVal, genericBodies[0])
	if genericSigs[0] != wantGenericSig {
		genericMu.Unlock()
		t.Fatalf("generic HMAC mismatch: got %s want %s", genericSigs[0], wantGenericSig)
	}
	if genericCustom[0] != "alpha" {
		genericMu.Unlock()
		t.Fatalf("expected custom header X-Custom-Team=alpha, got %q", genericCustom[0])
	}
	if !strings.Contains(string(genericBodies[0]), "Bob") || !strings.Contains(string(genericBodies[0]), "麻辣烫") {
		genericMu.Unlock()
		t.Fatalf("unexpected generic event payload: %s", string(genericBodies[0]))
	}
	genericMu.Unlock()

	// Wait briefly for DB delivery record write and verify attempts == 3.
	var evDeliv *NotifyDeliveryDTO
	for i := 0; i < 40; i++ {
		logs, _ := svc.ListDeliveries("meal", eventRule.ID, 5, wsDev)
		if len(logs) > 0 {
			evDeliv = &logs[0]
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if evDeliv == nil || evDeliv.Status != "success" || evDeliv.Attempts != 3 {
		t.Fatalf("expected event delivery success with 3 attempts, got %+v", evDeliv)
	}

	// --- HTTP 400 Non-Retryable Event Check ---
	badConn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "Bad 400 Endpoint",
		Scope:        "workspace",
		WorkspaceID:  wsID,
		ProviderType: ProviderTypeGenericWebhook,
		Config:       map[string]any{"url": badReqSrv.URL},
	}, wsOwner)
	if err != nil {
		t.Fatalf("create badConn: %v", err)
	}
	badRule, err := svc.CreateRule("meal", CreateRuleInput{
		Name:         "400 No Retry Rule",
		ConnectionID: badConn.ID,
		TriggerType:  "event",
		Events:       []string{"kv.updated"},
		Template:     NotifyTemplate{Format: "text", Body: "kv changed"},
	}, wsDev)
	if err != nil {
		t.Fatalf("create badRule: %v", err)
	}
	svc.EmitEvent(toolRec.Id, "meal", "kv.updated", map[string]any{"key": "config"})
	for i := 0; i < 40; i++ {
		logs, _ := svc.ListDeliveries("meal", badRule.ID, 5, wsDev)
		if len(logs) > 0 {
			if logs[0].Status != "failed" || logs[0].Attempts != 1 || logs[0].StatusCode != http.StatusBadRequest {
				t.Fatalf("expected 1 failed attempt on HTTP 400 without retry, got %+v", logs[0])
			}
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if got := badReqHits.Load(); got != 1 {
		t.Fatalf("expected HTTP 400 to hit server exactly once (no retries), got %d", got)
	}

	// --- Quota Cap (MaxRulesPerTool = 10) ---
	// Already have 3 rules on meal; create 7 more to reach 10, then 11th must fail with ErrQuotaExceeded.
	for i := 0; i < MaxRulesPerTool-3; i++ {
		if _, err := svc.CreateRule("meal", CreateRuleInput{
			Name:         fmt.Sprintf("Extra Rule %d", i),
			ConnectionID: wsConn.ID,
			TriggerType:  "event",
			Events:       []string{"tool.published"},
			Template:     NotifyTemplate{Format: "text", Body: "published"},
		}, wsDev); err != nil {
			t.Fatalf("create extra rule %d: %v", i, err)
		}
	}
	if _, err := svc.CreateRule("meal", CreateRuleInput{
		Name:         "Rule 11 Over Quota",
		ConnectionID: wsConn.ID,
		TriggerType:  "event",
		Events:       []string{"tool.published"},
		Template:     NotifyTemplate{Format: "text", Body: "over quota"},
	}, wsDev); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("expected ErrQuotaExceeded on 11th rule, got %v", err)
	}

	// --- Delivery Log Pruning (keep newest 100 per tool) ---
	for i := 0; i < 105; i++ {
		svc.recordDelivery(deliveryLogInput{
			RuleID:        feishuRule.ID,
			ConnectionID:  wsConn.ID,
			ToolID:        toolRec.Id,
			ToolSlug:      "meal",
			DeliveryID:    fmt.Sprintf("ntf_prune_%03d", i),
			TriggerSource: "manual_test",
			Status:        "success",
		})
	}
	delivCount, err := app.CountRecords(schema.ColNotifyDeliveries, dbx.HashExp{"tool_id": toolRec.Id})
	if err != nil {
		t.Fatalf("count deliveries: %v", err)
	}
	if delivCount != MaxDeliveriesPerTool {
		t.Fatalf("expected deliveries pruned to %d, got %d", MaxDeliveriesPerTool, delivCount)
	}

	// --- Cascade Delete & Unbound Connection Deletion ---
	svc.DeleteToolNotifications(toolRec.Id)
	ruleCount, _ := app.CountRecords(schema.ColNotifyRules, dbx.HashExp{"tool_id": toolRec.Id})
	delivCountAfter, _ := app.CountRecords(schema.ColNotifyDeliveries, dbx.HashExp{"tool_id": toolRec.Id})
	if ruleCount != 0 || delivCountAfter != 0 {
		t.Fatalf("expected cascade delete to remove all rules and deliveries, got rules=%d delivs=%d", ruleCount, delivCountAfter)
	}
	// Now wsConn has 0 bound rules and can be deleted cleanly.
	if err := svc.DeleteConnection(wsConn.ID, wsOwner); err != nil {
		t.Fatalf("expected unbound DeleteConnection to succeed, got %v", err)
	}
}

func TestListConnectionsWorkspaceFiltering(t *testing.T) {
	app := newTestApp(t)
	seedTestWorkspaceSchema(t, app)

	admin := &auth.Actor{ID: "admin1", Email: "admin@zealwon.com", Name: "Admin", Role: "admin", IsAdmin: true}
	wsOwner := &auth.Actor{ID: "u_owner", Email: "owner@zealwon.com", Name: "Owner"}
	wsDev := &auth.Actor{ID: "u_dev", Email: "dev@zealwon.com", Name: "Dev"}
	outsider := &auth.Actor{ID: "u_other", Email: "other@zealwon.com", Name: "Other"}

	wsA := createTestWorkspace(t, app, "team-alpha", "Alpha Team")
	wsB := createTestWorkspace(t, app, "team-beta", "Beta Team")
	addTestWorkspaceMember(t, app, wsA, wsOwner.ID, "owner")
	addTestWorkspaceMember(t, app, wsA, wsDev.ID, "developer")
	addTestWorkspaceMember(t, app, wsB, wsOwner.ID, "owner")
	addTestWorkspaceMember(t, app, wsB, wsDev.ID, "developer")

	svc := NewService(app, ServiceOptions{
		Secret:               "filter-test-secret-0123456789abcdef",
		AllowPrivateWebhooks: true,
		Access:               testWorkspaceAccess{app: app},
	})

	platConn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "Platform Bot",
		Scope:        "platform",
		ProviderType: ProviderTypeGenericWebhook,
		Config:       map[string]any{"url": "http://127.0.0.1:9999/plat"},
	}, admin)
	if err != nil {
		t.Fatalf("create platConn: %v", err)
	}
	devPersonalConn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "Dev Personal",
		Scope:        "user",
		ProviderType: ProviderTypeGenericWebhook,
		Config:       map[string]any{"url": "http://127.0.0.1:9999/dev"},
	}, wsDev)
	if err != nil {
		t.Fatalf("create devPersonalConn: %v", err)
	}
	outsiderPersonalConn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "Outsider Personal",
		Scope:        "user",
		ProviderType: ProviderTypeGenericWebhook,
		Config:       map[string]any{"url": "http://127.0.0.1:9999/outsider"},
	}, outsider)
	if err != nil {
		t.Fatalf("create outsiderPersonalConn: %v", err)
	}
	wsAConn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "Alpha Bot",
		Scope:        "workspace",
		WorkspaceID:  wsA,
		ProviderType: ProviderTypeGenericWebhook,
		Config:       map[string]any{"url": "http://127.0.0.1:9999/wsa"},
	}, wsOwner)
	if err != nil {
		t.Fatalf("create wsAConn: %v", err)
	}
	wsBConn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "Beta Bot",
		Scope:        "workspace",
		WorkspaceID:  wsB,
		ProviderType: ProviderTypeGenericWebhook,
		Config:       map[string]any{"url": "http://127.0.0.1:9999/wsb"},
	}, wsOwner)
	if err != nil {
		t.Fatalf("create wsBConn: %v", err)
	}

	// 1. ListConnections(actor, "", wsA) MUST include user + platform + wsA connections,
	//    while excluding wsB and outsider's personal connections.
	usableInA, err := svc.ListConnections(wsDev, "", wsA)
	if err != nil {
		t.Fatalf("ListConnections(wsDev, \"\", wsA): %v", err)
	}
	gotIDs := make(map[string]bool, len(usableInA))
	for _, c := range usableInA {
		gotIDs[c.ID] = true
	}
	if len(usableInA) != 3 || !gotIDs[platConn.ID] || !gotIDs[devPersonalConn.ID] || !gotIDs[wsAConn.ID] {
		t.Fatalf("ListConnections(wsDev, \"\", wsA) = %+v; want exact set {plat, devPersonal, wsA}", usableInA)
	}
	if gotIDs[wsBConn.ID] || gotIDs[outsiderPersonalConn.ID] {
		t.Fatalf("ListConnections(wsDev, \"\", wsA) leaked excluded connections: %+v", usableInA)
	}

	// Same query by workspace slug ("team-alpha").
	usableBySlug, err := svc.ListConnections(wsDev, "", "team-alpha")
	if err != nil || len(usableBySlug) != 3 {
		t.Fatalf("ListConnections(wsDev, \"\", team-alpha) got len=%d err=%v", len(usableBySlug), err)
	}

	// 2. ListConnections(actor, "workspace", wsA) MUST return ONLY wsA workspace-scoped connections.
	onlyWsA, err := svc.ListConnections(wsDev, "workspace", wsA)
	if err != nil {
		t.Fatalf("ListConnections(wsDev, \"workspace\", wsA): %v", err)
	}
	if len(onlyWsA) != 1 || onlyWsA[0].ID != wsAConn.ID {
		t.Fatalf("ListConnections(wsDev, \"workspace\", wsA) = %+v; want only wsAConn", onlyWsA)
	}
}

func TestWorkspaceScopedAdminTokenIsolation(t *testing.T) {
	app := newTestApp(t)
	seedTestWorkspaceSchema(t, app)

	unscopedAdmin := &auth.Actor{
		ID:      "admin1",
		Email:   "admin@zealwon.com",
		Name:    "Admin",
		Role:    "admin",
		IsAdmin: true,
	}
	wsOwner := &auth.Actor{ID: "u_owner", Email: "owner@zealwon.com", Name: "Owner"}

	wsA := createTestWorkspace(t, app, "ws-a", "Workspace A")
	wsB := createTestWorkspace(t, app, "ws-b", "Workspace B")
	addTestWorkspaceMember(t, app, wsA, wsOwner.ID, "owner")
	addTestWorkspaceMember(t, app, wsB, wsOwner.ID, "owner")

	createTestTool(t, app, "app-a", "App A", wsOwner.ID, wsA)
	createTestTool(t, app, "app-b", "App B", wsOwner.ID, wsB)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	svc := NewService(app, ServiceOptions{
		Secret:               "scoped-admin-secret-0123456789abcde",
		AllowPrivateWebhooks: true,
		Access:               testWorkspaceAccess{app: app},
	})

	platConn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "Platform Shared",
		Scope:        "platform",
		ProviderType: ProviderTypeGenericWebhook,
		Config:       map[string]any{"url": srv.URL + "/plat"},
	}, unscopedAdmin)
	if err != nil {
		t.Fatalf("create platConn: %v", err)
	}
	wsAConn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "WS-A Channel",
		Scope:        "workspace",
		WorkspaceID:  wsA,
		ProviderType: ProviderTypeGenericWebhook,
		Config:       map[string]any{"url": srv.URL + "/wsa"},
	}, wsOwner)
	if err != nil {
		t.Fatalf("create wsAConn: %v", err)
	}
	wsBConn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "WS-B Channel",
		Scope:        "workspace",
		WorkspaceID:  wsB,
		ProviderType: ProviderTypeGenericWebhook,
		Config:       map[string]any{"url": srv.URL + "/wsb"},
	}, wsOwner)
	if err != nil {
		t.Fatalf("create wsBConn: %v", err)
	}
	otherUserConn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "Owner Personal",
		Scope:        "user",
		ProviderType: ProviderTypeGenericWebhook,
		Config:       map[string]any{"url": srv.URL + "/user"},
	}, wsOwner)
	if err != nil {
		t.Fatalf("create otherUserConn: %v", err)
	}

	// Admin API token strictly restricted to wsA.
	scopedAdmin := &auth.Actor{
		ID:          "admin1",
		Email:       "admin@zealwon.com",
		Name:        "Admin",
		Role:        "admin",
		IsAdmin:     true,
		ViaToken:    true,
		TokenScopes: []string{"*"},
		WorkspaceID: wsA,
	}

	// 1. Platform connection mutations MUST be forbidden for workspace-scoped admin token.
	if _, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "Illegal Platform",
		Scope:        "platform",
		ProviderType: ProviderTypeGenericWebhook,
		Config:       map[string]any{"url": srv.URL},
	}, scopedAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden creating platform conn with ws-scoped admin token, got %v", err)
	}
	newName := "Hijacked"
	if _, err := svc.UpdateConnection(platConn.ID, UpdateConnectionInput{Name: &newName}, scopedAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden updating platform conn with ws-scoped admin token, got %v", err)
	}
	if err := svc.DeleteConnection(platConn.ID, scopedAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden deleting platform conn with ws-scoped admin token, got %v", err)
	}
	if _, err := svc.TestConnection(platConn.ID, scopedAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden testing platform conn with ws-scoped admin token, got %v", err)
	}

	// 2. Cross-workspace (wsB) & other user's personal connections MUST be forbidden.
	if _, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "Illegal WS-B",
		Scope:        "workspace",
		WorkspaceID:  wsB,
		ProviderType: ProviderTypeGenericWebhook,
		Config:       map[string]any{"url": srv.URL},
	}, scopedAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden creating wsB conn with wsA-scoped admin token, got %v", err)
	}
	if _, err := svc.UpdateConnection(wsBConn.ID, UpdateConnectionInput{Name: &newName}, scopedAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden updating wsB conn with wsA-scoped admin token, got %v", err)
	}
	if _, err := svc.UpdateConnection(otherUserConn.ID, UpdateConnectionInput{Name: &newName}, scopedAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden updating another user's personal conn with wsA-scoped admin token, got %v", err)
	}
	if _, err := svc.ListConnections(scopedAdmin, "", wsB); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden listing wsB connections with wsA-scoped admin token, got %v", err)
	}

	// ListConnections without ws filter returns ONLY platform (can_manage=false) and wsA (can_manage=true).
	visible, err := svc.ListConnections(scopedAdmin, "", "")
	if err != nil {
		t.Fatalf("ListConnections(scopedAdmin): %v", err)
	}
	if len(visible) != 2 {
		t.Fatalf("expected scopedAdmin to see exactly 2 connections (plat + wsA), got %d: %+v", len(visible), visible)
	}
	for _, c := range visible {
		if c.ID == wsBConn.ID || c.ID == otherUserConn.ID {
			t.Fatalf("scopedAdmin must not see wsB or otherUser connections: %+v", c)
		}
		if c.ID == platConn.ID && c.CanManage {
			t.Fatal("scopedAdmin must have can_manage=false on platform connection")
		}
		if c.ID == wsAConn.ID && !c.CanManage {
			t.Fatal("scopedAdmin should have can_manage=true on wsA connection")
		}
	}

	// 3. Cross-workspace tool operations MUST be forbidden even when s.access == nil.
	if _, err := svc.CreateRule("app-b", CreateRuleInput{
		Name:         "Illegal Rule on B",
		ConnectionID: platConn.ID,
		TriggerType:  "cron",
		CronExpr:     "0 9 * * *",
		Template:     NotifyTemplate{Format: "text", Body: "hi"},
	}, scopedAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden creating rule on app-b with wsA-scoped admin token, got %v", err)
	}
	if _, _, err := svc.ListRules("app-b", scopedAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden listing rules on app-b with wsA-scoped admin token, got %v", err)
	}
	if _, err := svc.ListDeliveries("app-b", "", 10, scopedAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden listing deliveries on app-b with wsA-scoped admin token, got %v", err)
	}
	if _, err := svc.CreateRule("app-a", CreateRuleInput{
		Name:         "Cross-WS Bind",
		ConnectionID: wsBConn.ID,
		TriggerType:  "cron",
		CronExpr:     "0 9 * * *",
		Template:     NotifyTemplate{Format: "text", Body: "hi"},
	}, scopedAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden binding wsBConn to app-a with wsA-scoped admin token, got %v", err)
	}

	// 4. In-scope workspace (wsA) operations succeed normally.
	if _, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "Allowed WS-A Conn",
		Scope:        "workspace",
		WorkspaceID:  wsA,
		ProviderType: ProviderTypeGenericWebhook,
		Config:       map[string]any{"url": srv.URL + "/ok"},
	}, scopedAdmin); err != nil {
		t.Fatalf("expected wsA-scoped admin token to create wsA connection, got %v", err)
	}
	ruleA, err := svc.CreateRule("app-a", CreateRuleInput{
		Name:         "Allowed Rule on A",
		ConnectionID: wsAConn.ID,
		TriggerType:  "cron",
		CronExpr:     "0 9 * * *",
		Template:     NotifyTemplate{Format: "text", Body: "hello wsA"},
	}, scopedAdmin)
	if err != nil {
		t.Fatalf("expected wsA-scoped admin token to create rule on app-a, got %v", err)
	}
	if _, err := svc.TestRule("app-a", ruleA.ID, scopedAdmin); err != nil {
		t.Fatalf("expected wsA-scoped admin token to test rule on app-a, got %v", err)
	}
	if delivs, err := svc.ListDeliveries("app-a", ruleA.ID, 10, scopedAdmin); err != nil || len(delivs) != 1 {
		t.Fatalf("expected wsA-scoped admin token to list app-a deliveries, got len=%d err=%v", len(delivs), err)
	}
}

func TestTomorrowWeekdayConditionPlaceholdersAndWhereFilter(t *testing.T) {
	app := newTestApp(t)
	owner := &auth.Actor{ID: "u1", Email: "u1@example.com", Name: "Owner"}
	createTestTool(t, app, "meal", "拼好饭", owner.ID, "")

	seedTestKV(t, app, "meal", "config", map[string]any{
		"days": []int{1, 2, 4}, // Mon, Tue, Thu
	})
	seedTestKV(t, app, "meal", "defaults", map[string]any{
		"group": "g1",
	})
	seedTestRow(t, app, "meal", "orders", map[string]any{"member": "周日甲", "dish": "拌面", "day": "2026-12-13", "group": "g1"})
	seedTestRow(t, app, "meal", "orders", map[string]any{"member": "周一甲", "dish": "黄焖鸡", "day": "2026-12-14", "group": "g1"})
	seedTestRow(t, app, "meal", "orders", map[string]any{"member": "周一乙", "dish": "猪脚饭", "day": "2026-12-14", "group": "g1"})
	seedTestRow(t, app, "meal", "orders", map[string]any{"member": "周一丙", "dish": "牛肉面", "day": "2026-12-14", "group": "other"})
	seedTestRow(t, app, "meal", "orders", map[string]any{"member": "周二甲", "dish": "轻食沙拉", "day": "2026-12-15", "group": "g1"})

	loc, _, err := LoadTimezone("Asia/Shanghai")
	if err != nil {
		t.Fatalf("LoadTimezone: %v", err)
	}

	// 1. ValidateCondition accepts kv_contains_tomorrow_weekday and rejects missing/invalid keys.
	validCond, err := ValidateCondition(&NotifyCondition{
		Kind: "kv_contains_tomorrow_weekday",
		Key:  "config",
		Path: "days",
	}, nil)
	if err != nil {
		t.Fatalf("ValidateCondition(kv_contains_tomorrow_weekday): %v", err)
	}
	if validCond.Kind != "kv_contains_tomorrow_weekday" || validCond.Key != "config" || validCond.Path != "days" {
		t.Fatalf("unexpected normalized condition: %+v", validCond)
	}
	if _, err := ValidateCondition(&NotifyCondition{Kind: "kv_contains_tomorrow_weekday", Key: ""}, nil); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for empty key, got %v", err)
	}

	// 2. EvaluateCondition for config.days: [1, 2, 4] -> matches Sun->Mon, Mon->Tue, Wed->Thu; skips Tue/Thu/Fri/Sat.
	kvData := &DataContextValues{
		KV: map[string]any{
			"config": map[string]any{"days": []any{1.0, 2.0, 4.0}},
		},
	}
	dayChecks := []struct {
		now  time.Time
		want bool
	}{
		{time.Date(2026, 12, 13, 17, 0, 0, 0, loc), true},  // Sun -> Mon (1)
		{time.Date(2026, 12, 14, 17, 0, 0, 0, loc), true},  // Mon -> Tue (2)
		{time.Date(2026, 12, 15, 17, 0, 0, 0, loc), false}, // Tue -> Wed (3)
		{time.Date(2026, 12, 16, 17, 0, 0, 0, loc), true},  // Wed -> Thu (4)
		{time.Date(2026, 12, 17, 17, 0, 0, 0, loc), false}, // Thu -> Fri (5)
		{time.Date(2026, 12, 18, 17, 0, 0, 0, loc), false}, // Fri -> Sat (6)
		{time.Date(2026, 12, 19, 17, 0, 0, 0, loc), false}, // Sat -> Sun (7)
	}
	for _, tc := range dayChecks {
		ok, reason := EvaluateCondition(validCond, kvData, tc.now, loc)
		if ok != tc.want {
			t.Errorf("now=%s (%s): EvaluateCondition=%v (reason=%q), want %v",
				tc.now.Format("2006-01-02"), tc.now.Weekday(), ok, reason, tc.want)
		}
		if !tc.want && !strings.Contains(reason, "tomorrow (") {
			t.Errorf("expected skip reason to mention tomorrow weekday, got %q", reason)
		}
	}

	// Cross-timezone boundary check: 2026-12-14 17:00 UTC is 2026-12-15 01:00 Asia/Shanghai (Tue -> tomorrow Wed -> skip).
	utcCross := time.Date(2026, 12, 14, 17, 0, 0, 0, time.UTC)
	if ok, reason := EvaluateCondition(validCond, kvData, utcCross, loc); ok {
		t.Fatalf("expected UTC 2026-12-14 17:00 (Shanghai Tue) to skip because tomorrow in Shanghai is Wed, got ok=true reason=%q", reason)
	}

	// 3. {{tomorrow.date}} and {{tomorrow.weekday}} rendering across TZ & year boundaries.
	renderedCrossTZ := RenderTemplate(NotifyTemplate{
		Format: "card",
		Title:  "明天 {{tomorrow.date}}（{{tomorrow.weekday}}）",
		Body:   "今天 {{now.date}}（{{now.weekday}}），预点明天 {{tomorrow.date}}（{{tomorrow.weekday}}）",
	}, RenderVars{
		Now: utcCross, // 2026-12-15 01:00 +08:00 (Tue) -> tomorrow is 2026-12-16 (Wed)
		Loc: loc,
	})
	if renderedCrossTZ.Title != "明天 2026-12-16（周三）" {
		t.Fatalf("cross-TZ rendered title = %q, want %q", renderedCrossTZ.Title, "明天 2026-12-16（周三）")
	}
	if renderedCrossTZ.Body != "今天 2026-12-15（周二），预点明天 2026-12-16（周三）" {
		t.Fatalf("cross-TZ rendered body = %q", renderedCrossTZ.Body)
	}

	renderedNewYear := RenderTemplate(NotifyTemplate{
		Format: "text",
		Title:  "{{tomorrow.date}} {{tomorrow.weekday}}",
		Body:   "{{now.date}} -> {{tomorrow.date}}",
	}, RenderVars{
		Now: time.Date(2026, 12, 31, 15, 30, 0, 0, time.UTC), // 2026-12-31 23:30 +08:00 (Thu) -> 2027-01-01 (Fri)
		Loc: loc,
	})
	if renderedNewYear.Title != "2027-01-01 周五" || renderedNewYear.Body != "2026-12-31 -> 2027-01-01" {
		t.Fatalf("year-rollover rendered = title:%q body:%q", renderedNewYear.Title, renderedNewYear.Body)
	}

	// 4. table_summary.where interpolates {{tomorrow.date}} & {{now.date}} while leaving static filters untouched.
	sunEvening := time.Date(2026, 12, 13, 17, 0, 0, 0, loc) // tomorrow is 2026-12-14
	tomorrowDC := &NotifyDataContext{
		KVKeys: []string{"defaults"},
		TableSummary: &NotifyTableSummarySpec{
			Table: "orders",
			Where: map[string]string{
				"day":   "{{tomorrow.date}}",
				"group": "g1",
			},
			Limit: 10,
		},
	}
	valsTomorrow, err := LoadDataContextAt(app, "meal", tomorrowDC, sunEvening)
	if err != nil {
		t.Fatalf("LoadDataContextAt(tomorrow): %v", err)
	}
	if valsTomorrow.TableCount != 2 {
		t.Fatalf("expected 2 orders for tomorrow 2026-12-14 in group g1, got %d (summary=%q)", valsTomorrow.TableCount, valsTomorrow.TableSummary)
	}
	if !strings.Contains(valsTomorrow.TableSummary, "黄焖鸡") || !strings.Contains(valsTomorrow.TableSummary, "猪脚饭") ||
		strings.Contains(valsTomorrow.TableSummary, "牛肉面") || strings.Contains(valsTomorrow.TableSummary, "拌面") {
		t.Fatalf("unexpected tomorrow table summary: %q", valsTomorrow.TableSummary)
	}
	// Ensure caller's Where map was NOT mutated in place.
	if tomorrowDC.TableSummary.Where["day"] != "{{tomorrow.date}}" {
		t.Fatalf("LoadDataContextAt mutated caller Where map: %+v", tomorrowDC.TableSummary.Where)
	}

	// Verify {{now.date}} interpolation as well.
	todayDC := &NotifyDataContext{
		TableSummary: &NotifyTableSummarySpec{
			Table: "orders",
			Where: map[string]string{"day": "{{now.date}}"},
			Limit: 10,
		},
	}
	valsToday, err := LoadDataContextAt(app, "meal", todayDC, sunEvening)
	if err != nil {
		t.Fatalf("LoadDataContextAt(now): %v", err)
	}
	if valsToday.TableCount != 1 || !strings.Contains(valsToday.TableSummary, "拌面") {
		t.Fatalf("expected 1 order for today 2026-12-13, got count=%d summary=%q", valsToday.TableCount, valsToday.TableSummary)
	}

	// 5. End-to-end Service test: auto-loads cond.Key ("config"), filters tomorrow's orders, renders tomorrow vars.
	var (
		hits       atomic.Int32
		lastBodyMu sync.Mutex
		lastBody   string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		raw, _ := io.ReadAll(r.Body)
		lastBodyMu.Lock()
		lastBody = string(raw)
		lastBodyMu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":0,"msg":"success"}`))
	}))
	defer srv.Close()

	svc := NewService(app, ServiceOptions{
		Secret:               "tomorrow-test-secret-0123456789abc",
		AllowPrivateWebhooks: true,
		Access:               testWorkspaceAccess{app: app},
		ToolURLBuilder:       func(slug string) string { return "https://toolbay-app.platform.zealwon.com/t/" + slug + "/" },
	})
	conn, err := svc.CreateConnection(CreateConnectionInput{
		Name:         "Meal Preorder Bot",
		Scope:        "user",
		ProviderType: ProviderTypeFeishuWebhook,
		Config:       map[string]any{"webhook_url": srv.URL},
	}, owner)
	if err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}
	rule, err := svc.CreateRule("meal", CreateRuleInput{
		Name:         "拼好饭提前一天预点提醒",
		ConnectionID: conn.ID,
		TriggerType:  "cron",
		CronExpr:     "0 17 * * *",
		Timezone:     "Asia/Shanghai",
		DataContext: &NotifyDataContext{
			KVKeys: []string{"defaults"}, // intentionally omit "config" to verify cond.Key auto-loading
			TableSummary: &NotifyTableSummarySpec{
				Table: "orders",
				Where: map[string]string{"day": "{{tomorrow.date}}"},
				Limit: 10,
			},
		},
		Condition: &NotifyCondition{
			Kind: "kv_contains_tomorrow_weekday",
			Key:  "config",
			Path: "days",
		},
		Template: NotifyTemplate{
			Format:     "card",
			Title:      "🍱 拼好饭预点提醒 · 明天 {{tomorrow.date}}（{{tomorrow.weekday}}）",
			Body:       "当前已预点：{{table.count}} 人",
			LinkURL:    "{{app.url}}",
			LinkText:   "去点明天的饭",
			MentionAll: false,
		},
	}, owner)
	if err != nil {
		t.Fatalf("CreateRule: %v", err)
	}

	// Sunday 2026-12-13 17:00 Asia/Shanghai (09:00 UTC) -> tomorrow is Mon 2026-12-14 (in [1,2,4]) -> delivers with 3 total orders on 2026-12-14.
	svc.clockFunc = func() time.Time { return time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC) }
	delivSun, err := svc.TestRuleWithOptions("meal", rule.ID, owner, true)
	if err != nil {
		t.Fatalf("TestRuleWithOptions(Sun): %v", err)
	}
	if delivSun.Status != "success" || hits.Load() != 1 {
		t.Fatalf("expected success on Sunday for Monday meal, got deliv=%+v hits=%d", delivSun, hits.Load())
	}
	if delivSun.RenderedTitle != "🍱 拼好饭预点提醒 · 明天 2026-12-14（周一）" {
		t.Fatalf("unexpected delivered title: %q", delivSun.RenderedTitle)
	}
	if delivSun.RenderedExcerpt != "当前已预点：3 人" {
		t.Fatalf("unexpected delivered excerpt (should count all 3 orders for 2026-12-14): %q", delivSun.RenderedExcerpt)
	}
	lastBodyMu.Lock()
	payloadStr := lastBody
	lastBodyMu.Unlock()
	if strings.Contains(payloadStr, "<at id=all>") {
		t.Fatalf("expected mention_all=false payload without @all, got %s", payloadStr)
	}

	// Tuesday 2026-12-15 17:00 Asia/Shanghai (09:00 UTC) -> tomorrow is Wed 2026-12-16 (not in [1,2,4]) -> skipped!
	svc.clockFunc = func() time.Time { return time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC) }
	delivTue, err := svc.TestRuleWithOptions("meal", rule.ID, owner, true)
	if err != nil {
		t.Fatalf("TestRuleWithOptions(Tue): %v", err)
	}
	if delivTue.Status != "skipped" || hits.Load() != 1 {
		t.Fatalf("expected skipped on Tuesday for Wednesday, got deliv=%+v hits=%d", delivTue, hits.Load())
	}
}

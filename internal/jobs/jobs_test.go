package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Sivan757/toolbay/internal/service"
)

type memDataStore struct {
	mu     sync.Mutex
	kv     map[string]any
	tables map[string][]service.RowDTO
}

func newMemDataStore() *memDataStore {
	return &memDataStore{
		kv:     make(map[string]any),
		tables: make(map[string][]service.RowDTO),
	}
}

func (m *memDataStore) GetKV(slug, key string) (*service.KVEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.kv[slug+":"+key]
	if !ok {
		return nil, errors.New("sql: no rows in result set")
	}
	return &service.KVEntry{Key: key, Value: v}, nil
}

func (m *memDataStore) SetKV(slug, key string, value any, actor string) (*service.KVEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.kv[slug+":"+key] = value
	return &service.KVEntry{Key: key, Value: value, UpdatedBy: actor}, nil
}

func (m *memDataStore) DeleteKV(slug, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.kv, slug+":"+key)
	return nil
}

func (m *memDataStore) QueryRows(slug, tableName string, opts service.RowQueryOptions) ([]service.RowDTO, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	all := m.tables[slug+":"+tableName]
	var matched []service.RowDTO
	for _, r := range all {
		ok := true
		for k, want := range opts.Where {
			got, _ := r.Data[k].(string)
			if got != want {
				ok = false
				break
			}
		}
		if ok {
			matched = append(matched, r)
		}
	}
	return matched, len(matched), nil
}

func (m *memDataStore) AddRow(slug, tableName string, data map[string]any, actor string) (*service.RowDTO, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row := service.RowDTO{ID: "r1", TableName: tableName, Data: data, CreatedBy: actor}
	m.tables[slug+":"+tableName] = append(m.tables[slug+":"+tableName], row)
	return &row, nil
}

func (m *memDataStore) UpdateRowWithOptions(slug, tableName, rowID string, opts service.UpdateRowOptions) (*service.RowDTO, error) {
	return nil, errors.New("not implemented")
}

func (m *memDataStore) DeleteRow(slug, tableName, rowID string) error {
	return nil
}

func TestEngineHardMemoryOOM(t *testing.T) {
	eng := NewEngine()
	bridge := NewHostBridge(JobExecMeta{JobID: "j1", ToolSlug: "demo", TriggerSource: "manual"}, nil)
	res := eng.Run(context.Background(), `
		const chunks = [];
		while (true) {
			chunks.push("x".repeat(1024 * 1024));
		}
	`, 32, 10*time.Second, bridge)
	if res.Status != StatusOOM {
		t.Fatalf("expected StatusOOM, got %q (err=%q, peakKB=%d)", res.Status, res.Error, res.MemoryPeakKB)
	}
	if res.MemoryPeakKB > 32*1024 {
		t.Fatalf("memory peak %d KB exceeded hard cap %d KB", res.MemoryPeakKB, 32*1024)
	}
}

func TestEngineHardTimeoutInfiniteLoop(t *testing.T) {
	eng := NewEngine()
	bridge := NewHostBridge(JobExecMeta{JobID: "j1", ToolSlug: "demo", TriggerSource: "manual"}, nil)
	start := time.Now()
	res := eng.Run(context.Background(), `while (true) {}`, 32, 400*time.Millisecond, bridge)
	elapsed := time.Since(start)
	if res.Status != StatusTimeout {
		t.Fatalf("expected StatusTimeout, got %q (err=%q)", res.Status, res.Error)
	}
	if elapsed > 3*time.Second {
		t.Fatalf("timeout took too long: %v", elapsed)
	}
}

func TestEngineSandboxIsolation(t *testing.T) {
	eng := NewEngine()
	bridge := NewHostBridge(JobExecMeta{
		JobID:         "j1",
		ToolSlug:      "demo",
		TriggerSource: "manual",
		Secrets:       map[string]string{"api_key": "super-secret-value-999"},
	}, nil)
	res := eng.Run(context.Background(), `
		ctx.log.info("secret check:", ctx.secret("api_key"));
		const globals = {
			hasStd: typeof globalThis.std !== "undefined",
			hasOs: typeof globalThis.os !== "undefined",
			hasBjson: typeof globalThis.bjson !== "undefined",
			hasProcess: typeof globalThis.process !== "undefined",
			hasFetch: typeof globalThis.fetch !== "undefined",
			hasCall: typeof globalThis.__tb_call !== "undefined",
		};
		return globals;
	`, 32, 5*time.Second, bridge)
	if res.Status != StatusSuccess {
		t.Fatalf("expected success, got %q: %s", res.Status, res.Error)
	}
	if strings.Contains(res.Logs, "super-secret-value-999") {
		t.Fatalf("secret leaked into logs: %s", res.Logs)
	}
	if !strings.Contains(res.Logs, "***") {
		t.Fatalf("expected redacted placeholder in logs: %s", res.Logs)
	}
	m, ok := res.ResultJSON.(map[string]any)
	if !ok {
		t.Fatalf("unexpected result: %#v", res.ResultJSON)
	}
	for k, v := range m {
		if b, _ := v.(bool); b {
			t.Fatalf("sandbox leaked global %s", k)
		}
	}
}

func TestEngineSSRFAndAllowlistEnforcement(t *testing.T) {
	eng := NewEngine()
	bridge := NewHostBridge(JobExecMeta{
		JobID:         "j1",
		ToolSlug:      "demo",
		TriggerSource: "manual",
		AllowedHosts:  []string{"allowed.example.com"},
	}, nil)

	// Unlisted domain must fail before dialing.
	res := eng.Run(context.Background(), `
		ctx.http.get("https://evil.example.com/");
	`, 32, 5*time.Second, bridge)
	if res.Status != StatusFailed || !strings.Contains(res.Error, "allowed_hosts") {
		t.Fatalf("expected allowed_hosts rejection, got %q: %s", res.Status, res.Error)
	}

	// Loopback IP even if listed in allowed_hosts must be blocked when not in private allowlist.
	bridge2 := NewHostBridge(JobExecMeta{
		JobID:         "j2",
		ToolSlug:      "demo",
		TriggerSource: "manual",
		AllowedHosts:  []string{"127.0.0.1"},
	}, nil)
	res2 := eng.Run(context.Background(), `
		ctx.http.get("http://127.0.0.1:8090/");
	`, 32, 5*time.Second, bridge2)
	if res2.Status != StatusFailed || !strings.Contains(res2.Error, "安全策略拦截") {
		t.Fatalf("expected SSRF block on loopback, got %q: %s", res2.Status, res2.Error)
	}

	// Cloud metadata and loopback MUST remain blocked in production even if misconfigured in PrivateHostAllowlist.
	for _, target := range []struct {
		host string
		url  string
	}{
		{host: "169.254.169.254", url: "http://169.254.169.254/latest/meta-data/"},
		{host: "fd00:ec2::254", url: "http://[fd00:ec2::254]/latest/meta-data/"},
		{host: "metadata.google.internal", url: "http://metadata.google.internal/computeMetadata/v1/"},
		{host: "127.0.0.1", url: "http://127.0.0.1:6080/api/toolbay/admin/settings"},
	} {
		b := NewHostBridge(JobExecMeta{
			JobID:                "j_meta",
			ToolSlug:             "demo",
			TriggerSource:        "manual",
			AllowedHosts:         []string{target.host},
			PrivateHostAllowlist: map[string]struct{}{target.host: {}},
		}, nil)
		r := eng.Run(context.Background(), `ctx.http.get("`+target.url+`");`, 32, 5*time.Second, b)
		if r.Status != StatusFailed || !strings.Contains(r.Error, "安全策略拦截") {
			t.Fatalf("expected hard block for %s even when allowlisted, got %q: %s", target.url, r.Status, r.Error)
		}
	}
}

func TestCronMinIntervalGuard(t *testing.T) {
	if _, _, _, err := ValidateCronMinInterval("* * * * *", "Asia/Shanghai", 15*time.Minute); err == nil {
		t.Fatal("expected * * * * * to be rejected")
	}
	if _, _, _, err := ValidateCronMinInterval("*/5 * * * *", "Asia/Shanghai", 15*time.Minute); err == nil {
		t.Fatal("expected */5 * * * * to be rejected")
	}
	if _, _, _, err := ValidateCronMinInterval("1,5 * * * *", "Asia/Shanghai", 15*time.Minute); err == nil {
		t.Fatal("expected 1,5 * * * * to be rejected")
	}
	if _, _, tz, err := ValidateCronMinInterval("0 15 * * 0,1,3", "Asia/Shanghai", 15*time.Minute); err != nil || tz != "Asia/Shanghai" {
		t.Fatalf("expected 0 15 * * 0,1,3 to pass, got tz=%q err=%v", tz, err)
	}
}

func TestPinhaofanSyncLunchEndToEnd(t *testing.T) {
	var mu sync.Mutex
	signed := []string{"张三"}
	sawComboField := false

	mux := http.NewServeMux()
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "init", Path: "/"})
			w.Write([]byte("<form>login</form>"))
			return
		}
		if r.FormValue("verification_code") != "meal-code-8888" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "authed", Path: "/"})
		http.Redirect(w, r, "/", http.StatusFound)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("sid")
		if err != nil || c.Value != "authed" {
			w.Write([]byte("<p>please login</p>"))
			return
		}
		if r.Method == http.MethodPost {
			_ = r.ParseForm()
			if _, exists := r.PostForm["merchant_combo"]; exists {
				mu.Lock()
				sawComboField = true
				mu.Unlock()
			}
			name := strings.TrimSpace(r.FormValue("name"))
			if name != "" {
				mu.Lock()
				signed = append(signed, name)
				mu.Unlock()
			}
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		mu.Lock()
		var lis strings.Builder
		for i, n := range signed {
			lis.WriteString("<li>")
			lis.WriteString(string(rune('1' + i)))
			lis.WriteString("、")
			lis.WriteString(n)
			lis.WriteString("  (2026-12-21 11:30:26)</li>")
		}
		mu.Unlock()
		w.Write([]byte(`<form id="signup-form"></form><h3>供应商：厨鲜餐厅【无起订量】</h3><ul>` + lis.String() + `</ul>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	store := newMemDataStore()
	shanghai, _ := time.LoadLocation("Asia/Shanghai")
	tomorrow := time.Now().In(shanghai).AddDate(0, 0, 1).Format("2006-01-02")

	store.tables["meal:groups"] = []service.RowDTO{
		{ID: "gid_121", Data: map[string]any{"code": "121212", "name": "研发团"}},
	}
	store.tables["meal:orders"] = []service.RowDTO{
		{ID: "o1", Data: map[string]any{"gid": "gid_121", "day": tomorrow, "name": "张三"}},
		{ID: "o2", Data: map[string]any{"gid": "gid_121", "day": tomorrow, "name": "李四"}},
		{ID: "o3", Data: map[string]any{"gid": "gid_121", "day": tomorrow, "name": "李四"}},
		{ID: "o4", Data: map[string]any{"gid": "gid_121", "day": "2020-01-01", "name": "王五"}},
	}

	eng := NewEngine()
	bridge := NewHostBridge(JobExecMeta{
		JobID:                "job_sync_lunch",
		JobName:              "拼好饭同步",
		ToolSlug:             "meal",
		TriggerSource:        "manual",
		ScheduledAt:          time.Now().UTC(),
		Timezone:             shanghai,
		AllowedHosts:         []string{u.Hostname()},
		PrivateHostAllowlist: map[string]struct{}{u.Hostname(): {}},
		Secrets:              map[string]string{"zealwon_code": "meal-code-8888"},
		MaxHTTPRequests:      100,
		HTTPTransport:        srv.Client().Transport,
	}, store)

	script := `
function parseSignedNames(html, merchantLabel) {
  const names = new Set();
  const esc = merchantLabel.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const hRe = new RegExp("<h3[^>]*>[^<]*" + esc + "[^<]*</h3>", "g");
  let hm;
  while ((hm = hRe.exec(html)) !== null) {
    const after = html.slice(hm.index + hm[0].length);
    const ulStart = after.indexOf("<ul");
    if (ulStart < 0) continue;
    const ulEnd = after.indexOf("</ul>", ulStart);
    if (ulEnd < 0) continue;
    const block = after.slice(ulStart, ulEnd);
    const liRe = /<li[^>]*>([\s\S]*?)<\/li>/g;
    let m;
    while ((m = liRe.exec(block)) !== null) {
      let text = m[1].replace(/<[^>]+>/g, "").trim();
      text = text.replace(/^\d+\s*[、.]\s*/, "");
      text = text.replace(/\s*[（(][^）)]*[）)]\s*$/, "");
      text = text.replace(/\s*\[[^\]]*\]\s*$/, "").trim();
      if (text) names.add(text);
    }
  }
  return names;
}

const day = ctx.time.today(1);
const groups = ctx.table("groups").query({ where: { code: "121212" }, limit: 10 }).rows;
const gid = groups[0].id;
const orders = ctx.table("orders").query({ where: { gid, day }, limit: 100 }).rows;
const names = [...new Set(orders.map(r => String(r.data.name || "").trim()).filter(Boolean))];
const base = "` + srv.URL + `";
const merchant = "厨鲜餐厅";

ctx.http.get(base + "/login");
ctx.http.post(base + "/login", { form: { verification_code: ctx.secret("zealwon_code") } });
const home = ctx.http.get(base + "/");
if (!home.text.includes('id="signup-form"')) throw new Error("login failed");

const already = parseSignedNames(home.text, merchant);
const ok = [], skipped = [], failed = [];
for (const name of names) {
  if (already.has(name)) { skipped.push(name); continue; }
  ctx.http.post(base + "/", { form: { name, merchant } });
  ok.push(name);
  already.add(name);
}
const summary = { day, ok, skipped, failed };
ctx.kv.set("sync_status", summary);
ctx.log.info("synced", JSON.stringify(summary));
return summary;
`
	res := eng.Run(context.Background(), script, 32, 15*time.Second, bridge)
	if res.Status != StatusSuccess {
		t.Fatalf("expected success, got %q: %s (logs=%s)", res.Status, res.Error, res.Logs)
	}
	if sawComboField {
		t.Fatal("merchant_combo must be omitted when not configured")
	}
	kvVal, err := store.GetKV("meal", "sync_status")
	if err != nil {
		t.Fatalf("expected sync_status KV written: %v", err)
	}
	raw, _ := json.Marshal(kvVal.Value)
	var summary struct {
		OK      []string `json:"ok"`
		Skipped []string `json:"skipped"`
		Failed  []string `json:"failed"`
	}
	_ = json.Unmarshal(raw, &summary)
	if len(summary.OK) != 1 || summary.OK[0] != "李四" || len(summary.Skipped) != 1 || summary.Skipped[0] != "张三" || len(summary.Failed) != 0 {
		t.Fatalf("unexpected sync summary: %+v", summary)
	}
}

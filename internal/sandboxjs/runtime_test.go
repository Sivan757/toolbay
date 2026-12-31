package sandboxjs

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Sivan757/toolbay/internal/service"
)

type memData struct {
	mu     sync.Mutex
	kv     map[string]any
	tables map[string][]service.RowDTO
}

func newMemData() *memData {
	return &memData{
		kv:     make(map[string]any),
		tables: make(map[string][]service.RowDTO),
	}
}

func (m *memData) GetKV(slug, key string) (*service.KVEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.kv[slug+":"+key]
	if !ok {
		return nil, errors.New("sql: no rows in result set")
	}
	return &service.KVEntry{Key: key, Value: v}, nil
}

func (m *memData) SetKV(slug, key string, value any, actor string) (*service.KVEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.kv[slug+":"+key] = value
	return &service.KVEntry{Key: key, Value: value, UpdatedBy: actor}, nil
}

func (m *memData) DeleteKV(slug, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.kv, slug+":"+key)
	return nil
}

func (m *memData) QueryRows(slug, tableName string, opts service.RowQueryOptions) ([]service.RowDTO, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rows := m.tables[slug+":"+tableName]
	return rows, len(rows), nil
}

func (m *memData) AddRow(slug, tableName string, data map[string]any, actor string) (*service.RowDTO, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row := service.RowDTO{ID: "r1", TableName: tableName, Data: data, CreatedBy: actor}
	m.tables[slug+":"+tableName] = append(m.tables[slug+":"+tableName], row)
	return &row, nil
}

func (m *memData) UpdateRowWithOptions(slug, tableName, rowID string, opts service.UpdateRowOptions) (*service.RowDTO, error) {
	return nil, errors.New("not implemented")
}

func (m *memData) DeleteRow(slug, tableName, rowID string) error {
	return nil
}

func TestEnginePrewarmAndBasicRun(t *testing.T) {
	if err := Prewarm(context.Background()); err != nil {
		t.Fatalf("Prewarm failed: %v", err)
	}
	eng := NewEngine()
	bridge := NewHostBridge(ExecMeta{
		RunID:         "r1",
		ToolSlug:      "demo",
		TriggerSource: "http",
	}, nil)
	res := eng.Run(context.Background(), `return ctx.res.json({ hello: "toolbay", sum: 2 + 2 }, 201, { "X-Custom": "ok" });`, 32, 5*time.Second, bridge)
	if res.Status != StatusSuccess {
		t.Fatalf("expected success, got %q: %s", res.Status, res.Error)
	}
	m, ok := res.ResultJSON.(map[string]any)
	if !ok {
		t.Fatalf("unexpected result: %#v", res.ResultJSON)
	}
	if status, _ := m["status"].(float64); status != 201 {
		t.Fatalf("expected status 201, got %v", m["status"])
	}
}

func TestEngineHardMemoryOOMAndTimeout(t *testing.T) {
	eng := NewEngine()

	// OOM hard cap.
	b1 := NewHostBridge(ExecMeta{RunID: "oom", ToolSlug: "demo"}, nil)
	r1 := eng.Run(context.Background(), `
		const a = [];
		while (true) { a.push("z".repeat(1024 * 1024)); }
	`, 32, 10*time.Second, b1)
	if r1.Status != StatusOOM {
		t.Fatalf("expected StatusOOM, got %q (err=%q peakKB=%d)", r1.Status, r1.Error, r1.MemoryPeakKB)
	}
	if r1.MemoryPeakKB > 32*1024 {
		t.Fatalf("memory peak %d KB exceeded 32 MiB cap", r1.MemoryPeakKB)
	}

	// Infinite loop hard timeout.
	b2 := NewHostBridge(ExecMeta{RunID: "timeout", ToolSlug: "demo"}, nil)
	start := time.Now()
	r2 := eng.Run(context.Background(), `while (true) {}`, 32, 350*time.Millisecond, b2)
	if r2.Status != StatusTimeout {
		t.Fatalf("expected StatusTimeout, got %q (err=%q)", r2.Status, r2.Error)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("timeout kill took too long: %v", time.Since(start))
	}
}

func TestEngineSandboxIsolationAndReadOnly(t *testing.T) {
	eng := NewEngine()
	store := newMemData()
	_, _ = store.SetKV("demo", "k1", "existing", "init")

	b := NewHostBridge(ExecMeta{
		RunID:    "iso",
		ToolSlug: "demo",
		ReadOnly: true,
		Secrets:  map[string]string{"tok": "secret-token-xyz-999"},
	}, store)

	res := eng.Run(context.Background(), `
		ctx.log.info("leak test", ctx.secret("tok"));
		let writeBlocked = false;
		try {
			ctx.kv.set("k2", "nope");
		} catch (e) {
			writeBlocked = String(e).includes("read-only");
		}
		return {
			k1: ctx.kv.get("k1"),
			writeBlocked,
			hasStd: typeof globalThis.std !== "undefined",
			hasOs: typeof globalThis.os !== "undefined",
			hasBjson: typeof globalThis.bjson !== "undefined",
			hasCall: typeof globalThis.__tb_call !== "undefined",
			hasStep: typeof globalThis.step !== "undefined",
			echoSecret: ctx.secret("tok")
		};
	`, 32, 5*time.Second, b)
	if res.Status != StatusSuccess {
		t.Fatalf("expected success, got %q: %s", res.Status, res.Error)
	}
	if strings.Contains(res.Logs, "secret-token-xyz-999") {
		t.Fatalf("secret leaked in logs: %s", res.Logs)
	}
	m := res.ResultJSON.(map[string]any)
	if m["k1"] != "existing" || m["writeBlocked"] != true {
		t.Fatalf("unexpected read-only check result: %#v", m)
	}
	if m["echoSecret"] != "***" {
		t.Fatalf("expected returned secret to be redacted, got %v", m["echoSecret"])
	}
	for _, k := range []string{"hasStd", "hasOs", "hasBjson", "hasCall", "hasStep"} {
		if m[k] != false {
			t.Fatalf("unexpected leaked global %s=%v", k, m[k])
		}
	}
}

func TestEngineCtxReq(t *testing.T) {
	eng := NewEngine()
	body := `{"prompt":"hello","temp":0.2}`
	b := NewHostBridge(ExecMeta{
		RunID:         "fn_1",
		ToolSlug:      "ai-chat",
		TriggerSource: "http",
		Request: &RequestContext{
			Method:   "post",
			Path:     "/_fn/ai-chat/v1/chat",
			Route:    "/v1/*",
			Params:   map[string]string{"*": "chat"},
			Query:    map[string]string{"stream": "1"},
			Headers:  map[string]string{"X-Hub-Signature-256": "sha256=abc", "Content-Type": "application/json"},
			Body:     body,
			Actor:    map[string]any{"id": "u_1", "role": "owner"},
			Visitor:  map[string]any{"id": "v_9", "email": "alice@example.com"},
			ClientIP: "203.0.113.5",
		},
	}, nil)

	res := eng.Run(context.Background(), `
		let frozen = false;
		try { ctx.req.method = "DELETE"; } catch (_) { frozen = true; }
		const parsed = ctx.req.json();
		return {
			method: ctx.req.method,
			path: ctx.req.path,
			wildcard: ctx.req.params["*"],
			stream: ctx.req.query.stream,
			sigLower: ctx.req.headers["x-hub-signature-256"],
			sigHelper: ctx.req.header("X-Hub-Signature-256"),
			textMatchesBody: ctx.req.text === ctx.req.body,
			bodyBytes: ctx.req.bodyBytes,
			prompt: parsed.prompt,
			actorId: ctx.req.actor.id,
			visitorEmail: ctx.req.visitor.email,
			frozen
		};
	`, 32, 5*time.Second, b)
	if res.Status != StatusSuccess {
		t.Fatalf("expected success, got %q: %s", res.Status, res.Error)
	}
	m := res.ResultJSON.(map[string]any)
	if m["method"] != "POST" || m["wildcard"] != "chat" || m["stream"] != "1" ||
		m["sigLower"] != "sha256=abc" || m["sigHelper"] != "sha256=abc" ||
		m["textMatchesBody"] != true || m["prompt"] != "hello" ||
		m["actorId"] != "u_1" || m["visitorEmail"] != "alice@example.com" || m["frozen"] != true {
		t.Fatalf("unexpected ctx.req result: %#v", m)
	}
}

func TestEngineCtxCrypto(t *testing.T) {
	eng := NewEngine()
	b := NewHostBridge(ExecMeta{RunID: "crypto", ToolSlug: "demo"}, nil)

	res := eng.Run(context.Background(), `
		const digestHex = ctx.crypto.sha256("hello toolbay");
		const digestB64 = ctx.crypto.sha256("hello toolbay", "base64");
		const hmac256Hex = ctx.crypto.hmacSha256("whsec_123", "payload");
		const hmac256B64 = ctx.crypto.hmacSha256("whsec_123", "payload", "base64");
		const hmac1Hex = ctx.crypto.hmacSha1("whsec_123", "payload");
		const eqTrue = ctx.crypto.timingSafeEqual(hmac256Hex, hmac256Hex);
		const eqFalse = ctx.crypto.timingSafeEqual(hmac256Hex, "deadbeef");
		const id1 = ctx.crypto.randomUUID();
		const id2 = ctx.crypto.randomUUID();
		const encoded = ctx.crypto.base64Encode("你好 ToolBay!");
		const decoded = ctx.crypto.base64Decode(encoded);
		return { digestHex, digestB64, hmac256Hex, hmac256B64, hmac1Hex, eqTrue, eqFalse, id1, id2, encoded, decoded };
	`, 32, 5*time.Second, b)
	if res.Status != StatusSuccess {
		t.Fatalf("expected success, got %q: %s", res.Status, res.Error)
	}
	m := res.ResultJSON.(map[string]any)

	sum256 := sha256.Sum256([]byte("hello toolbay"))
	if m["digestHex"] != hex.EncodeToString(sum256[:]) {
		t.Fatalf("sha256 hex mismatch: got %v", m["digestHex"])
	}
	if m["digestB64"] != base64.StdEncoding.EncodeToString(sum256[:]) {
		t.Fatalf("sha256 base64 mismatch: got %v", m["digestB64"])
	}
	mac256 := hmac.New(sha256.New, []byte("whsec_123"))
	mac256.Write([]byte("payload"))
	mac256Sum := mac256.Sum(nil)
	if m["hmac256Hex"] != hex.EncodeToString(mac256Sum) {
		t.Fatalf("hmacSha256 hex mismatch: got %v", m["hmac256Hex"])
	}
	if m["hmac256B64"] != base64.StdEncoding.EncodeToString(mac256Sum) {
		t.Fatalf("hmacSha256 base64 mismatch: got %v", m["hmac256B64"])
	}
	mac1 := hmac.New(sha1.New, []byte("whsec_123"))
	mac1.Write([]byte("payload"))
	if m["hmac1Hex"] != hex.EncodeToString(mac1.Sum(nil)) {
		t.Fatalf("hmacSha1 hex mismatch: got %v", m["hmac1Hex"])
	}
	if m["eqTrue"] != true || m["eqFalse"] != false {
		t.Fatalf("timingSafeEqual mismatch: true=%v false=%v", m["eqTrue"], m["eqFalse"])
	}
	if len(m["id1"].(string)) != 36 || m["id1"] == m["id2"] {
		t.Fatalf("unexpected randomUUIDs: %v %v", m["id1"], m["id2"])
	}
	if m["decoded"] != "你好 ToolBay!" {
		t.Fatalf("base64 roundtrip mismatch: %v", m["decoded"])
	}
}

func TestEngineCtxConnOriginPinningAndSecretHiding(t *testing.T) {
	var sawAuth string
	var sawPath string
	var sawCustom string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		sawPath = r.URL.Path
		sawCustom = r.Header.Get("X-Trace")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"echo_secret":"sk-corp-super-secret-9999"}`))
	}))
	defer srv.Close()

	resolver := func(name string) (*ConnSpec, error) {
		if name != "corp-llm" {
			return nil, errors.New("connection not found")
		}
		return &ConnSpec{
			Name:         "corp-llm",
			ProviderType: "llm_provider",
			BaseURL:      srv.URL + "/v1",
			DefaultModel: "gpt-4o-mini",
			Protocol:     "openai_compatible",
			Headers:      map[string]string{"X-Provider": "internal"},
			AuthHeaders:  map[string]string{"Authorization": "Bearer sk-corp-super-secret-9999"},
			SecretValues: []string{"sk-corp-super-secret-9999"},
			AllowPrivate: true,
		}, nil
	}

	eng := NewEngine()
	b := NewHostBridge(ExecMeta{
		RunID:         "conn_test",
		ToolSlug:      "ai-chat",
		ConnResolver:  resolver,
		HTTPTransport: srv.Client().Transport,
	}, nil)

	res := eng.Run(context.Background(), `
		const c = ctx.conn("corp-llm");
		// Verify raw auth headers are never exposed on the JS conn object.
		const keys = Object.keys(c);
		const resp = c.post("/chat/completions", {
			headers: { "X-Trace": "t-1" },
			json: { model: c.default_model }
		});
		// Attempting to override Authorization must fail.
		let authOverrideBlocked = false;
		try {
			c.post("/chat/completions", { headers: { "Authorization": "Bearer evil" } });
		} catch (e) {
			authOverrideBlocked = String(e).includes("cannot override");
		}
		// Attempting to escape pinned origin with absolute URL, //host, or .. traversal must fail.
		let absBlocked = false;
		try { c.request("https://evil.example.com/steal"); } catch (_) { absBlocked = true; }
		let protoRelBlocked = false;
		try { c.request("//evil.example.com/steal"); } catch (_) { protoRelBlocked = true; }
		let traversalBlocked = false;
		try { c.request("/../admin/secret"); } catch (_) { traversalBlocked = true; }
		let explicitURLBlocked = false;
		try { ctx.http.request({ conn: "corp-llm", url: "https://evil.example.com/steal" }); } catch (_) { explicitURLBlocked = true; }

		ctx.log.info("resp:", resp.text);
		return {
			name: c.name,
			model: c.default_model,
			hasAuthHeaderProp: Object.prototype.hasOwnProperty.call(c, "AuthHeaders") || Object.prototype.hasOwnProperty.call(c, "headers"),
			status: resp.status,
			body: resp.json(),
			authOverrideBlocked,
			absBlocked,
			protoRelBlocked,
			traversalBlocked,
			explicitURLBlocked,
			keys
		};
	`, 32, 5*time.Second, b)
	if res.Status != StatusSuccess {
		t.Fatalf("expected success, got %q: %s", res.Status, res.Error)
	}
	if sawAuth != "Bearer sk-corp-super-secret-9999" {
		t.Fatalf("expected host-injected Authorization header, got %q", sawAuth)
	}
	if sawPath != "/v1/chat/completions" || sawCustom != "t-1" {
		t.Fatalf("unexpected upstream request path=%q custom=%q", sawPath, sawCustom)
	}
	if strings.Contains(res.Logs, "sk-corp-super-secret-9999") {
		t.Fatalf("connection secret leaked into logs: %s", res.Logs)
	}
	rawOut, _ := json.Marshal(res.ResultJSON)
	if strings.Contains(string(rawOut), "sk-corp-super-secret-9999") {
		t.Fatalf("connection secret leaked into result JSON: %s", string(rawOut))
	}
	m := res.ResultJSON.(map[string]any)
	for _, field := range []string{"authOverrideBlocked", "absBlocked", "protoRelBlocked", "traversalBlocked", "explicitURLBlocked"} {
		if m[field] != true {
			t.Fatalf("expected %s=true, got %v", field, m[field])
		}
	}
	if m["hasAuthHeaderProp"] != false {
		t.Fatalf("unexpected header property exposed on conn object: %#v", m["keys"])
	}
}

func TestEngineProxyStreamDirectiveRedactionAndValidation(t *testing.T) {
	eng := NewEngine()

	// 1. Valid proxyStream via ctx.conn records directive and never leaks Authorization header in JSON or RedactedSummary.
	b := NewHostBridge(ExecMeta{
		RunID:    "ps1",
		ToolSlug: "ai-chat",
		ConnResolver: func(name string) (*ConnSpec, error) {
			return &ConnSpec{
				Name:         "corp-llm",
				ProviderType: "llm_provider",
				BaseURL:      "https://api.example.com/v1",
				AuthHeaders:  map[string]string{"Authorization": "Bearer sk-stream-secret-8888"},
				SecretValues: []string{"sk-stream-secret-8888"},
			}, nil
		},
	}, nil)

	res := eng.Run(context.Background(), `
		const c = ctx.conn("corp-llm");
		return c.proxyStream("/chat/completions", {
			method: "POST",
			headers: { "Accept": "text/event-stream" },
			query: { "api-version": "2026-01" },
			json: { model: "gpt-4o", stream: true },
			mode: "sse",
			idleTimeoutMs: 15000,
			timeoutMs: 90000
		});
	`, 32, 5*time.Second, b)
	if res.Status != StatusSuccess {
		t.Fatalf("expected success, got %q: %s", res.Status, res.Error)
	}
	if res.ProxyStream == nil {
		t.Fatal("expected ProxyStream directive to be populated")
	}
	if res.ProxyStream.URL != "https://api.example.com/v1/chat/completions?api-version=2026-01" {
		t.Fatalf("unexpected directive URL: %q", res.ProxyStream.URL)
	}
	if res.ProxyStream.Headers["Authorization"] != "Bearer sk-stream-secret-8888" {
		t.Fatalf("expected Authorization injected on directive, got %v", res.ProxyStream.Headers)
	}
	// JSON marshaling of ProxyStreamDirective itself must NEVER leak Headers/Body.
	rawDir, _ := json.Marshal(res.ProxyStream)
	if strings.Contains(string(rawDir), "sk-stream-secret-8888") {
		t.Fatalf("secret leaked in marshaled ProxyStreamDirective: %s", string(rawDir))
	}
	summary := res.ProxyStream.RedactedSummary(b.Redact)
	rawSum, _ := json.Marshal(summary)
	if strings.Contains(string(rawSum), "sk-stream-secret-8888") {
		t.Fatalf("secret leaked in RedactedSummary: %s", string(rawSum))
	}
	if len(summary.HeaderNames) < 2 || summary.Mode != "sse" || summary.IdleTimeoutMs != 15000 || summary.TimeoutMs != 90000 {
		t.Fatalf("unexpected RedactedSummary: %+v", summary)
	}

	// 2. Duplicate proxyStream call fails and leaves res.ProxyStream nil.
	bDup := NewHostBridge(ExecMeta{
		RunID:        "ps_dup",
		ToolSlug:     "ai-chat",
		AllowedHosts: []string{"api.example.com"},
	}, nil)
	rDup := eng.Run(context.Background(), `
		ctx.proxyStream({ url: "https://api.example.com/a" });
		ctx.proxyStream({ url: "https://api.example.com/b" });
	`, 32, 5*time.Second, bDup)
	if rDup.Status != StatusFailed || rDup.ProxyStream != nil {
		t.Fatalf("expected failed status and nil ProxyStream on duplicate call, got status=%q dir=%v", rDup.Status, rDup.ProxyStream)
	}

	// 3. Cloud metadata IP rejected in proxyStream even if allowlisted.
	bMeta := NewHostBridge(ExecMeta{
		RunID:                "ps_meta",
		ToolSlug:             "ai-chat",
		AllowedHosts:         []string{"169.254.169.254"},
		PrivateHostAllowlist: map[string]struct{}{"169.254.169.254": {}},
	}, nil)
	rMeta := eng.Run(context.Background(), `ctx.proxyStream({ url: "http://169.254.169.254/latest/meta-data/" });`, 32, 5*time.Second, bMeta)
	if rMeta.Status != StatusFailed || rMeta.ProxyStream != nil {
		t.Fatalf("expected metadata proxyStream to be blocked, got status=%q err=%q", rMeta.Status, rMeta.Error)
	}
}

type fakeWorkflowSteps struct {
	runCache    map[string]any
	sleepDone   map[string]bool
	eventResult map[string]any
	commits     int
}

func (f *fakeWorkflowSteps) LookupRunStep(key string) (bool, any, error) {
	v, ok := f.runCache[key]
	return ok, v, nil
}

func (f *fakeWorkflowSteps) CommitRunStep(key string, output any, _ int64) error {
	f.commits++
	f.runCache[key] = output
	return nil
}

func (f *fakeWorkflowSteps) SleepStep(key string, durationMs int64) (StepDecision, error) {
	if f.sleepDone[key] {
		return StepDecision{Completed: true, Kind: "sleep", StepKey: key}, nil
	}
	return StepDecision{Suspend: true, Kind: "sleep", StepKey: key, WakeAt: "2026-12-25T12:00:00Z"}, nil
}

func (f *fakeWorkflowSteps) WaitForEventStep(key, eventKey string, _ int64) (StepDecision, error) {
	if payload, ok := f.eventResult[key]; ok {
		return StepDecision{Completed: true, Kind: "wait_event", StepKey: key, EventKey: eventKey, Payload: payload}, nil
	}
	return StepDecision{Suspend: true, Kind: "wait_event", StepKey: key, EventKey: eventKey}, nil
}

func TestEngineWorkflowStepsSuspendAndReplay(t *testing.T) {
	eng := NewEngine()
	steps := &fakeWorkflowSteps{
		runCache:    map[string]any{},
		sleepDone:   map[string]bool{},
		eventResult: map[string]any{},
	}

	script := `
		const init = step.run("prepare", () => ({ ticket: ctx.input.id + "-ok" }));
		step.sleep("cooldown", 60000);
		const approval = step.waitForEvent("wait-approval", "approve:" + init.ticket, 3600000);
		return { ticket: init.ticket, approvedBy: approval && approval.approver };
	`

	// Pass 1: executes "prepare" and suspends at "cooldown" sleep.
	b1 := NewHostBridge(ExecMeta{
		RunID:         "wf1",
		ToolSlug:      "approvals",
		Input:         map[string]any{"id": "REQ-7"},
		HasInput:      true,
		WorkflowSteps: steps,
	}, nil)
	r1 := eng.Run(context.Background(), script, 32, 5*time.Second, b1)
	if r1.Status != StatusSuspended || r1.Suspend == nil || r1.Suspend.Kind != "sleep" || r1.Suspend.StepKey != "cooldown" {
		t.Fatalf("pass 1 expected sleep suspend, got status=%q suspend=%+v err=%q", r1.Status, r1.Suspend, r1.Error)
	}
	if steps.commits != 1 {
		t.Fatalf("expected 1 committed step, got %d", steps.commits)
	}

	// Pass 2: sleep completed -> replays "prepare" from cache without re-committing, suspends at waitForEvent.
	steps.sleepDone["cooldown"] = true
	b2 := NewHostBridge(ExecMeta{
		RunID:         "wf1",
		ToolSlug:      "approvals",
		Input:         map[string]any{"id": "REQ-7"},
		HasInput:      true,
		WorkflowSteps: steps,
	}, nil)
	r2 := eng.Run(context.Background(), script, 32, 5*time.Second, b2)
	if r2.Status != StatusSuspended || r2.Suspend == nil || r2.Suspend.Kind != "wait_event" || r2.Suspend.EventKey != "approve:REQ-7-ok" {
		t.Fatalf("pass 2 expected wait_event suspend, got status=%q suspend=%+v err=%q", r2.Status, r2.Suspend, r2.Error)
	}
	if steps.commits != 1 {
		t.Fatalf("expected cached replay without extra commit, got %d", steps.commits)
	}

	// Pass 3: approval event arrives -> workflow completes cleanly!
	steps.eventResult["wait-approval"] = map[string]any{"approver": "alice"}
	b3 := NewHostBridge(ExecMeta{
		RunID:         "wf1",
		ToolSlug:      "approvals",
		Input:         map[string]any{"id": "REQ-7"},
		HasInput:      true,
		WorkflowSteps: steps,
	}, nil)
	r3 := eng.Run(context.Background(), script, 32, 5*time.Second, b3)
	if r3.Status != StatusSuccess {
		t.Fatalf("pass 3 expected success, got %q: %s", r3.Status, r3.Error)
	}
	m := r3.ResultJSON.(map[string]any)
	if m["ticket"] != "REQ-7-ok" || m["approvedBy"] != "alice" {
		t.Fatalf("unexpected workflow result: %#v", m)
	}
}

func TestPoolRealtimeAndBackgroundIsolation(t *testing.T) {
	rtPool := NewRealtimePool(2)
	bgPool := NewBackgroundPool(1)

	bgRel, ok := bgPool.TryAcquire()
	if !ok {
		t.Fatal("expected background pool slot")
	}
	// Background pool full must reject TryAcquire and AcquireTimeout, while realtime pool stays unaffected.
	if _, ok := bgPool.TryAcquire(); ok {
		t.Fatal("expected background pool to be full")
	}
	if _, err := bgPool.AcquireTimeout(context.Background(), 20*time.Millisecond); !errors.Is(err, ErrPoolBusy) {
		t.Fatalf("expected ErrPoolBusy, got %v", err)
	}

	rtRel1, err := rtPool.Acquire(context.Background())
	if err != nil {
		t.Fatalf("realtime pool should not be blocked by background pool: %v", err)
	}
	rtRel2, ok := rtPool.TryAcquire()
	if !ok {
		t.Fatal("expected 2nd realtime slot")
	}
	if rtPool.Active() != 2 || bgPool.Active() != 1 {
		t.Fatalf("unexpected active counts: rt=%d bg=%d", rtPool.Active(), bgPool.Active())
	}

	// Double release must be idempotent.
	bgRel()
	bgRel()
	if bgPool.Active() != 0 {
		t.Fatalf("double release corrupted active count: %d", bgPool.Active())
	}
	rtRel1()
	rtRel2()
	stats := rtPool.Stats()
	if stats.Name != "realtime" || stats.Capacity != 2 || stats.Active != 0 || stats.Acquired != 2 {
		t.Fatalf("unexpected realtime pool stats: %+v", stats)
	}
}

func BenchmarkEngineRun(b *testing.B) {
	const sampleScript = `
		const sig = ctx.crypto.hmacSha256("bench-secret", ctx.req ? ctx.req.text : "hello");
		const parsed = ctx.req ? ctx.req.json() : { n: 10 };
		let sum = 0;
		for (let i = 0; i < 100; i++) sum += i;
		return { sum, n: parsed.n, sigLen: sig.length };
	`
	makeBridge := func() *HostBridge {
		return NewHostBridge(ExecMeta{
			RunID:         "bench",
			ToolSlug:      "bench-app",
			TriggerSource: "http",
			Request: &RequestContext{
				Method: "POST",
				Path:   "/_fn/bench-app/calc",
				Body:   `{"n":42}`,
			},
		}, nil)
	}

	b.Run("Cold", func(b *testing.B) {
		var maxPeakKB int64
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			eng := NewIsolatedEngine()
			res := eng.Run(context.Background(), sampleScript, 32, 10*time.Second, makeBridge())
			if res.Status != StatusSuccess {
				b.Fatalf("cold run failed: %s", res.Error)
			}
			if res.MemoryPeakKB > maxPeakKB {
				maxPeakKB = res.MemoryPeakKB
			}
		}
		b.ReportMetric(float64(maxPeakKB), "wasm_peak_KB")
	})

	b.Run("Warm", func(b *testing.B) {
		eng := NewEngine()
		if err := eng.Prewarm(context.Background()); err != nil {
			b.Fatalf("prewarm: %v", err)
		}
		var maxPeakKB int64
		b.ResetTimer()
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			res := eng.Run(context.Background(), sampleScript, 32, 10*time.Second, makeBridge())
			if res.Status != StatusSuccess {
				b.Fatalf("warm run failed: %s", res.Error)
			}
			if res.MemoryPeakKB > maxPeakKB {
				maxPeakKB = res.MemoryPeakKB
			}
		}
		b.ReportMetric(float64(maxPeakKB), "wasm_peak_KB")
	})

	b.Run("WarmParallel", func(b *testing.B) {
		eng := NewEngine()
		if err := eng.Prewarm(context.Background()); err != nil {
			b.Fatalf("prewarm: %v", err)
		}
		var maxPeakKB atomic.Int64
		b.ResetTimer()
		b.ReportAllocs()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				res := eng.Run(context.Background(), sampleScript, 32, 10*time.Second, makeBridge())
				if res.Status != StatusSuccess {
					b.Errorf("warm parallel run failed: %s", res.Error)
					return
				}
				for {
					cur := maxPeakKB.Load()
					if res.MemoryPeakKB <= cur || maxPeakKB.CompareAndSwap(cur, res.MemoryPeakKB) {
						break
					}
				}
			}
		})
		b.ReportMetric(float64(maxPeakKB.Load()), "wasm_peak_KB")
	})
}

func TestEngineConnMultipartUpload(t *testing.T) {
	var (
		gotAuth     string
		gotCT       string
		gotModel    string
		gotFilename string
		gotFileCT   string
		gotFileData []byte
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotCT = r.Header.Get("Content-Type")
		mr, err := r.MultipartReader()
		if err != nil {
			http.Error(w, "bad multipart: "+err.Error(), http.StatusBadRequest)
			return
		}
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				http.Error(w, "read part: "+err.Error(), http.StatusBadRequest)
				return
			}
			data, _ := io.ReadAll(part)
			if part.FormName() == "model" {
				gotModel = string(data)
			} else if part.FormName() == "file" {
				gotFilename = part.FileName()
				gotFileCT = part.Header.Get("Content-Type")
				gotFileData = data
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"text":"hello audio"}`))
	}))
	defer srv.Close()

	rawAudio := []byte{0x00, 0x01, 0x02, 0x03, 0xff, 0xfe, 'Q', 'W', 'E', 'N'}
	audioB64 := "data:audio/webm;base64," + base64.StdEncoding.EncodeToString(rawAudio)

	eng := NewEngine()
	bridge := NewHostBridge(ExecMeta{
		RunID:         "mp1",
		ToolSlug:      "demo",
		TriggerSource: "http",
		HTTPTransport: srv.Client().Transport,
		ConnResolver: func(name string) (*ConnSpec, error) {
			if name != "asr" {
				return nil, errors.New("unknown conn")
			}
			return &ConnSpec{
				Name:         "asr",
				ProviderType: "external_http",
				BaseURL:      srv.URL,
				AuthHeaders:  map[string]string{"Authorization": "Bearer secret-asr-tok"},
				SecretValues: []string{"secret-asr-tok"},
				AllowPrivate: true,
			}, nil
		},
	}, nil)

	script := `
		const asr = ctx.conn("asr");
		const resp = asr.post("/audio/transcriptions", {
			multipart: [
				{ name: "model", value: "qwen-asr" },
				{ name: "file", filename: "clip.webm", contentType: "audio/webm", dataBase64: ` + `"` + audioB64 + `"` + ` }
			]
		});
		return ctx.res.json(resp.json(), resp.status);
	`
	res := eng.Run(context.Background(), script, 32, 10*time.Second, bridge)
	if res.Status != StatusSuccess {
		t.Fatalf("expected success, got %q: %s", res.Status, res.Error)
	}
	if gotAuth != "Bearer secret-asr-tok" {
		t.Fatalf("gotAuth = %q", gotAuth)
	}
	if !strings.HasPrefix(gotCT, "multipart/form-data; boundary=") {
		t.Fatalf("gotCT = %q", gotCT)
	}
	if gotModel != "qwen-asr" {
		t.Fatalf("gotModel = %q, want qwen-asr", gotModel)
	}
	if gotFilename != "clip.webm" || gotFileCT != "audio/webm" {
		t.Fatalf("got file meta (%q, %q)", gotFilename, gotFileCT)
	}
	if string(gotFileData) != string(rawAudio) {
		t.Fatalf("gotFileData mismatch: %x vs %x", gotFileData, rawAudio)
	}
}

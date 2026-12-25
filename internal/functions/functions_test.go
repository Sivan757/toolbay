package functions

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/notify"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/service"
)

type fnTestEnv struct {
	app       *pocketbase.PocketBase
	svc       *service.Service
	notifySvc *notify.Service
	fnSvc     *Service
	admin     *auth.Actor
}

func setupFunctionsTestEnv(t *testing.T, profile string, rt http.RoundTripper) *fnTestEnv {
	t.Helper()
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	cfg := &config.Config{
		DataDir:        dir,
		Secret:         "0123456789abcdef0123456789abcdef",
		AdminEmail:     "admin@toolbay.local",
		AdminPassword:  "AdminPassword123!",
		RuntimeProfile: profile,
	}
	if err := schema.EnsureSchema(app, cfg); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	casStore, err := cas.New(dir + "/cas")
	if err != nil {
		t.Fatalf("cas: %v", err)
	}
	svc := service.NewWithOptions(app, casStore, service.OptionsFromConfig(cfg, service.DefaultOptions().URLResolver))
	if err := svc.BootstrapWorkspaces(); err != nil {
		t.Fatalf("bootstrap ws: %v", err)
	}
	notifySvc := notify.NewService(app, notify.ServiceOptions{
		Secret:               cfg.Secret,
		AllowPrivateWebhooks: true,
		Access:               svc,
		PrivateHostProvider: func(scope, workspaceID string) []string {
			if scope == "platform" {
				return svc.GetJobsPrivateHostAllowlist()
			}
			return svc.ResolveEffectivePrivateHosts(workspaceID)
		},
	})
	fnSvc := NewService(app, ServiceOptions{
		Secret:         cfg.Secret,
		Enabled:        true,
		RuntimeProfile: profile,
		Access:         svc,
		Data:           svc,
		Connections:    notifySvc,
		HTTPTransport:  rt,
	})
	svc.SetScriptActionExecutor(fnSvc.ExecuteScriptAction)
	svc.SetToolDeleteHook(func(toolID string) {
		fnSvc.DeleteToolFunctions(toolID)
	})
	return &fnTestEnv{
		app:       app,
		svc:       svc,
		notifySvc: notifySvc,
		fnSvc:     fnSvc,
		admin:     &auth.Actor{ID: "admin-1", Email: "admin@toolbay.local", Name: "Admin", IsAdmin: true},
	}
}

func TestFunctionsCryptoHMACScriptActionAndCascadeDelete(t *testing.T) {
	env := setupFunctionsTestEnv(t, "strict", nil)

	_, _, err := env.svc.Publish(service.PublishInput{
		Slug:      "webhook-bot",
		Name:      "Webhook Bot",
		HTMLBytes: []byte("<html><body>bot</body></html>"),
		Activate:  true,
	}, env.admin)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	toolRec, err := env.svc.FindToolRecord("webhook-bot")
	if err != nil {
		t.Fatal(err)
	}

	// Create HMAC-verifying webhook function
	debugTrue := true
	fn, err := env.fnSvc.CreateFunction("webhook-bot", CreateFunctionInput{
		Name:      "feishu-hook",
		Route:     "/hook/*",
		Methods:   []string{"POST"},
		AuthMode:  AuthModePublic,
		Secrets:   map[string]string{"WEBHOOK_SECRET": "top-secret-hmac-key"},
		DebugLogs: &debugTrue,
		Script: `
			const secret = ctx.secret("WEBHOOK_SECRET");
			const sig = ctx.req.header("x-sig");
			const expected = ctx.crypto.hmacSha256(secret, ctx.req.text);
			const valid = ctx.crypto.timingSafeEqual(sig, expected);
			if (!valid) {
				return ctx.res.json({ ok: false, error: "bad signature" }, 401);
			}
			ctx.log.info("verified webhook for " + ctx.req.params["*"] + " secret=" + secret);
			return ctx.res.json({ ok: true, tail: ctx.req.params["*"], body: ctx.req.json() }, 200);
		`,
	}, env.admin)
	if err != nil {
		t.Fatalf("create function: %v", err)
	}
	if len(fn.SecretsPreview) != 1 || fn.SecretsPreview[0] != "WEBHOOK_SECRET" {
		t.Fatalf("unexpected secrets preview: %+v", fn.SecretsPreview)
	}

	fnRec, params, wrongMethod, _, err := env.fnSvc.FindMatchingFunction(toolRec.Id, "/hook/feishu/events", "POST")
	if err != nil || wrongMethod || params["*"] != "feishu/events" {
		t.Fatalf("route matching failed: err=%v wrongMethod=%v params=%+v", err, wrongMethod, params)
	}

	payload := `{"event":"message","text":"hello"}`
	mac := hmac.New(sha256.New, []byte("top-secret-hmac-key"))
	mac.Write([]byte(payload))
	goodSig := hex.EncodeToString(mac.Sum(nil))

	// 1. Bad signature -> 401
	recBad := httptest.NewRecorder()
	env.fnSvc.InvokeHTTP(context.Background(), toolRec, fnRec, InvokeRequest{
		Method:  "POST",
		Path:    "/hook/feishu/events",
		Params:  params,
		Headers: map[string]string{"x-sig": "deadbeef"},
		Body:    []byte(payload),
	}, recBad)
	if recBad.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on bad signature, got %d: %s", recBad.Code, recBad.Body.String())
	}

	// 2. Valid signature -> 200 + secret redacted in logs!
	recGood := httptest.NewRecorder()
	env.fnSvc.InvokeHTTP(context.Background(), toolRec, fnRec, InvokeRequest{
		Method:  "POST",
		Path:    "/hook/feishu/events",
		Params:  params,
		Headers: map[string]string{"x-sig": goodSig},
		Body:    []byte(payload),
	}, recGood)
	if recGood.Code != http.StatusOK {
		t.Fatalf("expected 200 on good signature, got %d: %s", recGood.Code, recGood.Body.String())
	}
	var respBody map[string]any
	if err := json.Unmarshal(recGood.Body.Bytes(), &respBody); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if respBody["ok"] != true || respBody["tail"] != "feishu/events" {
		t.Fatalf("unexpected response body: %+v", respBody)
	}

	// Verify async log buffer flush & secret redaction
	logs, err := env.fnSvc.ListLogs("webhook-bot", fn.ID, "", 10, env.admin)
	if err != nil || len(logs) < 2 {
		t.Fatalf("expected >=2 logs after flush, err=%v len=%d", err, len(logs))
	}
	for _, lg := range logs {
		if strings.Contains(lg.Logs, "top-secret-hmac-key") {
			t.Fatalf("raw secret leaked into function log: %s", lg.Logs)
		}
	}

	// 3. Test kind:"script" action in toolbay.api.json (inline + read_only guard)
	spec := `{
		"version": "1",
		"actions": [
			{
				"name": "compute_hash",
				"kind": "script",
				"read_only": true,
				"script": "return { sha: ctx.crypto.sha256(ctx.input.text), doubled: ctx.input.n * 2 };",
				"params": [
					{"name": "text", "type": "string", "required": true},
					{"name": "n", "type": "integer", "required": true}
				]
			}
		]
	}`
	if _, _, err := env.svc.SetAppAPISpec("webhook-bot", spec); err != nil {
		t.Fatalf("SetAppAPISpec: %v", err)
	}
	actRes, err := env.svc.ExecuteAppActionWithContext(context.Background(), "webhook-bot", "compute_hash", map[string]any{
		"text": "toolbay",
		"n":    21,
	}, env.admin, "admin")
	if err != nil {
		t.Fatalf("ExecuteAppAction script: %v", err)
	}
	inner := actRes["result"].(map[string]any)
	if inner["doubled"] != float64(42) || len(inner["sha"].(string)) != 64 {
		t.Fatalf("unexpected script action result: %+v", actRes)
	}

	// 4. Cascade delete when tool is removed
	if err := env.svc.DeleteTool("webhook-bot", env.admin); err != nil {
		t.Fatalf("DeleteTool: %v", err)
	}
	fnCount, _ := env.app.CountRecords(schema.ColFunctions, nil)
	logCount, _ := env.app.CountRecords(schema.ColFunctionLogs, nil)
	if fnCount != 0 || logCount != 0 {
		t.Fatalf("expected 0 functions/logs after tool cascade delete, got fn=%d logs=%d", fnCount, logCount)
	}
}

func TestProxyStreamZeroWasmHeldAndRedactedDryRun(t *testing.T) {
	// Channel to pause mid-stream so we can assert realtime pool active count == 0 WHILE streaming!
	firstChunkSent := make(chan struct{})
	releaseStream := make(chan struct{})
	var gotUpstreamAuth string

	upstreamLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUpstreamAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fl, _ := w.(http.Flusher)
		_, _ = io.WriteString(w, "data: {\"delta\":\"hello \"}\n\n")
		if fl != nil {
			fl.Flush()
		}
		close(firstChunkSent)
		<-releaseStream
		_, _ = io.WriteString(w, "data: {\"delta\":\"world\"}\n\ndata: [DONE]\n\n")
		if fl != nil {
			fl.Flush()
		}
	}))
	defer upstreamLLM.Close()

	rewriteTransport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		cloned := req.Clone(req.Context())
		u, _ := url.Parse(upstreamLLM.URL)
		cloned.URL.Scheme = u.Scheme
		cloned.URL.Host = u.Host
		cloned.Host = u.Host
		return upstreamLLM.Client().Transport.RoundTrip(cloned)
	})

	env := setupFunctionsTestEnv(t, "strict", rewriteTransport)
	_, _, err := env.svc.Publish(service.PublishInput{
		Slug:      "ai-chat",
		Name:      "AI Chat",
		HTMLBytes: []byte("<html><body>chat</body></html>"),
		Activate:  true,
	}, env.admin)
	if err != nil {
		t.Fatal(err)
	}
	toolRec, err := env.svc.FindToolRecord("ai-chat")
	if err != nil {
		t.Fatal(err)
	}

	// Register platform llm_provider connection with a public hostname (routed to httptest mock via rewriteTransport)
	_, err = env.notifySvc.CreateConnection(notify.CreateConnectionInput{
		Name:         "corp-llm",
		Scope:        "platform",
		ProviderType: notify.ProviderTypeLLMProvider,
		Config: map[string]any{
			"base_url":      "https://llm.example.com/v1",
			"api_key":       "sk-never-leak-this-secret-42",
			"default_model": "gpt-4o-mini",
			"protocol":      "openai_compatible",
		},
	}, env.admin)
	if err != nil {
		t.Fatalf("create llm conn: %v", err)
	}

	fn, err := env.fnSvc.CreateFunction("ai-chat", CreateFunctionInput{
		Name:     "chat-stream",
		Route:    "/chat",
		Methods:  []string{"POST"},
		AuthMode: AuthModePublic,
		Script: `
			const llm = ctx.conn("corp-llm");
			return llm.proxyStream("/chat/completions", {
				method: "POST",
				mode: "sse",
				json: { model: llm.default_model, stream: true, messages: [{ role: "user", content: "hi" }] }
			});
		`,
	}, env.admin)
	if err != nil {
		t.Fatalf("create chat-stream: %v", err)
	}

	// 1. /test dry-run returns redacted stream_directive with ZERO raw header values!
	testRes, err := env.fnSvc.TestFunction(context.Background(), "ai-chat", fn.ID, FunctionTestInput{
		Method: "POST",
		JSON:   map[string]any{"prompt": "hi"},
		DryRun: true,
	}, env.admin)
	if err != nil {
		t.Fatalf("TestFunction: %v", err)
	}
	if testRes.Status != StatusStreamed || testRes.StreamDirective == nil {
		t.Fatalf("expected redacted stream_directive, got %+v", testRes)
	}
	rawTestJSON, _ := json.Marshal(testRes)
	if strings.Contains(string(rawTestJSON), "sk-never-leak-this-secret-42") {
		t.Fatalf("SECRET LEAKED in TestFunction response: %s", string(rawTestJSON))
	}

	// 2. Live streaming call: verify pool.Active() == 0 WHILE upstream SSE stream is open!
	fnRec, _, _, _, err := env.fnSvc.FindMatchingFunction(toolRec.Id, "/chat", "POST")
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		env.fnSvc.InvokeHTTP(context.Background(), toolRec, fnRec, InvokeRequest{
			Method: "POST",
			Path:   "/chat",
			Body:   []byte(`{"prompt":"hi"}`),
		}, rec)
	}()

	select {
	case <-firstChunkSent:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first SSE chunk")
	}

	// Assert Wasm instance & realtime pool slot are ALREADY released while SSE stream is open!
	if active := env.fnSvc.pool.Active(); active != 0 {
		close(releaseStream)
		t.Fatalf("expected 0 active Wasm slots during Stage-2 Go SSE streaming, got %d", active)
	}

	close(releaseStream)
	<-doneCh

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 SSE response, got %d: %s", rec.Code, rec.Body.String())
	}
	if gotUpstreamAuth != "Bearer sk-never-leak-this-secret-42" {
		t.Fatalf("expected host-injected llm auth header, got %q", gotUpstreamAuth)
	}
	if !strings.Contains(rec.Body.String(), `"delta":"hello "`) || !strings.Contains(rec.Body.String(), `"delta":"world"`) {
		t.Fatalf("missing SSE chunks in streamed response: %s", rec.Body.String())
	}
}

func TestStrictVsIntranetProfileRBAC(t *testing.T) {
	dev := &auth.Actor{ID: "dev-user-1", Email: "dev@corp.local", Name: "Dev"}

	for _, tc := range []struct {
		profile   string
		wantError bool
	}{
		{profile: "strict", wantError: true},
		{profile: "intranet", wantError: false},
	} {
		t.Run(tc.profile, func(t *testing.T) {
			env := setupFunctionsTestEnv(t, tc.profile, nil)
			ws, err := env.svc.CreateWorkspace(service.CreateWorkspaceInput{Slug: "dev-space", Name: "Dev Space"}, env.admin)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = env.svc.EnsureUserProfile(dev, "")
			if _, err := env.svc.AddWorkspaceMember(ws.ID, service.AddWorkspaceMemberInput{UserID: dev.ID, Role: "developer"}, env.admin); err != nil {
				t.Fatal(err)
			}
			_, _, err = env.svc.Publish(service.PublishInput{
				Slug:        "dev-tool",
				Name:        "Dev Tool",
				WorkspaceID: ws.ID,
				HTMLBytes:   []byte("<html><body>ok</body></html>"),
				Activate:    true,
			}, dev)
			if err != nil {
				t.Fatalf("publish by dev: %v", err)
			}

			_, createErr := env.fnSvc.CreateFunction("dev-tool", CreateFunctionInput{
				Name:     "echo",
				Route:    "/echo",
				Methods:  []string{"POST"},
				AuthMode: AuthModePublic,
				Script:   `return { ok: true };`,
			}, dev)
			if tc.wantError && !errors.Is(createErr, ErrForbidden) {
				t.Fatalf("expected ErrForbidden for developer in strict profile, got %v", createErr)
			}
			if !tc.wantError && createErr != nil {
				t.Fatalf("expected developer to create function in intranet profile, got %v", createErr)
			}
		})
	}
}

func TestWorkspacePrivateHostGrantIsolationAtRuntime(t *testing.T) {
	// Custom transport simulating internal RFC1918 hosts without needing real DNS.
	mockRT := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"host":"` + req.URL.Hostname() + `"}`)),
		}, nil
	})
	env := setupFunctionsTestEnv(t, "intranet", mockRT)

	wsA, err := env.svc.CreateWorkspace(service.CreateWorkspaceInput{Slug: "iso-a", Name: "Iso A"}, env.admin)
	if err != nil {
		t.Fatal(err)
	}
	wsB, err := env.svc.CreateWorkspace(service.CreateWorkspaceInput{Slug: "iso-b", Name: "Iso B"}, env.admin)
	if err != nil {
		t.Fatal(err)
	}

	// Platform pool allows two RFC1918 intranet IPs
	pool := []string{"10.10.1.10", "10.10.2.20"}
	if _, err := env.svc.UpdateRuntimeSettings(service.UpdateRuntimeSettingsInput{
		PlatformPrivateHostAllowlist: &pool,
	}); err != nil {
		t.Fatal(err)
	}
	// Grant 10.10.1.10 ONLY to wsA, and 10.10.2.20 ONLY to wsB
	if _, err := env.svc.SetWorkspacePrivateHosts(wsA.ID, []string{"10.10.1.10"}, env.admin); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.SetWorkspacePrivateHosts(wsB.ID, []string{"10.10.2.20"}, env.admin); err != nil {
		t.Fatal(err)
	}

	_, _, err = env.svc.Publish(service.PublishInput{
		Slug:        "tool-ws-a",
		Name:        "Tool WS A",
		WorkspaceID: wsA.ID,
		HTMLBytes:   []byte("<html><body>A</body></html>"),
		Activate:    true,
	}, env.admin)
	if err != nil {
		t.Fatal(err)
	}

	// Function in wsA declares both IPs in allowed_hosts, tries calling its own granted host (allowed) and wsB's host (MUST be blocked!)
	fnOwn, err := env.fnSvc.CreateFunction("tool-ws-a", CreateFunctionInput{
		Name:         "call-own",
		Route:        "/own",
		Methods:      []string{"GET"},
		AuthMode:     AuthModePublic,
		AllowedHosts: []string{"10.10.1.10"},
		Script:       `const r = ctx.http.get("http://10.10.1.10/status"); return { status: r.status, body: r.json() };`,
	}, env.admin)
	if err != nil {
		t.Fatal(err)
	}
	fnCross, err := env.fnSvc.CreateFunction("tool-ws-a", CreateFunctionInput{
		Name:         "call-cross",
		Route:        "/cross",
		Methods:      []string{"GET"},
		AuthMode:     AuthModePublic,
		AllowedHosts: []string{"10.10.2.20"},
		Script:       `const r = ctx.http.get("http://10.10.2.20/secret"); return { status: r.status };`,
	}, env.admin)
	if err != nil {
		t.Fatal(err)
	}

	resOwn, err := env.fnSvc.TestFunction(context.Background(), "tool-ws-a", fnOwn.ID, FunctionTestInput{Method: "GET"}, env.admin)
	if err != nil || resOwn.Status != StatusOK {
		t.Fatalf("expected wsA granted host 10.10.1.10 to succeed, err=%v res=%+v", err, resOwn)
	}

	resCross, err := env.fnSvc.TestFunction(context.Background(), "tool-ws-a", fnCross.ID, FunctionTestInput{Method: "GET"}, env.admin)
	if err != nil {
		t.Fatalf("unexpected transport error: %v", err)
	}
	if resCross.Status == StatusOK {
		t.Fatalf("SECURITY FAILURE: wsA reached wsB private host 10.10.2.20! res=%+v", resCross)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

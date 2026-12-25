package sandboxjs

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Sivan757/toolbay/internal/netguard"
)

type trackingFlusherRecorder struct {
	*httptest.ResponseRecorder
	mu      sync.Mutex
	flushes int
}

func newTrackingRecorder() *trackingFlusherRecorder {
	return &trackingFlusherRecorder{ResponseRecorder: httptest.NewRecorder()}
}

func (r *trackingFlusherRecorder) Flush() {
	r.mu.Lock()
	r.flushes++
	r.mu.Unlock()
	r.ResponseRecorder.Flush()
}

func (r *trackingFlusherRecorder) FlushCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.flushes
}

func TestStreamProxySSEImmediateFlushAndHeaderStripping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-live-999" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Header.Get("X-Hop-Secret") != "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Set-Cookie", "session=stolen; HttpOnly")
		w.Header().Set("X-Powered-By", "upstream-internal")
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
		w.Header().Set("Connection", "keep-alive, X-Custom-Hop")
		w.Header().Set("X-Custom-Hop", "must-strip")
		w.Header().Set("X-Request-Id", "req-abc")
		w.WriteHeader(http.StatusOK)

		flusher, _ := w.(http.Flusher)
		for i := 1; i <= 3; i++ {
			_, _ = fmt.Fprintf(w, "data: chunk-%d\n\n", i)
			if flusher != nil {
				flusher.Flush()
			}
			time.Sleep(15 * time.Millisecond)
		}
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	proxy := NewStreamProxy(StreamProxyConfig{
		IdleTimeout: 2 * time.Second,
		MaxDuration: 5 * time.Second,
		Transport:   srv.Client().Transport,
	})
	rec := newTrackingRecorder()

	res, err := proxy.Forward(context.Background(), rec, &ProxyStreamDirective{
		URL:    srv.URL + "/v1/chat/completions",
		Method: http.MethodPost,
		Headers: map[string]string{
			"Authorization": "Bearer sk-live-999",
			"Connection":    "X-Hop-Secret",
			"X-Hop-Secret":  "should-not-forward",
		},
		Body:         []byte(`{"stream":true}`),
		Mode:         "sse",
		AllowPrivate: true,
		AllowedHost:  u.Hostname(),
	})
	if err != nil {
		t.Fatalf("Forward failed: %v", err)
	}
	if res.StatusCode != http.StatusOK || !res.HeadersSent || res.BytesWritten == 0 {
		t.Fatalf("unexpected StreamResult: %+v", res)
	}
	if rec.FlushCount() < 3 {
		t.Fatalf("expected immediate flush on each SSE chunk, got %d flushes", rec.FlushCount())
	}
	body := rec.Body.String()
	for i := 1; i <= 3; i++ {
		if !strings.Contains(body, fmt.Sprintf("data: chunk-%d\n\n", i)) {
			t.Fatalf("missing SSE chunk %d in body: %q", i, body)
		}
	}
	// Stripped sensitive & hop-by-hop response headers.
	for _, stripped := range []string{"Set-Cookie", "X-Powered-By", "Content-Security-Policy", "X-Custom-Hop", "Connection"} {
		if got := rec.Header().Get(stripped); got != "" {
			t.Fatalf("expected response header %s to be stripped, got %q", stripped, got)
		}
	}
	// Preserved safe headers + anti-buffering headers.
	if rec.Header().Get("X-Request-Id") != "req-abc" {
		t.Fatalf("expected X-Request-Id preserved, got %q", rec.Header().Get("X-Request-Id"))
	}
	if rec.Header().Get("X-Accel-Buffering") != "no" {
		t.Fatalf("expected X-Accel-Buffering: no, got %q", rec.Header().Get("X-Accel-Buffering"))
	}
	if !strings.Contains(rec.Header().Get("Cache-Control"), "no-cache") {
		t.Fatalf("expected no-cache Cache-Control, got %q", rec.Header().Get("Cache-Control"))
	}
}

func TestStreamProxyStreamableHTTPAndNoRedirects(t *testing.T) {
	redirectTargetHit := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectTargetHit = true
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, target.URL, http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Mcp-Session-Id", "sess-mcp-42")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"tools":[]}}`))
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	proxy := NewStreamProxy(StreamProxyConfig{
		IdleTimeout: 2 * time.Second,
		MaxDuration: 5 * time.Second,
		Transport:   srv.Client().Transport,
	})

	// 1. Streamable HTTP MCP preserves Mcp-Session-Id.
	rec1 := httptest.NewRecorder()
	res1, err := proxy.Forward(context.Background(), rec1, &ProxyStreamDirective{
		URL:          srv.URL + "/mcp",
		Method:       http.MethodPost,
		Mode:         "streamable_http",
		Body:         []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`),
		AllowPrivate: true,
		AllowedHost:  u.Hostname(),
	})
	if err != nil || res1.StatusCode != http.StatusOK {
		t.Fatalf("streamable_http failed: res=%+v err=%v", res1, err)
	}
	if rec1.Header().Get("Mcp-Session-Id") != "sess-mcp-42" {
		t.Fatalf("expected Mcp-Session-Id preserved, got %q", rec1.Header().Get("Mcp-Session-Id"))
	}

	// 2. 302 redirect is NOT followed.
	rec2 := httptest.NewRecorder()
	res2, err := proxy.Forward(context.Background(), rec2, &ProxyStreamDirective{
		URL:          srv.URL + "/redirect",
		Method:       http.MethodGet,
		AllowPrivate: true,
		AllowedHost:  u.Hostname(),
	})
	if err != nil {
		t.Fatalf("redirect request returned error: %v", err)
	}
	if res2.StatusCode != http.StatusFound || redirectTargetHit {
		t.Fatalf("expected unfollowed 302, got status=%d hit=%v", res2.StatusCode, redirectTargetHit)
	}
}

func TestStreamProxyIdleTimeoutAndMaxDuration(t *testing.T) {
	// 1. Idle timeout triggers when upstream stalls mid-stream.
	stallDone := make(chan struct{})
	stallSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("data: first\n\n"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case <-r.Context().Done():
		case <-stallDone:
		}
	}))
	defer func() {
		close(stallDone)
		stallSrv.Close()
	}()

	su, _ := url.Parse(stallSrv.URL)
	proxy := NewStreamProxy(StreamProxyConfig{
		IdleTimeout: 120 * time.Millisecond,
		MaxDuration: 5 * time.Second,
		Transport:   stallSrv.Client().Transport,
	})
	rec := httptest.NewRecorder()
	res, err := proxy.Forward(context.Background(), rec, &ProxyStreamDirective{
		URL:          stallSrv.URL,
		Method:       http.MethodGet,
		Mode:         "sse",
		AllowPrivate: true,
		AllowedHost:  su.Hostname(),
	})
	if !errors.Is(err, ErrStreamIdleTimeout) || !res.TimedOutIdle || !res.HeadersSent {
		t.Fatalf("expected ErrStreamIdleTimeout, got res=%+v err=%v", res, err)
	}

	// 2. Hard max duration triggers even when upstream keeps dripping bytes before idle timeout.
	dripDone := make(chan struct{})
	dripSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		ticker := time.NewTicker(30 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-dripDone:
				return
			case <-ticker.C:
				_, _ = w.Write([]byte("data: tick\n\n"))
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
			}
		}
	}))
	defer func() {
		close(dripDone)
		dripSrv.Close()
	}()

	du, _ := url.Parse(dripSrv.URL)
	proxy2 := NewStreamProxy(StreamProxyConfig{
		IdleTimeout: 1 * time.Second,
		MaxDuration: 180 * time.Millisecond,
		Transport:   dripSrv.Client().Transport,
	})
	rec2 := httptest.NewRecorder()
	res2, err2 := proxy2.Forward(context.Background(), rec2, &ProxyStreamDirective{
		URL:          dripSrv.URL,
		Method:       http.MethodGet,
		Mode:         "sse",
		AllowPrivate: true,
		AllowedHost:  du.Hostname(),
	})
	if !errors.Is(err2, ErrStreamMaxDuration) || !res2.TimedOutMax || !res2.HeadersSent {
		t.Fatalf("expected ErrStreamMaxDuration, got res=%+v err=%v", res2, err2)
	}
}

func TestStreamProxySSRFAndMetadataHardBlocked(t *testing.T) {
	// Production StreamProxy (Transport == nil) must reuse shared clients (no per-request Transport leak)
	// and ALWAYS block metadata and loopback even if AllowPrivate is true.
	proxy := NewStreamProxy(StreamProxyConfig{
		IdleTimeout: time.Second,
		MaxDuration: 2 * time.Second,
	})
	if proxy.publicClient == nil || proxy.privateClient == nil || proxy.publicClient == proxy.privateClient {
		t.Fatal("expected distinct shared publicClient and privateClient on StreamProxy")
	}
	if proxy.clientFor(&ProxyStreamDirective{AllowPrivate: false}) != proxy.publicClient {
		t.Fatal("expected public directive to use shared publicClient")
	}
	if proxy.clientFor(&ProxyStreamDirective{AllowPrivate: true}) != proxy.privateClient {
		t.Fatal("expected private directive to use shared privateClient")
	}
	for _, target := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://[fd00:ec2::254]/latest/meta-data/",
		"http://metadata.google.internal/computeMetadata/v1/",
		"http://127.0.0.1:6080/api/toolbay/admin/settings",
		"http://localhost:6080/api/toolbay/admin/settings",
	} {
		rec := httptest.NewRecorder()
		res, err := proxy.Forward(context.Background(), rec, &ProxyStreamDirective{
			URL:          target,
			Method:       http.MethodGet,
			AllowPrivate: true,
		})
		if !errors.Is(err, netguard.ErrBlockedTarget) || res.HeadersSent {
			t.Fatalf("expected ErrBlockedTarget before headers for %s, got res=%+v err=%v", target, res, err)
		}
	}
}

func TestTwoStageWasmDestroyBeforeConcurrentSSEStreaming(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		for i := 0; i < 3; i++ {
			_, _ = fmt.Fprintf(w, "data: token-%d\n\n", i)
			if flusher != nil {
				flusher.Flush()
			}
			time.Sleep(10 * time.Millisecond)
		}
	}))
	defer srv.Close()

	eng := NewEngine()
	if err := eng.Prewarm(context.Background()); err != nil {
		t.Fatalf("prewarm: %v", err)
	}
	u, _ := url.Parse(srv.URL)
	proxy := NewStreamProxy(StreamProxyConfig{
		IdleTimeout: 5 * time.Second,
		MaxDuration: 10 * time.Second,
		Transport:   srv.Client().Transport,
	})

	const concurrency = 24
	var activeWasm atomic.Int64
	var wg sync.WaitGroup
	errCh := make(chan error, concurrency)

	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			activeWasm.Add(1)
			bridge := NewHostBridge(ExecMeta{
				RunID:                "two_stage",
				ToolSlug:             "ai-chat",
				AllowedHosts:         []string{u.Hostname()},
				PrivateHostAllowlist: map[string]struct{}{u.Hostname(): {}},
				HTTPTransport:        srv.Client().Transport,
			}, nil)
			execRes := eng.Run(context.Background(), `
				return ctx.proxyStream({
					url: "`+srv.URL+`/stream",
					method: "POST",
					json: { stream: true },
					mode: "sse"
				});
			`, 32, 5*time.Second, bridge)
			// Wasm instance is completely closed before Run returns.
			activeWasm.Add(-1)
			if execRes.Status != StatusSuccess || execRes.ProxyStream == nil {
				errCh <- fmt.Errorf("stage 1 failed: status=%q err=%q", execRes.Status, execRes.Error)
				return
			}
			rec := httptest.NewRecorder()
			sRes, err := proxy.Forward(context.Background(), rec, execRes.ProxyStream)
			if err != nil || sRes.StatusCode != http.StatusOK || !strings.Contains(rec.Body.String(), "data: token-2") {
				errCh <- fmt.Errorf("stage 2 failed: res=%+v err=%v body=%q", sRes, err, rec.Body.String())
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
	if activeWasm.Load() != 0 {
		t.Fatalf("expected 0 active Wasm instances, got %d", activeWasm.Load())
	}
}

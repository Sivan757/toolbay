package sandboxjs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Sivan757/toolbay/internal/netguard"
)

var (
	// ErrStreamInvalidDirective indicates a nil or malformed ProxyStreamDirective.
	ErrStreamInvalidDirective = errors.New("invalid proxy stream directive")
	// ErrStreamIdleTimeout indicates the upstream sent no bytes within the idle timeout window.
	ErrStreamIdleTimeout = errors.New("upstream stream idle timeout")
	// ErrStreamMaxDuration indicates the stream reached the hard maximum duration ceiling.
	ErrStreamMaxDuration = errors.New("upstream stream max duration exceeded")

	hopByHopHeaders = map[string]struct{}{
		"connection":          {},
		"keep-alive":          {},
		"proxy-authenticate":  {},
		"proxy-authorization": {},
		"te":                  {},
		"trailer":             {},
		"trailers":            {},
		"transfer-encoding":   {},
		"upgrade":             {},
		"proxy-connection":    {},
	}

	sensitiveRespHeaders = map[string]struct{}{
		"set-cookie":                          {},
		"set-cookie2":                         {},
		"content-security-policy":             {},
		"content-security-policy-report-only": {},
		"strict-transport-security":           {},
		"x-frame-options":                     {},
		"access-control-allow-origin":         {},
		"access-control-allow-credentials":    {},
		"access-control-allow-headers":        {},
		"access-control-allow-methods":        {},
		"access-control-expose-headers":       {},
		"server":                              {},
		"x-powered-by":                        {},
		"www-authenticate":                    {},
	}

	streamBufPool = sync.Pool{
		New: func() any {
			buf := make([]byte, 32*1024)
			return &buf
		},
	}
)

type streamDialScopeKey struct{}

type streamDialScope struct {
	allowPrivate bool
	allowedHost  string
}

// StreamProxyConfig configures the Go-native zero-copy HTTP/SSE/Streamable HTTP proxy.
type StreamProxyConfig struct {
	IdleTimeout  time.Duration     // default 60s
	MaxDuration  time.Duration     // default 5m (300s)
	DialTimeout  time.Duration     // default 5s
	BlockedPorts []int             // optional loopback ports to block (defense-in-depth)
	UserAgent    string            // default "ToolBay-StreamProxy/1.0"
	Transport    http.RoundTripper // test-only override; nil builds SSRF-guarded transport
}

// StreamResult reports the outcome and transfer metrics of one StreamProxy.Forward call.
type StreamResult struct {
	StatusCode   int
	BytesWritten int64
	DurationMs   int64
	HeadersSent  bool
	TimedOutIdle bool
	TimedOutMax  bool
	ClientClosed bool
}

// StreamProxy executes a validated ProxyStreamDirective using Go's native net/http transport
// after the QuickJS/Wasm sandbox instance has already been destroyed.
type StreamProxy struct {
	idleTimeout   time.Duration
	maxDuration   time.Duration
	dialTimeout   time.Duration
	blockedPorts  []int
	userAgent     string
	transport     http.RoundTripper // optional test override
	publicClient  *http.Client      // shared pooled transport for public targets (strict SSRF)
	privateClient *http.Client      // shared non-keepalive transport for allowlisted private targets (per-request dial policy)
}

// NewStreamProxy creates a StreamProxy with safe defaults (60s idle timeout, 5m hard cap).
func NewStreamProxy(cfg StreamProxyConfig) *StreamProxy {
	idle := cfg.IdleTimeout
	if idle <= 0 {
		idle = DefaultStreamIdleTimeout
	}
	maxDur := cfg.MaxDuration
	if maxDur <= 0 {
		maxDur = DefaultStreamMaxDuration
	}
	dialTO := cfg.DialTimeout
	if dialTO <= 0 {
		dialTO = 5 * time.Second
	}
	ua := strings.TrimSpace(cfg.UserAgent)
	if ua == "" {
		ua = "ToolBay-StreamProxy/1.0"
	}
	blockedPorts := append([]int(nil), cfg.BlockedPorts...)
	p := &StreamProxy{
		idleTimeout:  idle,
		maxDuration:  maxDur,
		dialTimeout:  dialTO,
		blockedPorts: blockedPorts,
		userAgent:    ua,
		transport:    cfg.Transport,
	}
	if cfg.Transport == nil {
		dialer := &net.Dialer{Timeout: dialTO}
		noRedirect := func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
		publicTr := &http.Transport{
			Proxy:                 nil,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          64,
			MaxIdleConnsPerHost:   16,
			IdleConnTimeout:       30 * time.Second,
			TLSHandshakeTimeout:   5 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
			DialContext: netguard.SafeDialContextWithPolicy(dialer, net.DefaultResolver, netguard.DialPolicy{
				AllowPrivateHost: nil,
				AllowLoopback:    false,
				BlockedPorts:     blockedPorts,
			}),
		}
		// DisableKeepAlives prevents cross-workspace reuse of private connections and ensures
		// zero idle FD/goroutine retention for private-allowlisted streams.
		privateTr := &http.Transport{
			Proxy:                 nil,
			DisableKeepAlives:     true,
			TLSHandshakeTimeout:   5 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				scope, _ := ctx.Value(streamDialScopeKey{}).(streamDialScope)
				dialFn := netguard.SafeDialContextWithPolicy(dialer, net.DefaultResolver, netguard.DialPolicy{
					AllowPrivateHost: func(host string) bool {
						if !scope.allowPrivate || scope.allowedHost == "" {
							return false
						}
						clean := strings.ToLower(strings.TrimRight(strings.TrimSpace(host), "."))
						return clean == scope.allowedHost
					},
					AllowLoopback: false,
					BlockedPorts:  blockedPorts,
				})
				return dialFn(ctx, network, addr)
			},
		}
		p.publicClient = &http.Client{Transport: publicTr, CheckRedirect: noRedirect}
		p.privateClient = &http.Client{Transport: privateTr, CheckRedirect: noRedirect}
	}
	return p
}

func (p *StreamProxy) clientFor(directive *ProxyStreamDirective) *http.Client {
	if p.transport != nil {
		return &http.Client{
			Transport: p.transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	if directive.AllowPrivate {
		return p.privateClient
	}
	return p.publicClient
}

func parseConnectionTokens(vals []string) map[string]struct{} {
	if len(vals) == 0 {
		return nil
	}
	out := make(map[string]struct{})
	for _, v := range vals {
		for _, tok := range strings.Split(v, ",") {
			clean := strings.ToLower(strings.TrimSpace(tok))
			if clean != "" {
				out[clean] = struct{}{}
			}
		}
	}
	return out
}

// Forward executes directive against upstream and streams the response directly into w with immediate flushing.
// If an error occurs before upstream headers are forwarded, StreamResult.HeadersSent is false so the caller
// may still write an HTTP error response.
func (p *StreamProxy) Forward(ctx context.Context, w http.ResponseWriter, directive *ProxyStreamDirective) (StreamResult, error) {
	start := time.Now()
	if p == nil || directive == nil {
		return StreamResult{}, fmt.Errorf("%w: missing proxy or directive", ErrStreamInvalidDirective)
	}
	if w == nil {
		return StreamResult{}, fmt.Errorf("%w: nil response writer", ErrStreamInvalidDirective)
	}
	if ctx == nil {
		ctx = context.Background()
	}

	method := strings.ToUpper(strings.TrimSpace(directive.Method))
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead:
	default:
		return StreamResult{}, fmt.Errorf("%w: unsupported method %q", ErrStreamInvalidDirective, directive.Method)
	}

	// Defense-in-depth URL & SSRF validation even though HostBridge already validated the directive.
	allowLoopbackForTest := p.transport != nil
	parsedURL, err := netguard.ValidateSandboxOutboundURL(directive.URL, directive.AllowPrivate, allowLoopbackForTest)
	if err != nil {
		return StreamResult{}, err
	}

	maxDur := p.maxDuration
	if directive.Timeout > 0 && directive.Timeout < maxDur {
		maxDur = directive.Timeout
	}
	idleTO := p.idleTimeout
	if directive.IdleTimeout > 0 && directive.IdleTimeout < idleTO {
		idleTO = directive.IdleTimeout
	}

	maxCtx, cancelMax := context.WithTimeout(ctx, maxDur)
	defer cancelMax()

	reqCtx, cancelReq := context.WithCancel(maxCtx)
	defer cancelReq()
	if directive.AllowPrivate {
		allowedHost := strings.ToLower(strings.TrimRight(strings.TrimSpace(directive.AllowedHost), "."))
		if allowedHost == "" {
			allowedHost = strings.ToLower(strings.TrimRight(strings.TrimSpace(parsedURL.Hostname()), "."))
		}
		reqCtx = context.WithValue(reqCtx, streamDialScopeKey{}, streamDialScope{
			allowPrivate: true,
			allowedHost:  allowedHost,
		})
	}

	var timedOutIdle atomic.Bool
	idleTimer := time.AfterFunc(idleTO, func() {
		timedOutIdle.Store(true)
		cancelReq()
	})
	defer idleTimer.Stop()

	var bodyReader io.Reader
	if len(directive.Body) > 0 {
		bodyReader = bytes.NewReader(directive.Body)
	}
	req, err := http.NewRequestWithContext(reqCtx, method, parsedURL.String(), bodyReader)
	if err != nil {
		return StreamResult{}, err
	}

	// Strip hop-by-hop headers (plus any tokens listed in Connection) on outbound request.
	reqConnTokens := make(map[string]struct{})
	for k, v := range directive.Headers {
		if strings.EqualFold(strings.TrimSpace(k), "connection") {
			for tok := range parseConnectionTokens([]string{v}) {
				reqConnTokens[tok] = struct{}{}
			}
		}
	}
	hasAcceptEncoding := false
	for k, v := range directive.Headers {
		lk := strings.ToLower(strings.TrimSpace(k))
		if lk == "" || lk == "host" || lk == "content-length" {
			continue
		}
		if _, hop := hopByHopHeaders[lk]; hop {
			continue
		}
		if _, dynHop := reqConnTokens[lk]; dynHop {
			continue
		}
		if lk == "accept-encoding" {
			hasAcceptEncoding = true
		}
		req.Header.Set(k, v)
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", p.userAgent)
	}
	// Prevent upstream gzip buffering on SSE / Streamable HTTP streams unless explicitly requested.
	if !hasAcceptEncoding && (directive.Mode == "sse" || directive.Mode == "streamable_http") {
		req.Header.Set("Accept-Encoding", "identity")
	}

	client := p.clientFor(directive)
	resp, err := client.Do(req)
	if err != nil {
		res := StreamResult{DurationMs: time.Since(start).Milliseconds()}
		if timedOutIdle.Load() {
			res.TimedOutIdle = true
			return res, ErrStreamIdleTimeout
		}
		if errors.Is(maxCtx.Err(), context.DeadlineExceeded) {
			res.TimedOutMax = true
			return res, ErrStreamMaxDuration
		}
		return res, err
	}
	defer resp.Body.Close()

	// Upstream responded with headers; reset idle timer for the body streaming loop.
	idleTimer.Reset(idleTO)

	// Extend server write deadline so long SSE streams (up to maxDur) are not killed by http.Server.WriteTimeout.
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(maxDur + 5*time.Second))

	respConnTokens := parseConnectionTokens(resp.Header.Values("Connection"))
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	isSSE := directive.Mode == "sse" || strings.Contains(contentType, "text/event-stream")
	isStreamable := directive.Mode == "streamable_http"

	dstHeaders := w.Header()
	for k, vals := range resp.Header {
		lk := strings.ToLower(strings.TrimSpace(k))
		if lk == "" {
			continue
		}
		if _, hop := hopByHopHeaders[lk]; hop {
			continue
		}
		if _, dynHop := respConnTokens[lk]; dynHop {
			continue
		}
		if _, sens := sensitiveRespHeaders[lk]; sens {
			continue
		}
		if (isSSE || isStreamable) && lk == "content-length" && strings.Contains(contentType, "text/event-stream") {
			continue
		}
		for _, v := range vals {
			dstHeaders.Add(k, v)
		}
	}
	if isSSE || (isStreamable && strings.Contains(contentType, "text/event-stream")) {
		if dstHeaders.Get("Cache-Control") == "" {
			dstHeaders.Set("Cache-Control", "no-cache, no-transform")
		}
		dstHeaders.Set("X-Accel-Buffering", "no")
	} else if isStreamable {
		dstHeaders.Set("X-Accel-Buffering", "no")
	}

	w.WriteHeader(resp.StatusCode)
	flusher, hasFlusher := w.(http.Flusher)
	if hasFlusher {
		flusher.Flush()
	} else {
		_ = rc.Flush()
	}

	res := StreamResult{
		StatusCode:  resp.StatusCode,
		HeadersSent: true,
	}

	bufPtr := streamBufPool.Get().(*[]byte)
	buf := *bufPtr
	defer streamBufPool.Put(bufPtr)

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			idleTimer.Reset(idleTO)
			written, writeErr := w.Write(buf[:n])
			res.BytesWritten += int64(written)
			if hasFlusher {
				flusher.Flush()
			} else {
				_ = rc.Flush()
			}
			if writeErr != nil {
				res.DurationMs = time.Since(start).Milliseconds()
				res.ClientClosed = true
				return res, writeErr
			}
		}
		if readErr != nil {
			res.DurationMs = time.Since(start).Milliseconds()
			if errors.Is(readErr, io.EOF) {
				return res, nil
			}
			if timedOutIdle.Load() {
				res.TimedOutIdle = true
				return res, ErrStreamIdleTimeout
			}
			if errors.Is(maxCtx.Err(), context.DeadlineExceeded) {
				res.TimedOutMax = true
				return res, ErrStreamMaxDuration
			}
			if ctx.Err() != nil {
				res.ClientClosed = true
				return res, ctx.Err()
			}
			return res, readErr
		}
	}
}

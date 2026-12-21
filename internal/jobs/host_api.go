package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Sivan757/toolbay/internal/netguard"
	"github.com/Sivan757/toolbay/internal/service"
)

const (
	MaxAllowedHosts       = 10
	MaxSecretsPerJob      = 10
	MaxScriptBytes        = 32 * 1024
	MaxRunsPerJob         = 50
	MaxHostPayloadBytes   = 256 * 1024
	MaxRespBytesPerCall   = 1 * 1024 * 1024
	MaxTotalRespBytes     = 8 * 1024 * 1024
	MaxRequestTimeout     = 15 * time.Second
	DefaultRequestTimeout = 10 * time.Second
	MaxRedirects          = 3
	MaxSleepPerCall       = 5 * time.Second
	MaxSleepTotal         = 60 * time.Second
	MaxTableQueryLimit    = 100
	MaxLogBytes           = 16 * 1024
	MaxResultBytes        = 8 * 1024
	DefaultMaxHTTPReqs    = 100
	HardMaxHTTPReqs       = 100
	ManualRunCooldown     = 30 * time.Second
)

// DataAccessor defines the tool-scoped KV and Table operations exposed to sandboxed jobs.
type DataAccessor interface {
	GetKV(slug, key string) (*service.KVEntry, error)
	SetKV(slug, key string, value any, actor string) (*service.KVEntry, error)
	DeleteKV(slug, key string) error
	QueryRows(slug, tableName string, opts service.RowQueryOptions) ([]service.RowDTO, int, error)
	AddRow(slug, tableName string, data map[string]any, actor string) (*service.RowDTO, error)
	UpdateRowWithOptions(slug, tableName, rowID string, opts service.UpdateRowOptions) (*service.RowDTO, error)
	DeleteRow(slug, tableName, rowID string) error
}

// JobExecMeta carries immutable metadata for a single sandbox execution.
type JobExecMeta struct {
	JobID                string
	JobName              string
	ToolSlug             string
	TriggerSource        string // "cron" | "manual"
	ScheduledAt          time.Time
	Timezone             *time.Location
	DryRun               bool
	AllowedHosts         []string
	PrivateHostAllowlist map[string]struct{}
	Secrets              map[string]string
	MaxHTTPRequests      int
	HTTPTransport        http.RoundTripper // optional test override; nil uses SSRF-guarded transport
}

type bridgeResponse struct {
	OK    bool   `json:"ok"`
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

// HostBridge executes whitelisted ctx.* host calls on behalf of a single sandboxed QuickJS instance.
type HostBridge struct {
	meta         JobExecMeta
	data         DataAccessor
	allowedHosts map[string]struct{}
	secretList   []string
	jar          http.CookieJar

	mu            sync.Mutex
	httpRequests  int
	totalRespRead int64
	sleepUsed     time.Duration
	logs          bytes.Buffer
	logTruncated  bool
}

// NewHostBridge initializes a fresh isolated bridge with its own ephemeral in-memory CookieJar.
func NewHostBridge(meta JobExecMeta, data DataAccessor) *HostBridge {
	allowed := make(map[string]struct{}, len(meta.AllowedHosts))
	for _, h := range meta.AllowedHosts {
		clean := strings.ToLower(strings.TrimRight(strings.TrimSpace(h), "."))
		if clean != "" {
			allowed[clean] = struct{}{}
		}
	}
	if meta.MaxHTTPRequests <= 0 || meta.MaxHTTPRequests > HardMaxHTTPReqs {
		meta.MaxHTTPRequests = DefaultMaxHTTPReqs
	}
	if meta.Timezone == nil {
		meta.Timezone = time.UTC
	}

	secrets := make([]string, 0, len(meta.Secrets))
	for _, v := range meta.Secrets {
		if len(v) >= 4 {
			secrets = append(secrets, v)
		}
	}
	// Replace longest secret values first so overlapping secrets redact cleanly.
	sort.Slice(secrets, func(i, j int) bool {
		return len(secrets[i]) > len(secrets[j])
	})

	jar, _ := cookiejar.New(nil)
	return &HostBridge{
		meta:         meta,
		data:         data,
		allowedHosts: allowed,
		secretList:   secrets,
		jar:          jar,
	}
}

// Logs returns the redacted, bounded execution log string.
func (b *HostBridge) Logs() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := b.logs.String()
	if b.logTruncated {
		out += "\n...[logs truncated at 16 KiB]"
	}
	return b.Redact(out)
}

// HTTPRequests returns the count of outbound HTTP requests performed (including redirect hops).
func (b *HostBridge) HTTPRequests() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.httpRequests
}

// Redact masks any known job secret values (>= 4 bytes) in s.
func (b *HostBridge) Redact(s string) string {
	if s == "" || len(b.secretList) == 0 {
		return s
	}
	out := s
	for _, sec := range b.secretList {
		if strings.Contains(out, sec) {
			out = strings.ReplaceAll(out, sec, "***")
		}
	}
	return out
}

func (b *HostBridge) appendLog(level, msg string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.logTruncated {
		return
	}
	line := fmt.Sprintf("[%s] [%s] %s\n", time.Now().In(b.meta.Timezone).Format("15:04:05"), level, b.Redact(msg))
	if b.logs.Len()+len(line) > MaxLogBytes {
		remain := MaxLogBytes - b.logs.Len()
		if remain > 0 {
			b.logs.WriteString(truncateUTF8Bytes(line, remain))
		}
		b.logTruncated = true
		return
	}
	b.logs.WriteString(line)
}

// Call dispatches a single JSON-encoded host call from the JS prelude.
func (b *HostBridge) Call(ctx context.Context, op, payloadJSON string) string {
	if err := ctx.Err(); err != nil {
		return marshalBridgeErr("执行已取消或超时")
	}
	var res any
	var err error
	switch op {
	case "job_meta":
		res = map[string]any{
			"id":          b.meta.JobID,
			"name":        b.meta.JobName,
			"slug":        b.meta.ToolSlug,
			"trigger":     b.meta.TriggerSource,
			"scheduledAt": b.meta.ScheduledAt.UTC().Format(time.RFC3339),
			"dryRun":      b.meta.DryRun,
			"timezone":    b.meta.Timezone.String(),
		}
	case "time":
		res, err = b.handleTime(payloadJSON)
	case "sleep":
		res, err = b.handleSleep(ctx, payloadJSON)
	case "log":
		res, err = b.handleLog(payloadJSON)
	case "secret":
		res, err = b.handleSecret(payloadJSON)
	case "kv_get":
		res, err = b.handleKVGet(payloadJSON)
	case "kv_set":
		res, err = b.handleKVSet(payloadJSON)
	case "kv_del":
		res, err = b.handleKVDel(payloadJSON)
	case "table_query":
		res, err = b.handleTableQuery(payloadJSON)
	case "table_add":
		res, err = b.handleTableAdd(payloadJSON)
	case "table_update":
		res, err = b.handleTableUpdate(payloadJSON)
	case "table_remove":
		res, err = b.handleTableRemove(payloadJSON)
	case "http":
		res, err = b.handleHTTP(ctx, payloadJSON)
	default:
		err = fmt.Errorf("unknown host op: %s", op)
	}
	if err != nil {
		return marshalBridgeErr(b.Redact(err.Error()))
	}
	raw, mErr := json.Marshal(bridgeResponse{OK: true, Data: res})
	if mErr != nil {
		return marshalBridgeErr("failed to encode host response")
	}
	return string(raw)
}

func marshalBridgeErr(msg string) string {
	raw, _ := json.Marshal(bridgeResponse{OK: false, Error: msg})
	return string(raw)
}

func (b *HostBridge) handleTime(payloadJSON string) (any, error) {
	var in struct {
		Op         string `json:"op"`
		OffsetDays int    `json:"offsetDays"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	now := time.Now().In(b.meta.Timezone)
	switch in.Op {
	case "nowISO":
		return now.Format(time.RFC3339), nil
	case "today":
		if in.OffsetDays < -3650 || in.OffsetDays > 3650 {
			return nil, fmt.Errorf("offsetDays out of range")
		}
		return now.AddDate(0, 0, in.OffsetDays).Format("2006-01-02"), nil
	case "weekday":
		if in.OffsetDays < -3650 || in.OffsetDays > 3650 {
			return nil, fmt.Errorf("offsetDays out of range")
		}
		return int(now.AddDate(0, 0, in.OffsetDays).Weekday()), nil
	default:
		return nil, fmt.Errorf("unsupported time op %q", in.Op)
	}
}

func (b *HostBridge) handleSleep(ctx context.Context, payloadJSON string) (any, error) {
	var in struct {
		Ms int64 `json:"ms"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	if in.Ms < 0 {
		return nil, fmt.Errorf("sleep ms must be >= 0")
	}
	d := time.Duration(in.Ms) * time.Millisecond
	if d > MaxSleepPerCall {
		return nil, fmt.Errorf("sleep exceeds per-call limit (%v)", MaxSleepPerCall)
	}
	b.mu.Lock()
	if b.sleepUsed+d > MaxSleepTotal {
		b.mu.Unlock()
		return nil, fmt.Errorf("sleep exceeds per-run cumulative limit (%v)", MaxSleepTotal)
	}
	b.sleepUsed += d
	b.mu.Unlock()

	if d == 0 {
		return nil, nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (b *HostBridge) handleLog(payloadJSON string) (any, error) {
	var in struct {
		Level   string `json:"level"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	lvl := strings.ToUpper(strings.TrimSpace(in.Level))
	switch lvl {
	case "INFO", "WARN", "ERROR":
	default:
		lvl = "INFO"
	}
	b.appendLog(lvl, in.Message)
	return nil, nil
}

func (b *HostBridge) handleSecret(payloadJSON string) (any, error) {
	var in struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	val, ok := b.meta.Secrets[name]
	if !ok {
		return nil, fmt.Errorf("secret %q is not configured for this job", name)
	}
	return val, nil
}

func (b *HostBridge) actorLabel() string {
	return "job:" + b.meta.ToolSlug
}

func (b *HostBridge) handleKVGet(payloadJSON string) (any, error) {
	if b.data == nil {
		return nil, fmt.Errorf("data store unavailable")
	}
	var in struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	entry, err := b.data.GetKV(b.meta.ToolSlug, in.Key)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no rows") {
			return nil, nil
		}
		return nil, err
	}
	return entry.Value, nil
}

func (b *HostBridge) handleKVSet(payloadJSON string) (any, error) {
	if b.data == nil {
		return nil, fmt.Errorf("data store unavailable")
	}
	var in struct {
		Key   string `json:"key"`
		Value any    `json:"value"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	entry, err := b.data.SetKV(b.meta.ToolSlug, in.Key, in.Value, b.actorLabel())
	if err != nil {
		return nil, err
	}
	return entry, nil
}

func (b *HostBridge) handleKVDel(payloadJSON string) (any, error) {
	if b.data == nil {
		return nil, fmt.Errorf("data store unavailable")
	}
	var in struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	if err := b.data.DeleteKV(b.meta.ToolSlug, in.Key); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no rows") {
			return map[string]bool{"deleted": false}, nil
		}
		return nil, err
	}
	return map[string]bool{"deleted": true}, nil
}

func (b *HostBridge) handleTableQuery(payloadJSON string) (any, error) {
	if b.data == nil {
		return nil, fmt.Errorf("data store unavailable")
	}
	var in struct {
		Table  string            `json:"table"`
		Where  map[string]string `json:"where"`
		Query  string            `json:"q"`
		Sort   string            `json:"sort"`
		Limit  int               `json:"limit"`
		Offset int               `json:"offset"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > MaxTableQueryLimit {
		limit = MaxTableQueryLimit
	}
	rows, total, err := b.data.QueryRows(b.meta.ToolSlug, in.Table, service.RowQueryOptions{
		Where:  in.Where,
		Query:  in.Query,
		Sort:   in.Sort,
		Limit:  limit,
		Offset: in.Offset,
	})
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []service.RowDTO{}
	}
	return map[string]any{
		"rows":   rows,
		"total":  total,
		"limit":  limit,
		"offset": in.Offset,
	}, nil
}

func (b *HostBridge) handleTableAdd(payloadJSON string) (any, error) {
	if b.data == nil {
		return nil, fmt.Errorf("data store unavailable")
	}
	var in struct {
		Table string         `json:"table"`
		Data  map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	return b.data.AddRow(b.meta.ToolSlug, in.Table, in.Data, b.actorLabel())
}

func (b *HostBridge) handleTableUpdate(payloadJSON string) (any, error) {
	if b.data == nil {
		return nil, fmt.Errorf("data store unavailable")
	}
	var in struct {
		Table           string         `json:"table"`
		ID              string         `json:"id"`
		Data            map[string]any `json:"data"`
		Replace         bool           `json:"replace"`
		ExpectedUpdated string         `json:"expectedUpdated"`
		Expect          map[string]any `json:"expect"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	return b.data.UpdateRowWithOptions(b.meta.ToolSlug, in.Table, in.ID, service.UpdateRowOptions{
		Patch:           in.Data,
		Replace:         in.Replace,
		ExpectedUpdated: in.ExpectedUpdated,
		Expect:          in.Expect,
	})
}

func (b *HostBridge) handleTableRemove(payloadJSON string) (any, error) {
	if b.data == nil {
		return nil, fmt.Errorf("data store unavailable")
	}
	var in struct {
		Table string `json:"table"`
		ID    string `json:"id"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	if err := b.data.DeleteRow(b.meta.ToolSlug, in.Table, in.ID); err != nil {
		return nil, err
	}
	return map[string]bool{"deleted": true}, nil
}

func (b *HostBridge) isPrivateAllowedHost(host string) bool {
	if len(b.meta.PrivateHostAllowlist) == 0 {
		return false
	}
	clean := strings.ToLower(strings.TrimRight(strings.TrimSpace(host), "."))
	_, ok := b.meta.PrivateHostAllowlist[clean]
	return ok
}

func (b *HostBridge) checkTargetURL(rawURL string) (*url.URL, error) {
	if len(b.allowedHosts) == 0 {
		return nil, fmt.Errorf("网络请求未授权：请在任务的 allowed_hosts 中声明目标域名")
	}
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || len(trimmed) > 2048 {
		return nil, fmt.Errorf("invalid url")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid url: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return nil, fmt.Errorf("only http:// and https:// URLs are allowed")
	}
	if u.User != nil {
		return nil, fmt.Errorf("embedded credentials in URL are not allowed")
	}
	host := strings.ToLower(strings.TrimRight(strings.TrimSpace(u.Hostname()), "."))
	if host == "" {
		return nil, fmt.Errorf("url missing host")
	}
	if _, ok := b.allowedHosts[host]; !ok {
		return nil, fmt.Errorf("域名 %q 不在任务 allowed_hosts 白名单中", host)
	}
	allowPrivate := b.isPrivateAllowedHost(host)
	if _, err := netguard.ValidateOutboundURL(u.String(), allowPrivate); err != nil {
		return nil, fmt.Errorf("目标地址被安全策略拦截: %v", err)
	}
	return u, nil
}

func (b *HostBridge) consumeHTTPBudget() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.httpRequests >= b.meta.MaxHTTPRequests {
		return fmt.Errorf("HTTP request budget exceeded (max %d per run)", b.meta.MaxHTTPRequests)
	}
	b.httpRequests++
	return nil
}

func (b *HostBridge) newHTTPClient(timeout time.Duration, followRedirects bool) *http.Client {
	transport := b.meta.HTTPTransport
	if transport == nil {
		dialer := &net.Dialer{Timeout: 5 * time.Second}
		safeDial := netguard.SafeDialContext(dialer, net.DefaultResolver)
		transport = &http.Transport{
			Proxy:                 nil,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          8,
			IdleConnTimeout:       30 * time.Second,
			TLSHandshakeTimeout:   5 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				host, _, splitErr := net.SplitHostPort(addr)
				if splitErr == nil && b.isPrivateAllowedHost(host) {
					return dialer.DialContext(ctx, network, addr)
				}
				return safeDial(ctx, network, addr)
			},
		}
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		Jar:       b.jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if !followRedirects {
				return http.ErrUseLastResponse
			}
			if len(via) >= MaxRedirects {
				return fmt.Errorf("redirect limit exceeded (max %d)", MaxRedirects)
			}
			if _, err := b.checkTargetURL(req.URL.String()); err != nil {
				return err
			}
			if err := b.consumeHTTPBudget(); err != nil {
				return err
			}
			return nil
		},
	}
}

func (b *HostBridge) handleHTTP(ctx context.Context, payloadJSON string) (any, error) {
	var in struct {
		Method          string            `json:"method"`
		URL             string            `json:"url"`
		Headers         map[string]string `json:"headers"`
		Query           map[string]string `json:"query"`
		Form            map[string]string `json:"form"`
		HasForm         bool              `json:"hasForm"`
		JSONBody        any               `json:"json"`
		HasJSON         bool              `json:"hasJson"`
		Body            string            `json:"body"`
		TimeoutMs       int               `json:"timeoutMs"`
		FollowRedirects *bool             `json:"followRedirects"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	method := strings.ToUpper(strings.TrimSpace(in.Method))
	if method == "" {
		method = http.MethodGet
	}
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead:
	default:
		return nil, fmt.Errorf("unsupported HTTP method %q", method)
	}

	parsedURL, err := b.checkTargetURL(in.URL)
	if err != nil {
		return nil, err
	}
	if len(in.Query) > 0 {
		q := parsedURL.Query()
		for k, v := range in.Query {
			q.Set(k, v)
		}
		parsedURL.RawQuery = q.Encode()
	}

	var bodyReader io.Reader
	defaultContentType := ""
	switch {
	case in.HasForm:
		vals := url.Values{}
		for k, v := range in.Form {
			vals.Set(k, v)
		}
		encoded := vals.Encode()
		bodyReader = strings.NewReader(encoded)
		defaultContentType = "application/x-www-form-urlencoded"
	case in.HasJSON:
		raw, mErr := json.Marshal(in.JSONBody)
		if mErr != nil {
			return nil, fmt.Errorf("encode json body: %w", mErr)
		}
		bodyReader = bytes.NewReader(raw)
		defaultContentType = "application/json"
	case in.Body != "":
		if len(in.Body) > MaxHostPayloadBytes {
			return nil, fmt.Errorf("request body exceeds limit")
		}
		bodyReader = strings.NewReader(in.Body)
	}

	if err := b.consumeHTTPBudget(); err != nil {
		return nil, err
	}

	timeout := DefaultRequestTimeout
	if in.TimeoutMs > 0 {
		timeout = time.Duration(in.TimeoutMs) * time.Millisecond
		if timeout > MaxRequestTimeout {
			timeout = MaxRequestTimeout
		}
	}
	followRedirects := true
	if in.FollowRedirects != nil {
		followRedirects = *in.FollowRedirects
	}

	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, method, parsedURL.String(), bodyReader)
	if err != nil {
		return nil, err
	}
	hasCT := false
	for k, v := range in.Headers {
		lk := strings.ToLower(strings.TrimSpace(k))
		if lk == "" || lk == "host" || lk == "content-length" || lk == "transfer-encoding" || lk == "connection" {
			continue
		}
		if lk == "content-type" {
			hasCT = true
		}
		req.Header.Set(k, v)
	}
	if !hasCT && defaultContentType != "" {
		req.Header.Set("Content-Type", defaultContentType)
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "ToolBay-Job/1.0")
	}

	client := b.newHTTPClient(timeout, followRedirects)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	rawResp, readErr := io.ReadAll(io.LimitReader(resp.Body, MaxRespBytesPerCall+1))
	if readErr != nil {
		return nil, readErr
	}
	if len(rawResp) > MaxRespBytesPerCall {
		return nil, fmt.Errorf("HTTP response exceeds %d bytes limit", MaxRespBytesPerCall)
	}

	b.mu.Lock()
	if b.totalRespRead+int64(len(rawResp)) > MaxTotalRespBytes {
		b.mu.Unlock()
		return nil, fmt.Errorf("cumulative HTTP response size exceeds %d bytes limit", MaxTotalRespBytes)
	}
	b.totalRespRead += int64(len(rawResp))
	b.mu.Unlock()

	headers := make(map[string]string, len(resp.Header))
	for k, vals := range resp.Header {
		lk := strings.ToLower(k)
		if lk == "set-cookie" {
			// Cookies remain inside the ephemeral CookieJar only.
			continue
		}
		headers[lk] = strings.Join(vals, ", ")
	}
	finalURL := ""
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return map[string]any{
		"status":  resp.StatusCode,
		"ok":      resp.StatusCode >= 200 && resp.StatusCode < 300,
		"url":     finalURL,
		"headers": headers,
		"text":    string(rawResp),
	}, nil
}

func truncateUTF8Bytes(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

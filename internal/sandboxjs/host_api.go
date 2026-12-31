package sandboxjs

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/textproto"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Sivan757/toolbay/internal/netguard"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/google/uuid"
)

const (
	MaxAllowedHosts           = 10
	MaxSecrets                = 20
	MaxScriptBytes            = 32 * 1024
	MaxHostPayloadBytes       = 2 * 1024 * 1024
	MaxRespBytesPerCall       = 1 * 1024 * 1024
	MaxTotalRespBytes         = 8 * 1024 * 1024
	MaxRequestTimeout         = 25 * time.Second
	DefaultRequestTimeout     = 10 * time.Second
	MaxRedirects              = 3
	MaxSleepPerCall           = 5 * time.Second
	MaxSleepTotal             = 60 * time.Second
	MaxTableQueryLimit        = 100
	MaxLogBytes               = 16 * 1024
	DefaultMaxResultBytes     = 256 * 1024
	HardMaxResultBytes        = 2 * 1024 * 1024
	DefaultMaxHTTPReqs        = 100
	HardMaxHTTPReqs           = 100
	DefaultStreamIdleTimeout  = 60 * time.Second
	DefaultStreamMaxDuration  = 300 * time.Second
	MaxStreamRequestBodyBytes = 1 * 1024 * 1024
)

var (
	// ErrInvalidAllowedHost indicates a malformed or disallowed allowed_hosts entry.
	ErrInvalidAllowedHost = errors.New("invalid allowed host")

	hostURLRegex = regexp.MustCompile(`https?://([a-zA-Z0-9.-]+(?::\d+)?)`)

	disallowedScriptReqHeaders = map[string]struct{}{
		"host":                {},
		"content-length":      {},
		"transfer-encoding":   {},
		"connection":          {},
		"keep-alive":          {},
		"proxy-authenticate":  {},
		"proxy-authorization": {},
		"te":                  {},
		"trailer":             {},
		"trailers":            {},
		"upgrade":             {},
		"proxy-connection":    {},
	}
)

// DataAccessor defines the tool-scoped KV and Table operations exposed to sandboxed scripts.
type DataAccessor interface {
	GetKV(slug, key string) (*service.KVEntry, error)
	SetKV(slug, key string, value any, actor string) (*service.KVEntry, error)
	DeleteKV(slug, key string) error
	QueryRows(slug, tableName string, opts service.RowQueryOptions) ([]service.RowDTO, int, error)
	AddRow(slug, tableName string, data map[string]any, actor string) (*service.RowDTO, error)
	UpdateRowWithOptions(slug, tableName, rowID string, opts service.UpdateRowOptions) (*service.RowDTO, error)
	DeleteRow(slug, tableName, rowID string) error
}

// RequestContext carries immutable HTTP / Webhook / MCP request context exposed as read-only ctx.req.
type RequestContext struct {
	Method     string            `json:"method"`
	Path       string            `json:"path"`
	Route      string            `json:"route,omitempty"`
	URL        string            `json:"url,omitempty"`
	Params     map[string]string `json:"params"`
	Query      map[string]string `json:"query"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"text"`
	BodyBase64 string            `json:"bodyBase64,omitempty"`
	BodyBytes  int               `json:"bodyBytes"`
	Actor      map[string]any    `json:"actor,omitempty"`
	Visitor    map[string]any    `json:"visitor,omitempty"`
	ClientIP   string            `json:"clientIp,omitempty"`
	Action     string            `json:"action,omitempty"`
	Input      any               `json:"input,omitempty"`
	HasInput   bool              `json:"hasInput,omitempty"`
}

// ConnSpec describes a host-managed encrypted connection resolved by ConnResolver.
// Only safe metadata fields are returned to QuickJS; Headers, AuthHeaders, and SecretValues
// stay exclusively inside Go host memory for automatic header injection and redaction.
type ConnSpec struct {
	Name         string            `json:"name"`
	ProviderType string            `json:"provider_type"`
	BaseURL      string            `json:"base_url,omitempty"`
	EndpointURL  string            `json:"endpoint_url,omitempty"`
	DefaultModel string            `json:"default_model,omitempty"`
	Protocol     string            `json:"protocol,omitempty"`
	Headers      map[string]string `json:"-"`
	AuthHeaders  map[string]string `json:"-"`
	SecretValues []string          `json:"-"`
	AllowPrivate bool              `json:"-"`
}

// ConnResolver resolves an enabled connection by name within the caller's tool/workspace scope.
type ConnResolver func(name string) (*ConnSpec, error)

// StepDecision reports replay or suspension results for durable workflow steps.
type StepDecision struct {
	Completed bool   `json:"completed"`
	Payload   any    `json:"payload,omitempty"`
	Suspend   bool   `json:"suspend,omitempty"`
	Kind      string `json:"kind,omitempty"`
	StepKey   string `json:"step_key,omitempty"`
	WakeAt    string `json:"wake_at,omitempty"`
	EventKey  string `json:"event_key,omitempty"`
	TimeoutAt string `json:"timeout_at,omitempty"`
}

// WorkflowStepHandler plugs durable workflow persistence/replay into sandboxjs without
// coupling sandboxjs to SQLite or PocketBase.
type WorkflowStepHandler interface {
	LookupRunStep(key string) (hit bool, output any, err error)
	CommitRunStep(key string, output any, durationMs int64) error
	SleepStep(key string, durationMs int64) (StepDecision, error)
	WaitForEventStep(key string, eventKey string, timeoutMs int64) (StepDecision, error)
}

// CustomOpHandler allows higher-level runtimes to handle additional custom host bridge ops.
type CustomOpHandler func(ctx context.Context, op string, payloadJSON string) (handled bool, data any, err error)

// ProxyStreamDirective records an authorized upstream request to be forwarded natively by Go's StreamProxy
// AFTER the Wasm instance has been destroyed. Sensitive Headers and Body are excluded from JSON marshaling.
type ProxyStreamDirective struct {
	URL          string            `json:"url"`
	Method       string            `json:"method"`
	Headers      map[string]string `json:"-"`
	Body         []byte            `json:"-"`
	Mode         string            `json:"mode,omitempty"` // "" | "sse" | "streamable_http" | "passthrough"
	Timeout      time.Duration     `json:"-"`
	IdleTimeout  time.Duration     `json:"-"`
	AllowPrivate bool              `json:"-"`
	AllowedHost  string            `json:"-"`
	ConnName     string            `json:"conn,omitempty"`
}

// ProxyStreamSummary is a secret-free summary of a ProxyStreamDirective safe for /test responses and logs.
type ProxyStreamSummary struct {
	URL           string   `json:"url"`
	Method        string   `json:"method"`
	Mode          string   `json:"mode,omitempty"`
	HeaderNames   []string `json:"header_names"`
	TimeoutMs     int64    `json:"timeout_ms,omitempty"`
	IdleTimeoutMs int64    `json:"idle_timeout_ms,omitempty"`
	ConnName      string   `json:"conn,omitempty"`
}

// RedactedSummary returns a secret-free summary (never exposing raw header values) for dry-run tests or logs.
func (d *ProxyStreamDirective) RedactedSummary(redact func(string) string) *ProxyStreamSummary {
	if d == nil {
		return nil
	}
	names := make([]string, 0, len(d.Headers))
	for k := range d.Headers {
		names = append(names, strings.ToLower(strings.TrimSpace(k)))
	}
	sort.Strings(names)
	safeURL := d.URL
	if redact != nil {
		safeURL = redact(safeURL)
	}
	return &ProxyStreamSummary{
		URL:           safeURL,
		Method:        d.Method,
		Mode:          d.Mode,
		HeaderNames:   names,
		TimeoutMs:     d.Timeout.Milliseconds(),
		IdleTimeoutMs: d.IdleTimeout.Milliseconds(),
		ConnName:      d.ConnName,
	}
}

// ExecMeta carries immutable configuration and host hooks for a single sandboxed script execution.
type ExecMeta struct {
	RunID                string
	RunName              string
	ScriptName           string // filename shown in JS stack traces (default "script.js")
	ToolSlug             string
	ActorLabel           string // audit label for KV/Table writes (default "sandbox:<slug>")
	TriggerSource        string // e.g. "cron" | "manual" | "http" | "mcp" | "workflow"
	ScheduledAt          time.Time
	Timezone             *time.Location
	DryRun               bool
	ReadOnly             bool // when true, kv.set/del and table.add/update/remove are rejected
	AllowedHosts         []string
	PrivateHostAllowlist map[string]struct{}
	Secrets              map[string]string
	MaxHTTPRequests      int
	MaxResultBytes       int
	MaxSleepPerCall      time.Duration
	MaxSleepTotal        time.Duration
	Request              *RequestContext
	Input                any
	HasInput             bool
	ConnResolver         ConnResolver
	WorkflowSteps        WorkflowStepHandler
	CustomOpHandler      CustomOpHandler
	HTTPTransport        http.RoundTripper // test-only override; nil uses SSRF-guarded transport
}

type bridgeResponse struct {
	OK    bool   `json:"ok"`
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

// HostBridge executes whitelisted ctx.* host calls on behalf of a single sandboxed QuickJS instance.
type HostBridge struct {
	meta            ExecMeta
	data            DataAccessor
	allowedHosts    map[string]struct{}
	privHostsProd   map[string]struct{} // hard-blocked hosts (metadata/loopback/unspecified) stripped
	privHostsRaw    map[string]struct{} // raw set used only when test HTTPTransport != nil (still excludes metadata)
	jar             http.CookieJar
	maxResultBytes  int
	maxSleepPerCall time.Duration
	maxSleepTotal   time.Duration
	reqSnapshot     *RequestContext

	mu                   sync.Mutex
	secretList           []string
	secretSeen           map[string]struct{}
	connCache            map[string]*ConnSpec
	httpRequests         int
	totalRespRead        int64
	sleepUsed            time.Duration
	logs                 bytes.Buffer
	logTruncated         bool
	proxyStreamDirective *ProxyStreamDirective
	suspendDecision      *StepDecision
}

// NewHostBridge initializes a fresh isolated bridge with its own ephemeral in-memory CookieJar.
func NewHostBridge(meta ExecMeta, data DataAccessor) *HostBridge {
	allowed := make(map[string]struct{}, len(meta.AllowedHosts))
	for _, h := range meta.AllowedHosts {
		clean := strings.ToLower(strings.TrimRight(strings.TrimSpace(h), "."))
		if clean != "" {
			allowed[clean] = struct{}{}
		}
	}

	privProd := make(map[string]struct{}, len(meta.PrivateHostAllowlist))
	privRaw := make(map[string]struct{}, len(meta.PrivateHostAllowlist))
	for raw := range meta.PrivateHostAllowlist {
		clean := strings.ToLower(strings.TrimRight(strings.TrimSpace(raw), "."))
		if clean == "" {
			continue
		}
		if netguard.IsAlwaysBlockedHostname(clean) {
			continue
		}
		privRaw[clean] = struct{}{}
		if !netguard.IsHardBlockedAllowlistHost(clean) {
			privProd[clean] = struct{}{}
		}
	}

	if meta.MaxHTTPRequests <= 0 || meta.MaxHTTPRequests > HardMaxHTTPReqs {
		meta.MaxHTTPRequests = DefaultMaxHTTPReqs
	}
	if meta.Timezone == nil {
		meta.Timezone = time.UTC
	}
	if strings.TrimSpace(meta.ScriptName) == "" {
		meta.ScriptName = "script.js"
	}
	if strings.TrimSpace(meta.ActorLabel) == "" {
		meta.ActorLabel = "sandbox:" + meta.ToolSlug
	}
	maxRes := meta.MaxResultBytes
	if maxRes <= 0 {
		maxRes = DefaultMaxResultBytes
	}
	if maxRes > HardMaxResultBytes {
		maxRes = HardMaxResultBytes
	}
	maxSleepCall := meta.MaxSleepPerCall
	if maxSleepCall <= 0 || maxSleepCall > MaxSleepPerCall {
		maxSleepCall = MaxSleepPerCall
	}
	maxSleepTotal := meta.MaxSleepTotal
	if maxSleepTotal <= 0 || maxSleepTotal > MaxSleepTotal {
		maxSleepTotal = MaxSleepTotal
	}

	jar, _ := cookiejar.New(nil)
	b := &HostBridge{
		meta:            meta,
		data:            data,
		allowedHosts:    allowed,
		privHostsProd:   privProd,
		privHostsRaw:    privRaw,
		jar:             jar,
		maxResultBytes:  maxRes,
		maxSleepPerCall: maxSleepCall,
		maxSleepTotal:   maxSleepTotal,
		reqSnapshot:     cloneRequestContext(meta.Request),
		secretSeen:      make(map[string]struct{}, len(meta.Secrets)),
		connCache:       make(map[string]*ConnSpec),
	}
	for _, v := range meta.Secrets {
		b.registerSecretLocked(v)
	}
	return b
}

func cloneRequestContext(in *RequestContext) *RequestContext {
	if in == nil {
		return nil
	}
	params := make(map[string]string, len(in.Params))
	for k, v := range in.Params {
		params[k] = v
	}
	query := make(map[string]string, len(in.Query))
	for k, v := range in.Query {
		query[k] = v
	}
	headers := make(map[string]string, len(in.Headers))
	for k, v := range in.Headers {
		headers[strings.ToLower(strings.TrimSpace(k))] = v
	}
	bodyBytes := in.BodyBytes
	if bodyBytes <= 0 && len(in.Body) > 0 {
		bodyBytes = len(in.Body)
	}
	return &RequestContext{
		Method:     strings.ToUpper(strings.TrimSpace(in.Method)),
		Path:       in.Path,
		Route:      in.Route,
		URL:        in.URL,
		Params:     params,
		Query:      query,
		Headers:    headers,
		Body:       in.Body,
		BodyBase64: in.BodyBase64,
		BodyBytes:  bodyBytes,
		Actor:      in.Actor,
		Visitor:    in.Visitor,
		ClientIP:   in.ClientIP,
		Action:     in.Action,
		Input:      in.Input,
		HasInput:   in.HasInput || in.Input != nil,
	}
}

func (b *HostBridge) registerSecretLocked(val string) {
	if len(val) < 4 {
		return
	}
	if _, dup := b.secretSeen[val]; dup {
		return
	}
	b.secretSeen[val] = struct{}{}
	b.secretList = append(b.secretList, val)
	sort.Slice(b.secretList, func(i, j int) bool {
		return len(b.secretList[i]) > len(b.secretList[j])
	})
}

func (b *HostBridge) registerAuthHeaderSecretsLocked(val string) {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return
	}
	b.registerSecretLocked(trimmed)
	// Also register the token part after common auth prefixes (Bearer/Basic/Token).
	if idx := strings.IndexByte(trimmed, ' '); idx > 0 && idx < len(trimmed)-1 {
		token := strings.TrimSpace(trimmed[idx+1:])
		b.registerSecretLocked(token)
	}
}

// Logs returns the redacted, bounded execution log string.
func (b *HostBridge) Logs() string {
	b.mu.Lock()
	out := b.logs.String()
	if b.logTruncated {
		out += "\n...[logs truncated at 16 KiB]"
	}
	b.mu.Unlock()
	return b.Redact(out)
}

// HTTPRequests returns the count of outbound HTTP requests performed (including redirect hops).
func (b *HostBridge) HTTPRequests() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.httpRequests
}

// ProxyStreamDirective returns the recorded two-stage streaming directive, or nil if none was requested.
func (b *HostBridge) ProxyStreamDirective() *ProxyStreamDirective {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.proxyStreamDirective
}

// SuspendDecision returns the durable workflow suspension decision, or nil if execution did not suspend.
func (b *HostBridge) SuspendDecision() *StepDecision {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.suspendDecision
}

// Redact masks any known secret values (>= 4 bytes), including connection credentials, in s.
func (b *HostBridge) Redact(s string) string {
	if s == "" {
		return s
	}
	b.mu.Lock()
	if len(b.secretList) == 0 {
		b.mu.Unlock()
		return s
	}
	secrets := append([]string(nil), b.secretList...)
	b.mu.Unlock()

	out := s
	for _, sec := range secrets {
		if strings.Contains(out, sec) {
			out = strings.ReplaceAll(out, sec, "***")
		}
	}
	return out
}

func (b *HostBridge) appendLog(level, msg string) {
	redacted := b.Redact(msg)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.logTruncated {
		return
	}
	line := fmt.Sprintf("[%s] [%s] %s\n", time.Now().In(b.meta.Timezone).Format("15:04:05"), level, redacted)
	if b.logs.Len()+len(line) > MaxLogBytes {
		remain := MaxLogBytes - b.logs.Len()
		if remain > 0 {
			b.logs.WriteString(TruncateUTF8Bytes(line, remain))
		}
		b.logTruncated = true
		return
	}
	b.logs.WriteString(line)
}

func (b *HostBridge) maxResultBytesLimit() int {
	if b == nil || b.maxResultBytes <= 0 {
		return DefaultMaxResultBytes
	}
	return b.maxResultBytes
}

func (b *HostBridge) scriptName() string {
	if b == nil || strings.TrimSpace(b.meta.ScriptName) == "" {
		return "script.js"
	}
	return b.meta.ScriptName
}

// Call dispatches a single JSON-encoded host call from the JS bootstrap prelude.
func (b *HostBridge) Call(ctx context.Context, op, payloadJSON string) string {
	if err := ctx.Err(); err != nil {
		return marshalBridgeErr("执行已取消或超时")
	}
	var res any
	var err error
	switch op {
	case "runtime_meta":
		res = b.handleRuntimeMeta()
	case "job_meta":
		res = b.jobMetaMap()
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
	case "crypto":
		res, err = b.handleCrypto(payloadJSON)
	case "conn":
		res, err = b.handleConn(payloadJSON)
	case "proxy_stream":
		res, err = b.handleProxyStream(payloadJSON)
	case "step_run_lookup":
		res, err = b.handleStepRunLookup(payloadJSON)
	case "step_run_commit":
		res, err = b.handleStepRunCommit(payloadJSON)
	case "step_sleep":
		res, err = b.handleStepSleep(payloadJSON)
	case "step_wait_event":
		res, err = b.handleStepWaitEvent(payloadJSON)
	default:
		if b.meta.CustomOpHandler != nil {
			var handled bool
			handled, res, err = b.meta.CustomOpHandler(ctx, op, payloadJSON)
			if !handled && err == nil {
				err = fmt.Errorf("unknown host op: %s", op)
			}
		} else {
			err = fmt.Errorf("unknown host op: %s", op)
		}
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

func (b *HostBridge) jobMetaMap() map[string]any {
	schedAt := ""
	if !b.meta.ScheduledAt.IsZero() {
		schedAt = b.meta.ScheduledAt.UTC().Format(time.RFC3339)
	}
	return map[string]any{
		"id":          b.meta.RunID,
		"name":        b.meta.RunName,
		"slug":        b.meta.ToolSlug,
		"trigger":     b.meta.TriggerSource,
		"scheduledAt": schedAt,
		"dryRun":      b.meta.DryRun,
		"timezone":    b.meta.Timezone.String(),
	}
}

func (b *HostBridge) handleRuntimeMeta() map[string]any {
	out := map[string]any{
		"job":              b.jobMetaMap(),
		"hasReq":           b.reqSnapshot != nil,
		"hasWorkflowSteps": b.meta.WorkflowSteps != nil,
		"hasInput":         b.meta.HasInput || b.meta.Input != nil,
		"input":            b.meta.Input,
	}
	if b.reqSnapshot != nil {
		out["req"] = b.reqSnapshot
	}
	return out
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
	if d > b.maxSleepPerCall {
		return nil, fmt.Errorf("sleep exceeds per-call limit (%v)", b.maxSleepPerCall)
	}
	b.mu.Lock()
	if b.sleepUsed+d > b.maxSleepTotal {
		b.mu.Unlock()
		return nil, fmt.Errorf("sleep exceeds per-run cumulative limit (%v)", b.maxSleepTotal)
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
		return nil, fmt.Errorf("secret %q is not configured", name)
	}
	return val, nil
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
	if b.meta.ReadOnly {
		return nil, fmt.Errorf("write operation kv.set is disabled in read-only mode")
	}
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
	entry, err := b.data.SetKV(b.meta.ToolSlug, in.Key, in.Value, b.meta.ActorLabel)
	if err != nil {
		return nil, err
	}
	return entry, nil
}

func (b *HostBridge) handleKVDel(payloadJSON string) (any, error) {
	if b.meta.ReadOnly {
		return nil, fmt.Errorf("write operation kv.del is disabled in read-only mode")
	}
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
	if b.meta.ReadOnly {
		return nil, fmt.Errorf("write operation table.add is disabled in read-only mode")
	}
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
	return b.data.AddRow(b.meta.ToolSlug, in.Table, in.Data, b.meta.ActorLabel)
}

func (b *HostBridge) handleTableUpdate(payloadJSON string) (any, error) {
	if b.meta.ReadOnly {
		return nil, fmt.Errorf("write operation table.update is disabled in read-only mode")
	}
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
	if b.meta.ReadOnly {
		return nil, fmt.Errorf("write operation table.remove is disabled in read-only mode")
	}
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

func (b *HostBridge) handleCrypto(payloadJSON string) (any, error) {
	var in struct {
		Op       string `json:"op"`
		Data     string `json:"data"`
		Secret   string `json:"secret"`
		Encoding string `json:"encoding"`
		A        string `json:"a"`
		B        string `json:"b"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	encodeDigest := func(sum []byte, enc string) (string, error) {
		switch strings.ToLower(strings.TrimSpace(enc)) {
		case "", "hex":
			return hex.EncodeToString(sum), nil
		case "base64", "b64":
			return base64.StdEncoding.EncodeToString(sum), nil
		default:
			return "", fmt.Errorf("unsupported digest encoding %q (use hex or base64)", enc)
		}
	}

	switch in.Op {
	case "sha256":
		sum := sha256.Sum256([]byte(in.Data))
		return encodeDigest(sum[:], in.Encoding)
	case "hmacSha256":
		mac := hmac.New(sha256.New, []byte(in.Secret))
		_, _ = mac.Write([]byte(in.Data))
		return encodeDigest(mac.Sum(nil), in.Encoding)
	case "hmacSha1":
		mac := hmac.New(sha1.New, []byte(in.Secret))
		_, _ = mac.Write([]byte(in.Data))
		return encodeDigest(mac.Sum(nil), in.Encoding)
	case "timingSafeEqual":
		return subtle.ConstantTimeCompare([]byte(in.A), []byte(in.B)) == 1, nil
	case "randomUUID":
		return uuid.NewString(), nil
	case "base64Encode":
		return base64.StdEncoding.EncodeToString([]byte(in.Data)), nil
	case "base64Decode":
		raw := strings.TrimSpace(in.Data)
		var (
			decoded []byte
			err     error
		)
		if strings.ContainsAny(raw, "-_") {
			if len(raw)%4 == 0 && strings.Contains(raw, "=") {
				decoded, err = base64.URLEncoding.DecodeString(raw)
			} else {
				decoded, err = base64.RawURLEncoding.DecodeString(raw)
			}
		} else {
			if decoded, err = base64.StdEncoding.DecodeString(raw); err != nil {
				decoded, err = base64.RawStdEncoding.DecodeString(raw)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("invalid base64 input: %w", err)
		}
		return string(decoded), nil
	default:
		return nil, fmt.Errorf("unsupported crypto op %q", in.Op)
	}
}

func (b *HostBridge) resolveConn(name string) (*ConnSpec, error) {
	clean := strings.TrimSpace(name)
	if clean == "" {
		return nil, fmt.Errorf("connection name is required")
	}
	if b.meta.ConnResolver == nil {
		return nil, fmt.Errorf("connection resolver is not configured")
	}
	b.mu.Lock()
	if cached, ok := b.connCache[clean]; ok {
		b.mu.Unlock()
		return cached, nil
	}
	b.mu.Unlock()

	spec, err := b.meta.ConnResolver(clean)
	if err != nil {
		return nil, err
	}
	if spec == nil {
		return nil, fmt.Errorf("connection %q not found", clean)
	}
	if strings.TrimSpace(spec.Name) == "" {
		spec.Name = clean
	}

	b.mu.Lock()
	for _, s := range spec.SecretValues {
		b.registerSecretLocked(s)
	}
	for _, v := range spec.AuthHeaders {
		b.registerAuthHeaderSecretsLocked(v)
	}
	b.connCache[clean] = spec
	b.mu.Unlock()

	return spec, nil
}

func (b *HostBridge) handleConn(payloadJSON string) (any, error) {
	var in struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	spec, err := b.resolveConn(in.Name)
	if err != nil {
		return nil, err
	}
	// Expose ONLY safe public metadata; Headers, AuthHeaders, and SecretValues never enter QuickJS.
	return map[string]any{
		"name":          spec.Name,
		"provider_type": spec.ProviderType,
		"base_url":      spec.BaseURL,
		"endpoint_url":  spec.EndpointURL,
		"default_model": spec.DefaultModel,
		"protocol":      spec.Protocol,
	}, nil
}

func connBaseURL(spec *ConnSpec) (*url.URL, error) {
	if spec == nil {
		return nil, fmt.Errorf("connection is nil")
	}
	raw := strings.TrimSpace(spec.BaseURL)
	if raw == "" {
		raw = strings.TrimSpace(spec.EndpointURL)
	}
	if raw == "" {
		return nil, fmt.Errorf("connection %q has no configured base_url or endpoint_url", spec.Name)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid connection url: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("connection url must use http:// or https://")
	}
	if u.User != nil {
		return nil, fmt.Errorf("connection url must not embed credentials")
	}
	if strings.TrimSpace(u.Hostname()) == "" {
		return nil, fmt.Errorf("connection url missing host")
	}
	return u, nil
}

// resolveConnTargetURL enforces strict origin & base-path pinning for connection requests.
// Absolute URLs, protocol-relative URLs (//host), backslashes, and ".." traversal segments are rejected.
func resolveConnTargetURL(spec *ConnSpec, relPath string, explicitURL string) (*url.URL, error) {
	if strings.TrimSpace(explicitURL) != "" {
		return nil, fmt.Errorf("connection calls require a relative path, not an absolute url")
	}
	base, err := connBaseURL(spec)
	if err != nil {
		return nil, err
	}
	rel := strings.TrimSpace(relPath)
	if rel == "" {
		cloned := *base
		return &cloned, nil
	}
	if strings.Contains(rel, "://") || strings.HasPrefix(rel, "//") || strings.ContainsAny(rel, "\\\x00\r\n#") {
		return nil, fmt.Errorf("invalid relative path %q for connection %q", relPath, spec.Name)
	}
	pathPart := rel
	relQuery := ""
	if idx := strings.IndexByte(rel, '?'); idx >= 0 {
		pathPart = rel[:idx]
		relQuery = rel[idx+1:]
	}
	if strings.Contains(pathPart, "@") && !strings.HasPrefix(pathPart, "/") {
		return nil, fmt.Errorf("invalid relative path %q for connection %q", relPath, spec.Name)
	}
	if pathPart != "" {
		for _, seg := range strings.Split(pathPart, "/") {
			if seg == ".." || seg == "." {
				return nil, fmt.Errorf("path traversal segment %q is not allowed on connection %q", seg, spec.Name)
			}
			if unescaped, uErr := url.PathUnescape(seg); uErr == nil {
				if unescaped == ".." || unescaped == "." || strings.ContainsAny(unescaped, "/\\") {
					return nil, fmt.Errorf("encoded path traversal is not allowed on connection %q", spec.Name)
				}
			}
		}
	}

	resolved := *base
	basePath := strings.TrimRight(base.Path, "/")
	if pathPart != "" {
		trimmedRel := strings.TrimLeft(pathPart, "/")
		if trimmedRel != "" {
			if basePath == "" {
				resolved.Path = "/" + trimmedRel
			} else {
				resolved.Path = basePath + "/" + trimmedRel
			}
		}
	}
	if relQuery != "" {
		if resolved.RawQuery != "" {
			resolved.RawQuery = resolved.RawQuery + "&" + relQuery
		} else {
			resolved.RawQuery = relQuery
		}
	}

	// Re-parse and verify exact origin and base-path prefix pinning.
	reparsed, err := url.Parse(resolved.String())
	if err != nil {
		return nil, fmt.Errorf("invalid resolved connection url: %w", err)
	}
	if !strings.EqualFold(reparsed.Scheme, base.Scheme) || !strings.EqualFold(reparsed.Host, base.Host) || reparsed.User != nil {
		return nil, fmt.Errorf("resolved connection url escaped pinned origin")
	}
	if basePath != "" && reparsed.Path != basePath && !strings.HasPrefix(reparsed.Path, basePath+"/") {
		return nil, fmt.Errorf("resolved connection url escaped base path")
	}
	return reparsed, nil
}

func (b *HostBridge) isPrivateAllowedHost(host string) bool {
	clean := strings.ToLower(strings.TrimRight(strings.TrimSpace(host), "."))
	if clean == "" {
		return false
	}
	if b.meta.HTTPTransport != nil {
		_, ok := b.privHostsRaw[clean]
		return ok
	}
	_, ok := b.privHostsProd[clean]
	return ok
}

func (b *HostBridge) checkTargetURL(rawURL string, connSpec *ConnSpec) (*url.URL, bool, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || len(trimmed) > 2048 {
		return nil, false, fmt.Errorf("invalid url")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, false, fmt.Errorf("invalid url: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return nil, false, fmt.Errorf("only http:// and https:// URLs are allowed")
	}
	if u.User != nil {
		return nil, false, fmt.Errorf("embedded credentials in URL are not allowed")
	}
	host := strings.ToLower(strings.TrimRight(strings.TrimSpace(u.Hostname()), "."))
	if host == "" {
		return nil, false, fmt.Errorf("url missing host")
	}

	if connSpec == nil {
		if len(b.allowedHosts) == 0 {
			return nil, false, fmt.Errorf("网络请求未授权：请在 allowed_hosts 中声明目标域名")
		}
		if _, ok := b.allowedHosts[host]; !ok {
			return nil, false, fmt.Errorf("域名 %q 不在 allowed_hosts 白名单中", host)
		}
	} else {
		base, bErr := connBaseURL(connSpec)
		if bErr != nil {
			return nil, false, bErr
		}
		if !strings.EqualFold(u.Scheme, base.Scheme) || !strings.EqualFold(u.Host, base.Host) {
			return nil, false, fmt.Errorf("域名 %q 超出连接 %q 的绑定来源", host, connSpec.Name)
		}
	}

	allowLoopbackForTest := b.meta.HTTPTransport != nil
	allowPrivate := b.isPrivateAllowedHost(host) || (connSpec != nil && connSpec.AllowPrivate)
	if _, err := netguard.ValidateSandboxOutboundURL(u.String(), allowPrivate, allowLoopbackForTest); err != nil {
		return nil, false, fmt.Errorf("目标地址被安全策略拦截: %v", err)
	}
	return u, allowPrivate, nil
}

func mergeOutboundHeaders(scriptHeaders map[string]string, connSpec *ConnSpec, defaultContentType string) (map[string]string, error) {
	out := make(map[string]string)
	authKeys := make(map[string]struct{})
	if connSpec != nil {
		for k := range connSpec.AuthHeaders {
			lk := strings.ToLower(strings.TrimSpace(k))
			if lk != "" {
				authKeys[lk] = struct{}{}
			}
		}
		for k, v := range connSpec.Headers {
			lk := strings.ToLower(strings.TrimSpace(k))
			if lk == "" {
				continue
			}
			if _, banned := disallowedScriptReqHeaders[lk]; banned {
				continue
			}
			out[k] = v
		}
	}

	hasCT := false
	for k := range out {
		if strings.EqualFold(k, "content-type") {
			hasCT = true
			break
		}
	}

	for k, v := range scriptHeaders {
		lk := strings.ToLower(strings.TrimSpace(k))
		if lk == "" {
			continue
		}
		if _, banned := disallowedScriptReqHeaders[lk]; banned {
			continue
		}
		if _, isAuth := authKeys[lk]; isAuth {
			return nil, fmt.Errorf("script headers cannot override connection auth header %q", k)
		}
		if lk == "content-type" {
			hasCT = true
		}
		// Remove any existing key differing only in case before setting.
		for existing := range out {
			if strings.EqualFold(existing, k) {
				delete(out, existing)
			}
		}
		out[k] = v
	}

	if connSpec != nil {
		for k, v := range connSpec.AuthHeaders {
			lk := strings.ToLower(strings.TrimSpace(k))
			if lk == "" {
				continue
			}
			if _, banned := disallowedScriptReqHeaders[lk]; banned {
				continue
			}
			for existing := range out {
				if strings.EqualFold(existing, k) {
					delete(out, existing)
				}
			}
			out[k] = v
		}
	}

	if !hasCT && defaultContentType != "" {
		out["Content-Type"] = defaultContentType
	}
	return out, nil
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

func (b *HostBridge) newHTTPClient(timeout time.Duration, followRedirects bool, connSpec *ConnSpec) (*http.Client, func()) {
	transport := b.meta.HTTPTransport
	cleanup := func() {}
	if transport == nil {
		dialer := &net.Dialer{Timeout: 5 * time.Second}
		connAllowPrivate := connSpec != nil && connSpec.AllowPrivate
		connHost := ""
		if connSpec != nil {
			if u, err := connBaseURL(connSpec); err == nil {
				connHost = strings.ToLower(strings.TrimRight(strings.TrimSpace(u.Hostname()), "."))
			}
		}
		ownedTr := &http.Transport{
			Proxy:                 nil,
			DisableKeepAlives:     true,
			TLSHandshakeTimeout:   5 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
			DialContext: netguard.SafeDialContextWithPolicy(dialer, net.DefaultResolver, netguard.DialPolicy{
				AllowPrivateHost: func(host string) bool {
					clean := strings.ToLower(strings.TrimRight(strings.TrimSpace(host), "."))
					if b.isPrivateAllowedHost(clean) {
						return true
					}
					return connAllowPrivate && connHost != "" && clean == connHost
				},
				AllowLoopback: false,
			}),
		}
		transport = ownedTr
		cleanup = ownedTr.CloseIdleConnections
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
			if _, _, err := b.checkTargetURL(req.URL.String(), connSpec); err != nil {
				return err
			}
			if err := b.consumeHTTPBudget(); err != nil {
				return err
			}
			return nil
		},
	}, cleanup
}

type multipartPart struct {
	Name        string `json:"name"`
	Value       string `json:"value"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	DataBase64  string `json:"dataBase64"`
}

func decodeBase64Flexible(raw string) ([]byte, error) {
	s := strings.TrimSpace(raw)
	if idx := strings.Index(s, ","); idx >= 0 && strings.HasPrefix(strings.ToLower(s[:idx]), "data:") && strings.Contains(strings.ToLower(s[:idx]), ";base64") {
		s = strings.TrimSpace(s[idx+1:])
	}
	if s == "" {
		return nil, nil
	}
	if strings.ContainsAny(s, "-_") {
		if len(s)%4 == 0 && strings.Contains(s, "=") {
			return base64.URLEncoding.DecodeString(s)
		}
		return base64.RawURLEncoding.DecodeString(s)
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawStdEncoding.DecodeString(s)
}

func sanitizeHeaderParam(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", "")
	s = strings.ReplaceAll(s, `"`, "")
	return strings.TrimSpace(s)
}

func encodeMultipartBody(parts []multipartPart, maxBody int) ([]byte, string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, p := range parts {
		name := sanitizeHeaderParam(p.Name)
		if name == "" {
			return nil, "", fmt.Errorf("multipart part requires a non-empty name")
		}
		if p.Filename != "" || p.DataBase64 != "" {
			data, err := decodeBase64Flexible(p.DataBase64)
			if err != nil {
				return nil, "", fmt.Errorf("invalid base64 data in multipart part %q: %w", name, err)
			}
			filename := sanitizeHeaderParam(p.Filename)
			if filename == "" {
				filename = "file.bin"
			}
			ct := sanitizeHeaderParam(p.ContentType)
			if ct == "" {
				ct = "application/octet-stream"
			}
			hdr := make(textproto.MIMEHeader)
			hdr.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, name, filename))
			hdr.Set("Content-Type", ct)
			pw, err := mw.CreatePart(hdr)
			if err != nil {
				return nil, "", fmt.Errorf("create multipart part %q: %w", name, err)
			}
			if _, err := pw.Write(data); err != nil {
				return nil, "", fmt.Errorf("write multipart part %q: %w", name, err)
			}
		} else {
			if err := mw.WriteField(name, p.Value); err != nil {
				return nil, "", fmt.Errorf("write multipart field %q: %w", name, err)
			}
		}
		if buf.Len() > maxBody {
			return nil, "", fmt.Errorf("request body exceeds %d bytes limit", maxBody)
		}
	}
	if err := mw.Close(); err != nil {
		return nil, "", fmt.Errorf("finalize multipart body: %w", err)
	}
	if buf.Len() > maxBody {
		return nil, "", fmt.Errorf("request body exceeds %d bytes limit", maxBody)
	}
	return buf.Bytes(), mw.FormDataContentType(), nil
}

func encodeRequestBody(hasForm bool, form map[string]string, hasJSON bool, jsonBody any, rawBody string, maxBody int) ([]byte, string, error) {
	switch {
	case hasForm:
		vals := url.Values{}
		for k, v := range form {
			vals.Set(k, v)
		}
		encoded := []byte(vals.Encode())
		if len(encoded) > maxBody {
			return nil, "", fmt.Errorf("request body exceeds %d bytes limit", maxBody)
		}
		return encoded, "application/x-www-form-urlencoded", nil
	case hasJSON:
		raw, err := json.Marshal(jsonBody)
		if err != nil {
			return nil, "", fmt.Errorf("encode json body: %w", err)
		}
		if len(raw) > maxBody {
			return nil, "", fmt.Errorf("request body exceeds %d bytes limit", maxBody)
		}
		return raw, "application/json", nil
	case rawBody != "":
		if len(rawBody) > maxBody {
			return nil, "", fmt.Errorf("request body exceeds %d bytes limit", maxBody)
		}
		return []byte(rawBody), "", nil
	default:
		return nil, "", nil
	}
}

func (b *HostBridge) handleHTTP(ctx context.Context, payloadJSON string) (any, error) {
	var in struct {
		Method          string            `json:"method"`
		URL             string            `json:"url"`
		Conn            string            `json:"conn"`
		Path            string            `json:"path"`
		Headers         map[string]string `json:"headers"`
		Query           map[string]string `json:"query"`
		Form            map[string]string `json:"form"`
		HasForm         bool              `json:"hasForm"`
		JSONBody        any               `json:"json"`
		HasJSON         bool              `json:"hasJson"`
		Multipart       []multipartPart   `json:"multipart"`
		HasMultipart    bool              `json:"hasMultipart"`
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

	var (
		connSpec  *ConnSpec
		parsedURL *url.URL
		err       error
	)
	if strings.TrimSpace(in.Conn) != "" {
		connSpec, err = b.resolveConn(in.Conn)
		if err != nil {
			return nil, err
		}
		u, rErr := resolveConnTargetURL(connSpec, in.Path, in.URL)
		if rErr != nil {
			return nil, rErr
		}
		parsedURL, _, err = b.checkTargetURL(u.String(), connSpec)
		if err != nil {
			return nil, err
		}
	} else {
		parsedURL, _, err = b.checkTargetURL(in.URL, nil)
		if err != nil {
			return nil, err
		}
	}

	if len(in.Query) > 0 {
		q := parsedURL.Query()
		for k, v := range in.Query {
			q.Set(k, v)
		}
		parsedURL.RawQuery = q.Encode()
	}

	var (
		bodyBytes []byte
		defaultCT string
	)
	if in.HasMultipart {
		bodyBytes, defaultCT, err = encodeMultipartBody(in.Multipart, MaxHostPayloadBytes)
	} else {
		bodyBytes, defaultCT, err = encodeRequestBody(in.HasForm, in.Form, in.HasJSON, in.JSONBody, in.Body, MaxHostPayloadBytes)
	}
	if err != nil {
		return nil, err
	}
	mergedHeaders, err := mergeOutboundHeaders(in.Headers, connSpec, defaultCT)
	if err != nil {
		return nil, err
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

	var bodyReader io.Reader
	if len(bodyBytes) > 0 {
		bodyReader = bytes.NewReader(bodyBytes)
	}
	req, err := http.NewRequestWithContext(reqCtx, method, parsedURL.String(), bodyReader)
	if err != nil {
		return nil, err
	}
	for k, v := range mergedHeaders {
		req.Header.Set(k, v)
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "ToolBay-Sandbox/1.0")
	}

	client, closeTransport := b.newHTTPClient(timeout, followRedirects, connSpec)
	defer closeTransport()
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

func (b *HostBridge) handleProxyStream(payloadJSON string) (any, error) {
	b.mu.Lock()
	alreadyRecorded := b.proxyStreamDirective != nil
	b.mu.Unlock()
	if alreadyRecorded {
		return nil, fmt.Errorf("ctx.proxyStream can only be called once per execution")
	}

	var in struct {
		URL           string            `json:"url"`
		Conn          string            `json:"conn"`
		Path          string            `json:"path"`
		Method        string            `json:"method"`
		Headers       map[string]string `json:"headers"`
		Query         map[string]string `json:"query"`
		Form          map[string]string `json:"form"`
		HasForm       bool              `json:"hasForm"`
		JSONBody      any               `json:"json"`
		HasJSON       bool              `json:"hasJson"`
		Body          string            `json:"body"`
		TimeoutMs     int64             `json:"timeoutMs"`
		IdleTimeoutMs int64             `json:"idleTimeoutMs"`
		Mode          string            `json:"mode"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}

	method := strings.ToUpper(strings.TrimSpace(in.Method))
	if method == "" {
		if in.HasJSON || in.HasForm || in.Body != "" {
			method = http.MethodPost
		} else {
			method = http.MethodGet
		}
	}
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead:
	default:
		return nil, fmt.Errorf("unsupported proxyStream HTTP method %q", method)
	}

	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	switch mode {
	case "", "sse", "streamable_http", "passthrough", "http":
	default:
		return nil, fmt.Errorf("unsupported proxyStream mode %q", in.Mode)
	}

	var (
		connSpec     *ConnSpec
		parsedURL    *url.URL
		allowPrivate bool
		err          error
	)
	if strings.TrimSpace(in.Conn) != "" {
		connSpec, err = b.resolveConn(in.Conn)
		if err != nil {
			return nil, err
		}
		u, rErr := resolveConnTargetURL(connSpec, in.Path, in.URL)
		if rErr != nil {
			return nil, rErr
		}
		parsedURL, allowPrivate, err = b.checkTargetURL(u.String(), connSpec)
		if err != nil {
			return nil, err
		}
	} else {
		parsedURL, allowPrivate, err = b.checkTargetURL(in.URL, nil)
		if err != nil {
			return nil, err
		}
	}

	if len(in.Query) > 0 {
		q := parsedURL.Query()
		for k, v := range in.Query {
			q.Set(k, v)
		}
		parsedURL.RawQuery = q.Encode()
	}

	bodyBytes, defaultCT, err := encodeRequestBody(in.HasForm, in.Form, in.HasJSON, in.JSONBody, in.Body, MaxStreamRequestBodyBytes)
	if err != nil {
		return nil, err
	}
	mergedHeaders, err := mergeOutboundHeaders(in.Headers, connSpec, defaultCT)
	if err != nil {
		return nil, err
	}

	var timeout time.Duration
	if in.TimeoutMs > 0 {
		timeout = time.Duration(in.TimeoutMs) * time.Millisecond
	}
	var idleTimeout time.Duration
	if in.IdleTimeoutMs > 0 {
		idleTimeout = time.Duration(in.IdleTimeoutMs) * time.Millisecond
	}

	dir := &ProxyStreamDirective{
		URL:          parsedURL.String(),
		Method:       method,
		Headers:      mergedHeaders,
		Body:         bodyBytes,
		Mode:         mode,
		Timeout:      timeout,
		IdleTimeout:  idleTimeout,
		AllowPrivate: allowPrivate,
		AllowedHost:  strings.ToLower(strings.TrimRight(strings.TrimSpace(parsedURL.Hostname()), ".")),
		ConnName:     strings.TrimSpace(in.Conn),
	}

	b.mu.Lock()
	b.proxyStreamDirective = dir
	b.mu.Unlock()

	return map[string]any{
		"__tb_proxy_stream": true,
		"directive":         dir.RedactedSummary(b.Redact),
	}, nil
}

func (b *HostBridge) handleStepRunLookup(payloadJSON string) (any, error) {
	if b.meta.WorkflowSteps == nil {
		return nil, fmt.Errorf("workflow step runtime is not enabled")
	}
	var in struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	hit, out, err := b.meta.WorkflowSteps.LookupRunStep(strings.TrimSpace(in.Key))
	if err != nil {
		return nil, err
	}
	return map[string]any{"hit": hit, "output": out}, nil
}

func (b *HostBridge) handleStepRunCommit(payloadJSON string) (any, error) {
	if b.meta.WorkflowSteps == nil {
		return nil, fmt.Errorf("workflow step runtime is not enabled")
	}
	var in struct {
		Key        string `json:"key"`
		Output     any    `json:"output"`
		DurationMs int64  `json:"durationMs"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	if err := b.meta.WorkflowSteps.CommitRunStep(strings.TrimSpace(in.Key), in.Output, in.DurationMs); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}

func (b *HostBridge) handleStepSleep(payloadJSON string) (any, error) {
	if b.meta.WorkflowSteps == nil {
		return nil, fmt.Errorf("workflow step runtime is not enabled")
	}
	var in struct {
		Key        string `json:"key"`
		DurationMs int64  `json:"durationMs"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	dec, err := b.meta.WorkflowSteps.SleepStep(strings.TrimSpace(in.Key), in.DurationMs)
	if err != nil {
		return nil, err
	}
	if dec.Suspend {
		decCopy := dec
		b.mu.Lock()
		b.suspendDecision = &decCopy
		b.mu.Unlock()
	}
	return dec, nil
}

func (b *HostBridge) handleStepWaitEvent(payloadJSON string) (any, error) {
	if b.meta.WorkflowSteps == nil {
		return nil, fmt.Errorf("workflow step runtime is not enabled")
	}
	var in struct {
		Key       string `json:"key"`
		EventKey  string `json:"eventKey"`
		TimeoutMs int64  `json:"timeoutMs"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &in); err != nil {
		return nil, err
	}
	dec, err := b.meta.WorkflowSteps.WaitForEventStep(strings.TrimSpace(in.Key), strings.TrimSpace(in.EventKey), in.TimeoutMs)
	if err != nil {
		return nil, err
	}
	if dec.Suspend {
		decCopy := dec
		b.mu.Lock()
		b.suspendDecision = &decCopy
		b.mu.Unlock()
	}
	return dec, nil
}

// NormalizeAllowedHosts validates and deduplicates exact hostnames (no wildcards, schemes, or paths).
func NormalizeAllowedHosts(raw []string, maxHosts int) ([]string, error) {
	if maxHosts <= 0 {
		maxHosts = MaxAllowedHosts
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		h := strings.ToLower(strings.TrimSpace(item))
		if h == "" {
			continue
		}
		if strings.Contains(h, "://") {
			u, err := url.Parse(h)
			if err != nil || u.Host == "" {
				return nil, fmt.Errorf("%w: invalid allowed host %q", ErrInvalidAllowedHost, item)
			}
			h = strings.ToLower(strings.TrimSpace(u.Hostname()))
		} else {
			h = strings.TrimRight(h, "/")
			if strings.ContainsAny(h, "/?#\\ \t") {
				return nil, fmt.Errorf("%w: allowed_hosts entry %q must be a bare hostname", ErrInvalidAllowedHost, item)
			}
			if u, err := url.Parse("https://" + h); err == nil && u.Hostname() != "" {
				h = strings.ToLower(u.Hostname())
			}
		}
		if h == "" || strings.Contains(h, "*") {
			return nil, fmt.Errorf("%w: allowed_hosts entry %q cannot use wildcards", ErrInvalidAllowedHost, item)
		}
		h = strings.TrimRight(h, ".")
		if _, dup := seen[h]; dup {
			continue
		}
		seen[h] = struct{}{}
		out = append(out, h)
	}
	if len(out) > maxHosts {
		return nil, fmt.Errorf("%w: allowed_hosts cannot exceed %d entries", ErrInvalidAllowedHost, maxHosts)
	}
	sort.Strings(out)
	return out, nil
}

// ExtractCandidateHosts scans a JS script for literal http(s) hostnames to display as UI suggestions.
func ExtractCandidateHosts(script string) []string {
	matches := hostURLRegex.FindAllStringSubmatch(script, -1)
	seen := make(map[string]struct{}, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		u, err := url.Parse("https://" + m[1])
		if err != nil {
			continue
		}
		h := strings.ToLower(strings.TrimRight(u.Hostname(), "."))
		if h == "" {
			continue
		}
		if _, dup := seen[h]; dup {
			continue
		}
		seen[h] = struct{}{}
		out = append(out, h)
	}
	sort.Strings(out)
	return out
}

// TruncateUTF8Bytes truncates s to at most maxBytes without splitting multi-byte UTF-8 runes.
func TruncateUTF8Bytes(s string, maxBytes int) string {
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

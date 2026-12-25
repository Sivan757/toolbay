package functions

import (
	"net/http"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/errcode"
	"github.com/Sivan757/toolbay/internal/notify"
	"github.com/Sivan757/toolbay/internal/service"
)

var (
	ErrValidation    = errcode.ErrValidation
	ErrForbidden     = errcode.ErrForbidden
	ErrNotFound      = errcode.ErrNotFound
	ErrConflict      = errcode.ErrConflict
	ErrQuotaExceeded = errcode.ErrQuotaExceeded
	ErrUnauthorized  = errcode.ErrUnauthorized
)

const (
	AuthModePublic    = "public"
	AuthModeVisitor   = "visitor"
	AuthModeWorkspace = "workspace"
	AuthModeToken     = "token"

	StatusOK       = "ok"
	StatusError    = "error"
	StatusTimeout  = "timeout"
	StatusOOM      = "oom"
	StatusStreamed = "streamed"

	MaxAllowedHosts      = 10
	MaxSecretsPerFn      = 20
	MaxHTTPRequestsCap   = 25
	DefaultHTTPRequests  = 10
	MaxRateLimitRPM      = 600
	DefaultRateLimitRPM  = 60
	MaxLogsRetainedTool  = 200
	SlowLogThresholdMs   = 1000
	LogFlushInterval     = 5 * time.Second
	LogBufferMaxPending  = 1000
)

// AccessChecker provides authoritative tool and workspace RBAC checks from internal/service.
type AccessChecker interface {
	WorkspaceRole(actor *auth.Actor, workspaceID string) (string, error)
	CanViewTool(actor *auth.Actor, toolRec *core.Record) bool
	CanManageTool(actor *auth.Actor, toolRec *core.Record) bool
	FindToolRecord(slug string) (*core.Record, error)
	ResolveEffectivePrivateHosts(workspaceID string) []string
	GetJobsPrivateHostAllowlist() []string
}

// DataAccessor provides sandbox KV and Table access matching internal/service.
type DataAccessor interface {
	GetKV(slug, key string) (*service.KVEntry, error)
	SetKV(slug, key string, value any, updatedBy string) (*service.KVEntry, error)
	DeleteKV(slug, key string) error
	QueryRows(slug, table string, opts service.RowQueryOptions) ([]service.RowDTO, int, error)
	AddRow(slug, table string, data map[string]any, createdBy string) (*service.RowDTO, error)
	UpdateRowWithOptions(slug, table, id string, opts service.UpdateRowOptions) (*service.RowDTO, error)
	DeleteRow(slug, table, id string) error
}

// ConnectionResolver resolves an enabled connection by name scoped to a tool's workspace/platform boundary.
type ConnectionResolver interface {
	ResolveConnectionForTool(toolRec *core.Record, connName string) (*notify.ResolvedConnection, error)
}

// ServiceOptions configures the request-triggered Functions service.
type ServiceOptions struct {
	Secret                   string
	Enabled                  bool
	RuntimeProfile           string // "strict" | "intranet"
	MaxConcurrent            int
	MaxMemoryMB              int
	MaxTimeoutSeconds        int
	MaxPerTool               int
	MaxScriptBytes           int
	StreamIdleTimeoutSeconds int
	StreamMaxDurationSeconds int
	Access                   AccessChecker
	Data                     DataAccessor
	Connections              ConnectionResolver
	EventEmitter             func(toolID, slug, eventName string, data map[string]any)
	HTTPTransport            http.RoundTripper // optional test override
}

// FunctionCapabilitiesDTO exposes active server limits and policy flags for Studio UI and CLI.
type FunctionCapabilitiesDTO struct {
	Enabled                  bool     `json:"enabled"`
	RuntimeProfile           string   `json:"runtime_profile"`
	MaxConcurrent            int      `json:"max_concurrent"`
	MaxMemoryMB              int      `json:"max_memory_mb"`
	DefaultTimeoutSeconds    int      `json:"default_timeout_seconds"`
	MaxTimeoutSeconds        int      `json:"max_timeout_seconds"`
	MaxPerTool               int      `json:"max_per_tool"`
	MaxAllowedHosts          int      `json:"max_allowed_hosts"`
	MaxSecretsPerFunction    int      `json:"max_secrets_per_function"`
	MaxScriptBytes           int      `json:"max_script_bytes"`
	MaxHTTPRequests          int      `json:"max_http_requests"`
	MaxRateLimitRPM          int      `json:"max_rate_limit_rpm"`
	StreamIdleTimeoutSeconds int      `json:"stream_idle_timeout_seconds"`
	StreamMaxDurationSeconds int      `json:"stream_max_duration_seconds"`
	HasPrivateAllowlist      bool     `json:"has_private_allowlist"`
	PrivateHostAllowlist     []string `json:"private_host_allowlist,omitempty"`
	WorkspacePrivateHosts    []string `json:"workspace_private_hosts,omitempty"`
}

// FunctionDTO is the redacted external representation of a request-triggered function.
type FunctionDTO struct {
	ID              string   `json:"id"`
	ToolID          string   `json:"tool_id"`
	ToolSlug        string   `json:"tool_slug"`
	WorkspaceID     string   `json:"workspace_id,omitempty"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	Enabled         bool     `json:"enabled"`
	Route           string   `json:"route"`
	Methods         []string `json:"methods"`
	AuthMode        string   `json:"auth_mode"`
	Script          string   `json:"script"`
	ScriptSHA256    string   `json:"script_sha256,omitempty"`
	AllowedHosts    []string `json:"allowed_hosts"`
	SecretsPreview  []string `json:"secrets_preview"`
	TimeoutSeconds  int      `json:"timeout_seconds"`
	MemoryLimitMB   int      `json:"memory_limit_mb"`
	MaxHTTPRequests int      `json:"max_http_requests"`
	RateLimitRPM    int      `json:"rate_limit_rpm"`
	DebugLogs       bool     `json:"debug_logs"`
	CreatedBy       string   `json:"created_by"`
	UpdatedBy       string   `json:"updated_by"`
	LastInvokedAt   string   `json:"last_invoked_at,omitempty"`
	LastStatus      string   `json:"last_status,omitempty"`
	LastError       string   `json:"last_error,omitempty"`
	LastDurationMs  int64    `json:"last_duration_ms"`
	Created         string   `json:"created"`
	Updated         string   `json:"updated"`
}

// CreateFunctionInput specifies fields for creating a request-triggered function.
type CreateFunctionInput struct {
	Name            string            `json:"name"`
	Description     string            `json:"description"`
	Enabled         *bool             `json:"enabled"`
	Route           string            `json:"route"`
	Methods         []string          `json:"methods"`
	AuthMode        string            `json:"auth_mode"`
	Script          string            `json:"script"`
	AllowedHosts    []string          `json:"allowed_hosts"`
	Secrets         map[string]string `json:"secrets"`
	TimeoutSeconds  int               `json:"timeout_seconds"`
	MemoryLimitMB   int               `json:"memory_limit_mb"`
	MaxHTTPRequests int               `json:"max_http_requests"`
	RateLimitRPM    int               `json:"rate_limit_rpm"`
	DebugLogs       *bool             `json:"debug_logs"`
}

// UpdateFunctionInput specifies partial updates for an existing function.
type UpdateFunctionInput struct {
	Name            *string           `json:"name"`
	Description     *string           `json:"description"`
	Enabled         *bool             `json:"enabled"`
	Route           *string           `json:"route"`
	Methods         *[]string         `json:"methods"`
	AuthMode        *string           `json:"auth_mode"`
	Script          *string           `json:"script"`
	AllowedHosts    *[]string         `json:"allowed_hosts"`
	Secrets         map[string]string `json:"secrets"`
	DeleteSecrets   []string          `json:"delete_secrets"`
	TimeoutSeconds  *int              `json:"timeout_seconds"`
	MemoryLimitMB   *int              `json:"memory_limit_mb"`
	MaxHTTPRequests *int              `json:"max_http_requests"`
	RateLimitRPM    *int              `json:"rate_limit_rpm"`
	DebugLogs       *bool             `json:"debug_logs"`
}

// FunctionLogDTO records an async-buffered function invocation log entry.
type FunctionLogDTO struct {
	ID           string `json:"id"`
	FunctionID   string `json:"function_id"`
	FunctionName string `json:"function_name"`
	ToolID       string `json:"tool_id"`
	ToolSlug     string `json:"tool_slug"`
	Route        string `json:"route"`
	Method       string `json:"method"`
	Status       string `json:"status"`
	HTTPStatus   int    `json:"http_status"`
	DurationMs   int64  `json:"duration_ms"`
	MemoryPeakKB int64  `json:"memory_peak_kb"`
	HTTPRequests int    `json:"http_requests"`
	Streamed     bool   `json:"streamed"`
	Logs         string `json:"logs"`
	Error        string `json:"error,omitempty"`
	TriggeredBy  string `json:"triggered_by,omitempty"`
	Created      string `json:"created"`
}

// RedactedStreamDirectivePreview exposes safe metadata for dry-run tests without ever leaking header values.
type RedactedStreamDirectivePreview struct {
	URL           string   `json:"url"`
	Method        string   `json:"method"`
	Mode          string   `json:"mode,omitempty"`
	HeaderNames   []string `json:"header_names"`
	TimeoutMs     int      `json:"timeout_ms,omitempty"`
	IdleTimeoutMs int      `json:"idle_timeout_ms,omitempty"`
}

// FunctionTestInput captures inline dry-run / test runner parameters.
type FunctionTestInput struct {
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Query   map[string]string `json:"query"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
	JSON    any               `json:"json"`
	DryRun  bool              `json:"dry_run"`
}

// FunctionTestResultDTO is returned by POST /api/toolbay/tools/{slug}/functions/{id}/test.
type FunctionTestResultDTO struct {
	Status          string                          `json:"status"`
	HTTPStatus      int                             `json:"http_status"`
	Headers         map[string]string               `json:"headers"`
	Body            string                          `json:"body"`
	JSON            any                             `json:"json,omitempty"`
	StreamDirective *RedactedStreamDirectivePreview `json:"stream_directive,omitempty"`
	DurationMs      int64                           `json:"duration_ms"`
	MemoryPeakKB    int64                           `json:"memory_peak_kb"`
	HTTPRequests    int                             `json:"http_requests"`
	Logs            string                          `json:"logs"`
	Error           string                          `json:"error,omitempty"`
}

// InvokeRequest captures a single HTTP or script-action invocation of a sandbox function.
type InvokeRequest struct {
	Method    string
	Path      string
	Params    map[string]string
	Query     map[string]string
	Headers   map[string]string
	Body      []byte
	Actor     *auth.Actor
	Visitor   *service.VisitorIdentity
	ClientIP  string
	Triggered string // "http" | "test" | "action" | "mcp_gateway"
	DryRun    bool
}

// NormalizeRuntimeProfile returns "intranet" or "strict".
func NormalizeRuntimeProfile(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "intranet") {
		return "intranet"
	}
	return "strict"
}

package workflows

import (
	"net/http"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/errcode"
	"github.com/Sivan757/toolbay/internal/functions"
)

var (
	ErrValidation    = errcode.ErrValidation
	ErrForbidden     = errcode.ErrForbidden
	ErrNotFound      = errcode.ErrNotFound
	ErrConflict      = errcode.ErrConflict
	ErrQuotaExceeded = errcode.ErrQuotaExceeded
)

const (
	RunStatusPending      = "pending"
	RunStatusRunning      = "running"
	RunStatusSleeping     = "sleeping"
	RunStatusWaitingEvent = "waiting_event"
	RunStatusSucceeded    = "succeeded"
	RunStatusFailed       = "failed"
	RunStatusCancelled    = "cancelled"

	StepKindRun       = "run"
	StepKindSleep     = "sleep"
	StepKindWaitEvent = "wait_event"

	StepStatusRunning      = "running"
	StepStatusSleeping     = "sleeping"
	StepStatusWaitingEvent = "waiting_event"
	StepStatusSucceeded    = "succeeded"
	StepStatusFailed       = "failed"
	StepStatusTimedOut     = "timed_out"

	MaxStepsPerRun        = 50
	MaxSleepDays          = 30
	MaxAllowedHosts       = 10
	MaxSecretsPerWorkflow = 20
	DefaultHTTPRequests   = 15
	MaxHTTPRequestsCap    = 30
	DefaultTickInterval   = 5 * time.Second
)

// ServiceOptions configures the SQLite durable Workflows service.
type ServiceOptions struct {
	Secret            string
	Enabled           bool
	RuntimeProfile    string // "strict" | "intranet"
	MaxPerTool        int
	MaxConcurrent     int
	MaxTimeoutSeconds int
	MaxMemoryMB       int
	MaxScriptBytes    int
	TickInterval      time.Duration
	Access            functions.AccessChecker
	Data              functions.DataAccessor
	Connections       functions.ConnectionResolver
	EventEmitter      func(toolID, slug, eventName string, data map[string]any)
	HTTPTransport     http.RoundTripper // optional test override
}

// WorkflowCapabilitiesDTO exposes active workflow limits for Studio UI and CLI.
type WorkflowCapabilitiesDTO struct {
	Enabled           bool   `json:"enabled"`
	RuntimeProfile    string `json:"runtime_profile"`
	MaxPerTool        int    `json:"max_per_tool"`
	MaxConcurrent     int    `json:"max_concurrent"`
	MaxTimeoutSeconds int    `json:"max_timeout_seconds"`
	MaxMemoryMB       int    `json:"max_memory_mb"`
	MaxScriptBytes    int    `json:"max_script_bytes"`
	MaxStepsPerRun    int    `json:"max_steps_per_run"`
	MaxSleepDays      int    `json:"max_sleep_days"`
}

// WorkflowDTO is the redacted external representation of a durable workflow definition.
type WorkflowDTO struct {
	ID              string   `json:"id"`
	ToolID          string   `json:"tool_id"`
	ToolSlug        string   `json:"tool_slug"`
	WorkspaceID     string   `json:"workspace_id,omitempty"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	Enabled         bool     `json:"enabled"`
	Script          string   `json:"script"`
	ScriptSHA256    string   `json:"script_sha256,omitempty"`
	AllowedHosts    []string `json:"allowed_hosts"`
	SecretsPreview  []string `json:"secrets_preview"`
	TimeoutSeconds  int      `json:"timeout_seconds"`
	MemoryLimitMB   int      `json:"memory_limit_mb"`
	MaxHTTPRequests int      `json:"max_http_requests"`
	CreatedBy       string   `json:"created_by"`
	UpdatedBy       string   `json:"updated_by"`
	LastRunAt       string   `json:"last_run_at,omitempty"`
	LastStatus      string   `json:"last_status,omitempty"`
	LastError       string   `json:"last_error,omitempty"`
	Created         string   `json:"created"`
	Updated         string   `json:"updated"`
}

// CreateWorkflowInput specifies parameters for creating a durable workflow.
type CreateWorkflowInput struct {
	Name            string            `json:"name"`
	Description     string            `json:"description"`
	Enabled         *bool             `json:"enabled"`
	Script          string            `json:"script"`
	AllowedHosts    []string          `json:"allowed_hosts"`
	Secrets         map[string]string `json:"secrets"`
	TimeoutSeconds  int               `json:"timeout_seconds"`
	MemoryLimitMB   int               `json:"memory_limit_mb"`
	MaxHTTPRequests int               `json:"max_http_requests"`
}

// UpdateWorkflowInput specifies partial updates for a durable workflow.
type UpdateWorkflowInput struct {
	Name            *string           `json:"name"`
	Description     *string           `json:"description"`
	Enabled         *bool             `json:"enabled"`
	Script          *string           `json:"script"`
	AllowedHosts    *[]string         `json:"allowed_hosts"`
	Secrets         map[string]string `json:"secrets"`
	DeleteSecrets   []string          `json:"delete_secrets"`
	TimeoutSeconds  *int              `json:"timeout_seconds"`
	MemoryLimitMB   *int              `json:"memory_limit_mb"`
	MaxHTTPRequests *int              `json:"max_http_requests"`
}

// WorkflowRunDTO represents one durable workflow execution instance.
type WorkflowRunDTO struct {
	ID              string `json:"id"`
	WorkflowID      string `json:"workflow_id"`
	WorkflowName    string `json:"workflow_name"`
	ToolID          string `json:"tool_id"`
	ToolSlug        string `json:"tool_slug"`
	Status          string `json:"status"`
	InputJSON       any    `json:"input_json,omitempty"`
	OutputJSON      any    `json:"output_json,omitempty"`
	Error           string `json:"error,omitempty"`
	WakeAt          string `json:"wake_at,omitempty"`
	WaitingEventKey string `json:"waiting_event_key,omitempty"`
	EventTimeoutAt  string `json:"event_timeout_at,omitempty"`
	TriggeredBy     string `json:"triggered_by,omitempty"`
	StepsCompleted  int    `json:"steps_completed"`
	StartedAt       string `json:"started_at,omitempty"`
	CompletedAt     string `json:"completed_at,omitempty"`
	Created         string `json:"created"`
	Updated         string `json:"updated"`
}

// WorkflowStepDTO represents one persisted step in a durable workflow run journal.
type WorkflowStepDTO struct {
	ID         string `json:"id"`
	RunID      string `json:"run_id"`
	StepKey    string `json:"step_key"`
	Kind       string `json:"kind"`
	Status     string `json:"status"`
	OutputJSON any    `json:"output_json,omitempty"`
	Error      string `json:"error,omitempty"`
	WakeAt     string `json:"wake_at,omitempty"`
	EventKey   string `json:"event_key,omitempty"`
	DurationMs int64  `json:"duration_ms"`
	Attempts   int    `json:"attempts"`
	Created    string `json:"created"`
	Updated    string `json:"updated"`
}

// SignalEventInput delivers an external resume signal to waiting workflow runs.
type SignalEventInput struct {
	EventKey string `json:"event_key"`
	Payload  any    `json:"payload"`
	RunID    string `json:"run_id,omitempty"`
}

// SignalEventResult reports how many runs matched and were resumed.
type SignalEventResult struct {
	Matched     int              `json:"matched"`
	ResumedRuns []WorkflowRunDTO `json:"resumed_runs"`
}

func isPlatformAdminActor(actor *auth.Actor) bool {
	return actor != nil && actor.IsAdmin && !actor.IsScopedToken() && strings.TrimSpace(actor.WorkspaceID) == ""
}

func canManageByProfile(access functions.AccessChecker, runtimeProfile string, actor *auth.Actor, toolRec *core.Record) bool {
	if actor == nil || toolRec == nil || access == nil {
		return false
	}
	if !access.CanManageTool(actor, toolRec) {
		return false
	}
	if actor.IsAdmin {
		return true
	}
	if functions.NormalizeRuntimeProfile(runtimeProfile) == "intranet" {
		return true
	}
	wsID := strings.TrimSpace(toolRec.GetString("workspace_id"))
	if wsID == "" {
		return false
	}
	role, err := access.WorkspaceRole(actor, wsID)
	if err != nil {
		return false
	}
	r := strings.ToLower(strings.TrimSpace(role))
	return r == "owner" || r == "admin"
}

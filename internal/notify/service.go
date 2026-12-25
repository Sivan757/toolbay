package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/errcode"
	"github.com/Sivan757/toolbay/internal/netguard"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/secretbox"
)

const (
	MaxRulesPerTool        = 10
	MaxDeliveriesPerTool   = 100
	notifyQueueCapacity    = 256
	notifyWorkerCount      = 4
	deliveryRequestTimeout = 8 * time.Second
	maxRenderedTitleBytes  = 300
	maxRenderedExcerpt     = 2048
	maxErrorBytes          = 1000
)

var (
	ErrValidation     = errcode.ErrValidation
	ErrForbidden      = errcode.ErrForbidden
	ErrNotFound       = errcode.ErrNotFound
	ErrConflict       = errcode.ErrConflict
	ErrQuotaExceeded  = errcode.ErrQuotaExceeded
	ErrNotImplemented = errcode.ErrNotImplemented

	allowedNotifyEvents = map[string]struct{}{
		"row.created":      {},
		"row.updated":      {},
		"row.deleted":      {},
		"kv.updated":       {},
		"action.executed":  {},
		"feedback.created": {},
		"tool.published":   {},
		"job.succeeded":    {},
		"job.failed":       {},
		"*":                {},
	}

	defaultRetryBackoffs = []time.Duration{
		1 * time.Second,
		3 * time.Second,
	}
)

// AccessChecker provides authoritative workspace and tool RBAC checks from internal/service.
type AccessChecker interface {
	WorkspaceRole(actor *auth.Actor, workspaceID string) (string, error)
	CanViewTool(actor *auth.Actor, toolRec *core.Record) bool
	CanManageTool(actor *auth.Actor, toolRec *core.Record) bool
}

// ServiceOptions configures the Notification Service.
type ServiceOptions struct {
	Secret               string
	AllowPrivateWebhooks bool
	TickInterval         time.Duration
	Access               AccessChecker
	PrivateHostProvider  func(scope, workspaceID string) []string
	ToolURLBuilder       func(slug string) string
	HTTPClient           *http.Client
	RetryBackoffs        []time.Duration
}

// ConnectionDTO is the redacted external representation of a notification channel.
type ConnectionDTO struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Description    string         `json:"description"`
	Scope          string         `json:"scope"` // "user" | "workspace" | "platform"
	WorkspaceID    string         `json:"workspace_id,omitempty"`
	OwnerID        string         `json:"owner_id"`
	OwnerName      string         `json:"owner_name"`
	ProviderType   string         `json:"provider_type"` // "feishu_webhook" | "generic_webhook" | "feishu_app_bot"
	ConfigPreview  map[string]any `json:"config_preview"`
	Enabled        bool           `json:"enabled"`
	CanManage      bool           `json:"can_manage"`
	LastTestStatus string         `json:"last_test_status,omitempty"`
	LastTestError  string         `json:"last_test_error,omitempty"`
	LastTestedAt   string         `json:"last_tested_at,omitempty"`
	Created        string         `json:"created"`
	Updated        string         `json:"updated"`
}

// CreateConnectionInput specifies parameters for creating a notification channel.
type CreateConnectionInput struct {
	Name          string         `json:"name"`
	Description   string         `json:"description"`
	Scope         string         `json:"scope"`
	WorkspaceID   string         `json:"workspace_id"`
	WorkspaceSlug string         `json:"workspace_slug,omitempty"`
	ProviderType  string         `json:"provider_type"`
	Config        map[string]any `json:"config"`
	Enabled       *bool          `json:"enabled"`
}

// UpdateConnectionInput specifies partial updates for an existing notification channel.
type UpdateConnectionInput struct {
	Name        *string        `json:"name"`
	Description *string        `json:"description"`
	Config      map[string]any `json:"config"`
	Enabled     *bool          `json:"enabled"`
}

// NotifyRuleDTO represents a per-tool cron or event notification rule.
type NotifyRuleDTO struct {
	ID             string             `json:"id"`
	ToolID         string             `json:"tool_id"`
	ToolSlug       string             `json:"tool_slug"`
	WorkspaceID    string             `json:"workspace_id,omitempty"`
	ConnectionID   string             `json:"connection_id"`
	ConnectionName string             `json:"connection_name,omitempty"`
	ProviderType   string             `json:"provider_type,omitempty"`
	Name           string             `json:"name"`
	Description    string             `json:"description"`
	Enabled        bool               `json:"enabled"`
	TriggerType    string             `json:"trigger_type"` // "cron" | "event"
	CronExpr       string             `json:"cron_expr,omitempty"`
	Timezone       string             `json:"timezone,omitempty"`
	Events         []string           `json:"events,omitempty"`
	EventFilter    map[string]string  `json:"event_filter,omitempty"`
	DataContext    *NotifyDataContext `json:"data_context,omitempty"`
	Condition      *NotifyCondition   `json:"condition,omitempty"`
	Template       NotifyTemplate     `json:"template"`
	CreatedBy      string             `json:"created_by"`
	LastRunAt      string             `json:"last_run_at,omitempty"`
	NextRunAt      string             `json:"next_run_at,omitempty"`
	LastStatus     string             `json:"last_status,omitempty"`
	LastError      string             `json:"last_error,omitempty"`
	Created        string             `json:"created"`
	Updated        string             `json:"updated"`
}

// CreateRuleInput specifies parameters for creating a per-tool notification rule.
type CreateRuleInput struct {
	Name         string             `json:"name"`
	Description  string             `json:"description"`
	ConnectionID string             `json:"connection_id"`
	Enabled      *bool              `json:"enabled"`
	TriggerType  string             `json:"trigger_type"`
	CronExpr     string             `json:"cron_expr"`
	Timezone     string             `json:"timezone"`
	Events       []string           `json:"events"`
	EventFilter  map[string]string  `json:"event_filter"`
	DataContext  *NotifyDataContext `json:"data_context"`
	Condition    *NotifyCondition   `json:"condition"`
	Template     NotifyTemplate     `json:"template"`
}

// UpdateRuleInput specifies partial updates for an existing notification rule.
// Explicit JSON null for data_context or condition clears the corresponding field.
type UpdateRuleInput struct {
	Name         *string            `json:"name"`
	Description  *string            `json:"description"`
	ConnectionID *string            `json:"connection_id"`
	Enabled      *bool              `json:"enabled"`
	TriggerType  *string            `json:"trigger_type"`
	CronExpr     *string            `json:"cron_expr"`
	Timezone     *string            `json:"timezone"`
	Events       *[]string          `json:"events"`
	EventFilter  *map[string]string `json:"event_filter"`
	DataContext  *NotifyDataContext `json:"data_context"`
	ClearDataCtx bool               `json:"clear_data_context,omitempty"`
	Condition    *NotifyCondition   `json:"condition"`
	ClearCond    bool               `json:"clear_condition,omitempty"`
	Template     *NotifyTemplate    `json:"template"`
}

// UnmarshalJSON distinguishes omitted data_context/condition fields from explicit JSON null.
func (u *UpdateRuleInput) UnmarshalJSON(data []byte) error {
	type alias UpdateRuleInput
	var aux alias
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*u = UpdateRuleInput(aux)

	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(data, &rawMap); err == nil {
		if rawDC, ok := rawMap["data_context"]; ok && bytes.Equal(bytes.TrimSpace(rawDC), []byte("null")) {
			u.ClearDataCtx = true
		}
		if rawCond, ok := rawMap["condition"]; ok && bytes.Equal(bytes.TrimSpace(rawCond), []byte("null")) {
			u.ClearCond = true
		}
	}
	return nil
}

// NotifyDeliveryDTO records a notification delivery attempt or skipped audit entry.
type NotifyDeliveryDTO struct {
	ID              string `json:"id"`
	RuleID          string `json:"rule_id,omitempty"`
	ConnectionID    string `json:"connection_id"`
	ToolID          string `json:"tool_id,omitempty"`
	ToolSlug        string `json:"tool_slug,omitempty"`
	DeliveryID      string `json:"delivery_id"`
	TriggerSource   string `json:"trigger_source"` // "cron" | "event" | "manual_test" | "connection_test"
	EventName       string `json:"event_name,omitempty"`
	Status          string `json:"status"` // "success" | "failed" | "skipped"
	StatusCode      int    `json:"status_code"`
	Attempts        int    `json:"attempts"`
	DurationMs      int64  `json:"duration_ms"`
	Error           string `json:"error,omitempty"`
	RenderedTitle   string `json:"rendered_title,omitempty"`
	RenderedExcerpt string `json:"rendered_excerpt,omitempty"`
	ResponseExcerpt string `json:"response_excerpt,omitempty"`
	Created         string `json:"created"`
}

type deliveryJob struct {
	ruleID        string
	toolID        string
	toolSlug      string
	triggerSource string
	eventName     string
	eventData     map[string]any
	triggeredAt   time.Time
	skipCondition bool
	sync          bool
}

// Service manages reusable notification channels, cron/event notification rules,
// background delivery workers, and delivery audit logs.
type Service struct {
	app                 core.App
	box                 *secretbox.Box
	allowPrivate        bool
	tickInterval        time.Duration
	access              AccessChecker
	privateHostProvider func(scope, workspaceID string) []string
	toolURLBuilder      func(slug string) string
	httpClient     *http.Client
	retryBackoffs  []time.Duration

	queue     chan deliveryJob
	cronMu    sync.Mutex
	workerMu  sync.Mutex
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	clockFunc func() time.Time
}

// ClampTickSeconds normalizes TOOLBAY_NOTIFY_TICK_SECONDS into [5s..60s] with 15s default.
func ClampTickSeconds(sec int) time.Duration {
	if sec <= 0 {
		sec = DefaultTickSeconds
	}
	if sec < MinTickSeconds {
		sec = MinTickSeconds
	}
	if sec > MaxTickSeconds {
		sec = MaxTickSeconds
	}
	return time.Duration(sec) * time.Second
}

// NewService constructs a notification Service bound to app.
func NewService(app core.App, opts ServiceOptions) *Service {
	tick := opts.TickInterval
	if tick <= 0 {
		tick = DefaultTickSeconds * time.Second
	}
	backoffs := opts.RetryBackoffs
	if len(backoffs) == 0 {
		backoffs = defaultRetryBackoffs
	}
	box, _ := secretbox.New(opts.Secret)
	return &Service{
		app:                 app,
		box:                 box,
		allowPrivate:        opts.AllowPrivateWebhooks,
		tickInterval:        tick,
		access:              opts.Access,
		privateHostProvider: opts.PrivateHostProvider,
		toolURLBuilder:      opts.ToolURLBuilder,
		httpClient:          opts.HTTPClient,
		retryBackoffs:       backoffs,
		queue:               make(chan deliveryJob, notifyQueueCapacity),
		clockFunc:           func() time.Time { return time.Now().UTC() },
	}
}

// Start launches the background delivery workers and cron scheduler loop.
func (s *Service) Start(ctx context.Context) {
	if s == nil {
		return
	}
	s.workerMu.Lock()
	if s.cancel != nil {
		s.workerMu.Unlock()
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel

	for i := 0; i < notifyWorkerCount; i++ {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			for {
				select {
				case <-runCtx.Done():
					s.drainQueue()
					return
				case job := <-s.queue:
					_, _ = s.executeRuleJob(runCtx, job)
				}
			}
		}()
	}

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(s.tickInterval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				s.ProcessDueCronRules(runCtx, s.now())
			}
		}
	}()

	s.workerMu.Unlock()
}

// Stop cancels the scheduler and workers, draining any queued delivery jobs cleanly.
func (s *Service) Stop() {
	if s == nil {
		return
	}
	s.workerMu.Lock()
	cancel := s.cancel
	s.cancel = nil
	s.workerMu.Unlock()

	if cancel != nil {
		cancel()
	}
	s.wg.Wait()
}

func (s *Service) drainQueue() {
	for {
		select {
		case job := <-s.queue:
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			job.sync = true // single attempt during shutdown drain
			_, _ = s.executeRuleJob(ctx, job)
			cancel()
		default:
			return
		}
	}
}

func (s *Service) now() time.Time {
	if s != nil && s.clockFunc != nil {
		return s.clockFunc().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) outboundHTTPClient() *http.Client {
	if s.httpClient != nil {
		return s.httpClient
	}
	return netguard.NewSafeHTTPClient(deliveryRequestTimeout, s.allowPrivate)
}

func (s *Service) canonicalToolURL(slug string) string {
	norm := strings.ToLower(strings.TrimSpace(slug))
	if s.toolURLBuilder != nil {
		return s.toolURLBuilder(norm)
	}
	if norm == "" {
		return ""
	}
	return "/t/" + norm + "/"
}

// --- Connection CRUD & Sync Test ---

// ListConnections lists notification channels visible to actor, optionally filtered by scope and workspace.
func (s *Service) ListConnections(actor *auth.Actor, scopeFilter, workspaceFilter string) ([]ConnectionDTO, error) {
	if actor == nil {
		return nil, ErrForbidden
	}
	normScope := strings.ToLower(strings.TrimSpace(scopeFilter))
	if normScope != "" && normScope != "user" && normScope != "workspace" && normScope != "platform" {
		return nil, fmt.Errorf("%w: invalid scope %q (must be user, workspace, or platform)", ErrValidation, scopeFilter)
	}

	wsID, err := s.resolveWorkspaceID(workspaceFilter)
	if err != nil {
		return nil, err
	}
	if wsID != "" && !actor.AllowsWorkspace(wsID) {
		return nil, ErrForbidden
	}

	var filters []string
	params := dbx.Params{}
	if normScope != "" {
		filters = append(filters, "scope = {:scope}")
		params["scope"] = normScope
		if normScope == "workspace" && wsID != "" {
			filters = append(filters, "workspace_id = {:ws}")
			params["ws"] = wsID
		}
	} else if wsID != "" {
		filters = append(filters, "(scope != 'workspace' || workspace_id = {:ws})")
		params["ws"] = wsID
	}

	var recs []*core.Record
	if len(filters) > 0 {
		recs, err = s.app.FindRecordsByFilter(schema.ColConnections, strings.Join(filters, " && "), "-created", 500, 0, params)
	} else {
		recs, err = s.app.FindRecordsByFilter(schema.ColConnections, "", "-created", 500, 0)
	}
	if err != nil {
		return nil, err
	}

	out := make([]ConnectionDTO, 0, len(recs))
	for _, rec := range recs {
		if !s.canReadOrBindConnection(actor, rec, "") {
			continue
		}
		out = append(out, s.recordToConnectionDTO(rec, s.canManageConnection(actor, rec)))
	}
	return out, nil
}

// CreateConnection creates a new encrypted notification channel after validating RBAC and SSRF/config rules.
func (s *Service) CreateConnection(in CreateConnectionInput, actor *auth.Actor) (*ConnectionDTO, error) {
	if actor == nil {
		return nil, ErrForbidden
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 120 {
		return nil, fmt.Errorf("%w: connection name must be 1-120 characters", ErrValidation)
	}
	desc := strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(desc) > 500 {
		return nil, fmt.Errorf("%w: connection description cannot exceed 500 characters", ErrValidation)
	}

	scope := strings.ToLower(strings.TrimSpace(in.Scope))
	if scope == "" {
		scope = "user"
	}
	var workspaceID string
	switch scope {
	case "user":
		workspaceID = ""
	case "workspace":
		rawWS := strings.TrimSpace(in.WorkspaceID)
		if rawWS == "" {
			rawWS = strings.TrimSpace(in.WorkspaceSlug)
		}
		if rawWS == "" {
			return nil, fmt.Errorf("%w: workspace_id is required for workspace-scoped connections", ErrValidation)
		}
		resolvedWS, err := s.resolveWorkspaceID(rawWS)
		if err != nil {
			return nil, err
		}
		if !s.canManageWorkspaceConnections(actor, resolvedWS) {
			return nil, fmt.Errorf("%w: only workspace owners/admins or platform admins can create workspace connections", ErrForbidden)
		}
		workspaceID = resolvedWS
	case "platform":
		if !isUnscopedAdmin(actor) {
			return nil, fmt.Errorf("%w: only platform admins can create platform connections", ErrForbidden)
		}
		workspaceID = ""
	default:
		return nil, fmt.Errorf("%w: scope must be user, workspace, or platform", ErrValidation)
	}

	adapter, err := GetAdapter(in.ProviderType)
	if err != nil {
		return nil, err
	}
	var (
		normalizedCfg map[string]any
		preview       map[string]any
	)
	if aware, ok := adapter.(privateHostAwareAdapter); ok {
		normalizedCfg, preview, err = aware.ValidateWithPrivateHosts(in.Config, nil, s.allowPrivate, s.allowedPrivateHostsForScope(scope, workspaceID))
	} else {
		normalizedCfg, preview, err = adapter.ValidateAndNormalize(in.Config, nil, s.allowPrivate)
	}
	if err != nil {
		return nil, err
	}
	configEnc, err := s.box.EncryptJSON(normalizedCfg)
	if err != nil {
		return nil, fmt.Errorf("encrypt connection config: %w", err)
	}

	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	col, err := s.app.FindCollectionByNameOrId(schema.ColConnections)
	if err != nil {
		return nil, err
	}
	rec := core.NewRecord(col)
	rec.Set("name", name)
	rec.Set("description", desc)
	rec.Set("scope", scope)
	rec.Set("workspace_id", workspaceID)
	rec.Set("owner_id", actor.ID)
	rec.Set("owner_name", actorDisplayName(actor))
	rec.Set("provider_type", adapter.Type())
	rec.Set("config_enc", configEnc)
	rec.Set("config_preview", preview)
	rec.Set("enabled", enabled)
	rec.Set("last_test_status", "")
	rec.Set("last_test_error", "")
	rec.Set("last_tested_at", "")

	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	dto := s.recordToConnectionDTO(rec, true)
	return &dto, nil
}

// UpdateConnection partially updates a notification channel, preserving omitted encrypted secrets.
func (s *Service) UpdateConnection(id string, in UpdateConnectionInput, actor *auth.Actor) (*ConnectionDTO, error) {
	if actor == nil {
		return nil, ErrForbidden
	}
	rec, err := s.findConnectionRecord(id)
	if err != nil {
		return nil, err
	}
	if !s.canManageConnection(actor, rec) {
		return nil, ErrForbidden
	}

	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || utf8.RuneCountInString(name) > 120 {
			return nil, fmt.Errorf("%w: connection name must be 1-120 characters", ErrValidation)
		}
		rec.Set("name", name)
	}
	if in.Description != nil {
		desc := strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(desc) > 500 {
			return nil, fmt.Errorf("%w: connection description cannot exceed 500 characters", ErrValidation)
		}
		rec.Set("description", desc)
	}
	if in.Enabled != nil {
		rec.Set("enabled", *in.Enabled)
	}
	if in.Config != nil {
		adapter, err := GetAdapter(rec.GetString("provider_type"))
		if err != nil {
			return nil, err
		}
		var existingCfg map[string]any
		if decErr := s.box.DecryptJSON(rec.GetString("config_enc"), &existingCfg); decErr != nil {
			return nil, fmt.Errorf("decrypt existing config: %w", decErr)
		}
		var (
			normalizedCfg map[string]any
			preview       map[string]any
		)
		if aware, ok := adapter.(privateHostAwareAdapter); ok {
			normalizedCfg, preview, err = aware.ValidateWithPrivateHosts(in.Config, existingCfg, s.allowPrivate, s.allowedPrivateHostsForScope(rec.GetString("scope"), rec.GetString("workspace_id")))
		} else {
			normalizedCfg, preview, err = adapter.ValidateAndNormalize(in.Config, existingCfg, s.allowPrivate)
		}
		if err != nil {
			return nil, err
		}
		configEnc, err := s.box.EncryptJSON(normalizedCfg)
		if err != nil {
			return nil, fmt.Errorf("encrypt connection config: %w", err)
		}
		rec.Set("config_enc", configEnc)
		rec.Set("config_preview", preview)
	}

	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	dto := s.recordToConnectionDTO(rec, true)
	return &dto, nil
}

// DeleteConnection deletes a notification channel if no notification rules still bind to it (409 otherwise).
func (s *Service) DeleteConnection(id string, actor *auth.Actor) error {
	if actor == nil {
		return ErrForbidden
	}
	rec, err := s.findConnectionRecord(id)
	if err != nil {
		return err
	}
	if !s.canManageConnection(actor, rec) {
		return ErrForbidden
	}
	boundCount, err := s.app.CountRecords(schema.ColNotifyRules, dbx.HashExp{"connection_id": rec.Id})
	if err != nil {
		return err
	}
	if boundCount > 0 {
		return fmt.Errorf("%w: connection is still referenced by %d notification rule(s)", ErrConflict, boundCount)
	}
	return s.app.Delete(rec)
}

// TestConnection synchronously sends a connectivity test message through the connection and logs the result.
func (s *Service) TestConnection(id string, actor *auth.Actor) (*NotifyDeliveryDTO, error) {
	if actor == nil {
		return nil, ErrForbidden
	}
	rec, err := s.findConnectionRecord(id)
	if err != nil {
		return nil, err
	}
	if !s.canManageConnection(actor, rec) {
		return nil, ErrForbidden
	}

	adapter, err := GetAdapter(rec.GetString("provider_type"))
	if err != nil {
		return nil, err
	}
	var cfg map[string]any
	if err := s.box.DecryptJSON(rec.GetString("config_enc"), &cfg); err != nil {
		return nil, fmt.Errorf("decrypt connection config: %w", err)
	}

	now := s.now()
	loc, _, _ := LoadTimezone(DefaultTimezone)
	if loc == nil {
		loc = time.UTC
	}
	deliveryID := randomDeliveryID()
	msg := RenderedMessage{
		DeliveryID:    deliveryID,
		TriggerSource: "connection_test",
		Format:        "card",
		Title:         "ToolBay 通知通道测试",
		Body:          fmt.Sprintf("通道「%s」连通性测试消息。\n时间：%s", rec.GetString("name"), now.In(loc).Format("2006-01-02 15:04:05")),
		Timestamp:     now,
		Context: map[string]any{
			"connection_id":   rec.Id,
			"connection_name": rec.GetString("name"),
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), deliveryRequestTimeout)
	defer cancel()

	started := time.Now()
	client := s.outboundHTTPClientForConnection(rec)
	res := adapter.Send(ctx, client, cfg, msg)
	durationMs := time.Since(started).Milliseconds()

	status := "failed"
	testStatus := "error"
	if res.Success {
		status = "success"
		testStatus = "ok"
	}

	dto := s.recordDelivery(deliveryLogInput{
		ConnectionID:    rec.Id,
		DeliveryID:      deliveryID,
		TriggerSource:   "connection_test",
		Status:          status,
		StatusCode:      res.StatusCode,
		Attempts:        1,
		DurationMs:      durationMs,
		Error:           res.Error,
		RenderedTitle:   msg.Title,
		RenderedExcerpt: msg.Body,
		ResponseExcerpt: res.ResponseExcerpt,
	})

	rec.Set("last_test_status", testStatus)
	rec.Set("last_test_error", truncateUTF8(res.Error, maxErrorBytes))
	rec.Set("last_tested_at", now.Format(time.RFC3339))
	_ = s.app.Save(rec)

	return dto, nil
}

// --- Notification Rules CRUD & Sync Test ---

// ListRules returns all notification rules and recent deliveries for a tool (Tool Manager).
func (s *Service) ListRules(slug string, actor *auth.Actor) ([]NotifyRuleDTO, []NotifyDeliveryDTO, error) {
	toolRec, err := s.requireToolManage(slug, actor)
	if err != nil {
		return nil, nil, err
	}

	ruleRecs, err := s.app.FindRecordsByFilter(
		schema.ColNotifyRules,
		"tool_id = {:tid}",
		"-created",
		50,
		0,
		dbx.Params{"tid": toolRec.Id},
	)
	if err != nil {
		return nil, nil, err
	}

	connMeta := s.loadConnectionMetaMap(ruleRecs)
	rules := make([]NotifyRuleDTO, 0, len(ruleRecs))
	for _, r := range ruleRecs {
		rules = append(rules, recordToRuleDTO(r, connMeta))
	}

	delivRecs, err := s.app.FindRecordsByFilter(
		schema.ColNotifyDeliveries,
		"tool_id = {:tid}",
		"-created",
		50,
		0,
		dbx.Params{"tid": toolRec.Id},
	)
	if err != nil {
		return nil, nil, err
	}
	deliveries := make([]NotifyDeliveryDTO, 0, len(delivRecs))
	for _, r := range delivRecs {
		deliveries = append(deliveries, recordToDeliveryDTO(r))
	}
	return rules, deliveries, nil
}

// CreateRule validates and creates a cron or event notification rule bound to a visible connection.
func (s *Service) CreateRule(slug string, in CreateRuleInput, actor *auth.Actor) (*NotifyRuleDTO, error) {
	toolRec, err := s.requireToolManage(slug, actor)
	if err != nil {
		return nil, err
	}

	count, err := s.app.CountRecords(schema.ColNotifyRules, dbx.HashExp{"tool_id": toolRec.Id})
	if err != nil {
		return nil, err
	}
	if count >= MaxRulesPerTool {
		return nil, fmt.Errorf("%w: maximum of %d notification rules allowed per tool", ErrQuotaExceeded, MaxRulesPerTool)
	}

	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 120 {
		return nil, fmt.Errorf("%w: rule name must be 1-120 characters", ErrValidation)
	}
	desc := strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(desc) > 500 {
		return nil, fmt.Errorf("%w: rule description cannot exceed 500 characters", ErrValidation)
	}

	connRec, err := s.findConnectionRecord(in.ConnectionID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, fmt.Errorf("%w: connection_id %q not found", ErrValidation, in.ConnectionID)
		}
		return nil, err
	}
	if !s.canReadOrBindConnection(actor, connRec, toolRec.GetString("workspace_id")) {
		return nil, fmt.Errorf("%w: you do not have permission to bind connection %q", ErrForbidden, connRec.Id)
	}
	if !IsNotificationProvider(connRec.GetString("provider_type")) {
		return nil, fmt.Errorf("%w: connection type %q cannot be used as a notification channel", ErrValidation, connRec.GetString("provider_type"))
	}

	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	dataCtx, err := ValidateDataContext(in.DataContext)
	if err != nil {
		return nil, err
	}
	cond, err := ValidateCondition(in.Condition, dataCtx)
	if err != nil {
		return nil, err
	}
	tpl, err := ValidateTemplate(in.Template)
	if err != nil {
		return nil, err
	}

	triggerType := strings.ToLower(strings.TrimSpace(in.TriggerType))
	var (
		cronExpr    string
		normTZ      string
		nextRunAt   string
		events      []string
		eventFilter map[string]string
	)
	switch triggerType {
	case "cron":
		sched, loc, tz, err := ValidateCronExpression(in.CronExpr, in.Timezone)
		if err != nil {
			return nil, err
		}
		cronExpr = sched.raw
		normTZ = tz
		if enabled {
			nextRunAt = sched.Next(s.now(), loc).UTC().Format(time.RFC3339)
		}
	case "event":
		evList, err := normalizeNotifyEvents(in.Events)
		if err != nil {
			return nil, err
		}
		ef, err := normalizeEventFilter(in.EventFilter)
		if err != nil {
			return nil, err
		}
		_, tz, err := LoadTimezone(in.Timezone)
		if err != nil {
			return nil, err
		}
		events = evList
		eventFilter = ef
		normTZ = tz
	default:
		return nil, fmt.Errorf("%w: trigger_type must be cron or event", ErrValidation)
	}

	col, err := s.app.FindCollectionByNameOrId(schema.ColNotifyRules)
	if err != nil {
		return nil, err
	}
	rec := core.NewRecord(col)
	rec.Set("tool_id", toolRec.Id)
	rec.Set("tool_slug", toolRec.GetString("slug"))
	rec.Set("workspace_id", toolRec.GetString("workspace_id"))
	rec.Set("connection_id", connRec.Id)
	rec.Set("name", name)
	rec.Set("description", desc)
	rec.Set("enabled", enabled)
	rec.Set("trigger_type", triggerType)
	rec.Set("cron_expr", cronExpr)
	rec.Set("timezone", normTZ)
	rec.Set("events", events)
	rec.Set("event_filter", eventFilter)
	rec.Set("data_context", dataCtx)
	rec.Set("condition", cond)
	rec.Set("template", tpl)
	rec.Set("created_by", actorLabel(actor))
	rec.Set("last_run_at", "")
	rec.Set("next_run_at", nextRunAt)
	rec.Set("last_status", "")
	rec.Set("last_error", "")

	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	dto := recordToRuleDTO(rec, map[string]connectionMeta{
		connRec.Id: {name: connRec.GetString("name"), providerType: connRec.GetString("provider_type")},
	})
	return &dto, nil
}

// UpdateRule partially updates an existing tool notification rule and recomputes next_run_at when applicable.
func (s *Service) UpdateRule(slug, ruleID string, in UpdateRuleInput, actor *auth.Actor) (*NotifyRuleDTO, error) {
	toolRec, err := s.requireToolManage(slug, actor)
	if err != nil {
		return nil, err
	}
	rec, err := s.findToolRuleRecord(toolRec.Id, ruleID)
	if err != nil {
		return nil, err
	}

	curDTO := recordToRuleDTO(rec, nil)

	name := curDTO.Name
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == "" || utf8.RuneCountInString(name) > 120 {
			return nil, fmt.Errorf("%w: rule name must be 1-120 characters", ErrValidation)
		}
	}
	desc := curDTO.Description
	if in.Description != nil {
		desc = strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(desc) > 500 {
			return nil, fmt.Errorf("%w: rule description cannot exceed 500 characters", ErrValidation)
		}
	}

	connID := curDTO.ConnectionID
	if in.ConnectionID != nil {
		connID = strings.TrimSpace(*in.ConnectionID)
	}
	connRec, err := s.findConnectionRecord(connID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, fmt.Errorf("%w: connection_id %q not found", ErrValidation, connID)
		}
		return nil, err
	}
	if in.ConnectionID != nil && !s.canReadOrBindConnection(actor, connRec, toolRec.GetString("workspace_id")) {
		return nil, fmt.Errorf("%w: you do not have permission to bind connection %q", ErrForbidden, connRec.Id)
	}
	if !IsNotificationProvider(connRec.GetString("provider_type")) {
		return nil, fmt.Errorf("%w: connection type %q cannot be used as a notification channel", ErrValidation, connRec.GetString("provider_type"))
	}

	enabled := curDTO.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	triggerType := curDTO.TriggerType
	if in.TriggerType != nil {
		triggerType = strings.ToLower(strings.TrimSpace(*in.TriggerType))
	}

	cronExpr := curDTO.CronExpr
	if in.CronExpr != nil {
		cronExpr = strings.TrimSpace(*in.CronExpr)
	}
	tz := curDTO.Timezone
	if in.Timezone != nil {
		tz = strings.TrimSpace(*in.Timezone)
	}
	events := curDTO.Events
	if in.Events != nil {
		events = *in.Events
	}
	eventFilter := curDTO.EventFilter
	if in.EventFilter != nil {
		eventFilter = *in.EventFilter
	}

	dataCtx := curDTO.DataContext
	if in.ClearDataCtx {
		dataCtx = nil
	} else if in.DataContext != nil {
		dataCtx = in.DataContext
	}
	dataCtx, err = ValidateDataContext(dataCtx)
	if err != nil {
		return nil, err
	}

	cond := curDTO.Condition
	if in.ClearCond {
		cond = nil
	} else if in.Condition != nil {
		cond = in.Condition
	}
	cond, err = ValidateCondition(cond, dataCtx)
	if err != nil {
		return nil, err
	}

	tpl := curDTO.Template
	if in.Template != nil {
		tpl = *in.Template
	}
	tpl, err = ValidateTemplate(tpl)
	if err != nil {
		return nil, err
	}

	var nextRunAt string
	switch triggerType {
	case "cron":
		sched, loc, normTZ, err := ValidateCronExpression(cronExpr, tz)
		if err != nil {
			return nil, err
		}
		cronExpr = sched.raw
		tz = normTZ
		events = nil
		eventFilter = nil
		if enabled {
			nextRunAt = sched.Next(s.now(), loc).UTC().Format(time.RFC3339)
		}
	case "event":
		evList, err := normalizeNotifyEvents(events)
		if err != nil {
			return nil, err
		}
		ef, err := normalizeEventFilter(eventFilter)
		if err != nil {
			return nil, err
		}
		_, normTZ, err := LoadTimezone(tz)
		if err != nil {
			return nil, err
		}
		cronExpr = ""
		nextRunAt = ""
		tz = normTZ
		events = evList
		eventFilter = ef
	default:
		return nil, fmt.Errorf("%w: trigger_type must be cron or event", ErrValidation)
	}

	rec.Set("connection_id", connRec.Id)
	rec.Set("name", name)
	rec.Set("description", desc)
	rec.Set("enabled", enabled)
	rec.Set("trigger_type", triggerType)
	rec.Set("cron_expr", cronExpr)
	rec.Set("timezone", tz)
	rec.Set("events", events)
	rec.Set("event_filter", eventFilter)
	rec.Set("data_context", dataCtx)
	rec.Set("condition", cond)
	rec.Set("template", tpl)
	rec.Set("next_run_at", nextRunAt)

	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	dto := recordToRuleDTO(rec, map[string]connectionMeta{
		connRec.Id: {name: connRec.GetString("name"), providerType: connRec.GetString("provider_type")},
	})
	return &dto, nil
}

// DeleteRule deletes a notification rule owned by the given tool.
func (s *Service) DeleteRule(slug, ruleID string, actor *auth.Actor) error {
	toolRec, err := s.requireToolManage(slug, actor)
	if err != nil {
		return err
	}
	rec, err := s.findToolRuleRecord(toolRec.Id, ruleID)
	if err != nil {
		return err
	}
	return s.app.Delete(rec)
}

// TestRule synchronously renders the rule template with live data_context and sends a manual test delivery.
func (s *Service) TestRule(slug, ruleID string, actor *auth.Actor) (*NotifyDeliveryDTO, error) {
	return s.TestRuleWithOptions(slug, ruleID, actor, false)
}

// TestRuleWithOptions executes a synchronous rule test, optionally honoring skip conditions.
func (s *Service) TestRuleWithOptions(slug, ruleID string, actor *auth.Actor, respectCondition bool) (*NotifyDeliveryDTO, error) {
	toolRec, err := s.requireToolManage(slug, actor)
	if err != nil {
		return nil, err
	}
	ruleRec, err := s.findToolRuleRecord(toolRec.Id, ruleID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), deliveryRequestTimeout)
	defer cancel()
	return s.executeRuleJob(ctx, deliveryJob{
		ruleID:        ruleRec.Id,
		toolID:        toolRec.Id,
		toolSlug:      toolRec.GetString("slug"),
		triggerSource: "manual_test",
		eventName:     "manual.test",
		triggeredAt:   s.now(),
		skipCondition: !respectCondition,
		sync:          true,
	})
}

// ListDeliveries lists notification delivery logs for a tool (Tool Viewer or Manager).
func (s *Service) ListDeliveries(slug, ruleID string, limit int, actor *auth.Actor) ([]NotifyDeliveryDTO, error) {
	toolRec, err := s.requireToolNotificationRead(slug, actor)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > MaxDeliveriesPerTool {
		limit = MaxDeliveriesPerTool
	}
	filter := "tool_id = {:tid}"
	params := dbx.Params{"tid": toolRec.Id}
	if rid := strings.TrimSpace(ruleID); rid != "" {
		filter += " && rule_id = {:rid}"
		params["rid"] = rid
	}
	recs, err := s.app.FindRecordsByFilter(schema.ColNotifyDeliveries, filter, "-created", limit, 0, params)
	if err != nil {
		return nil, err
	}
	out := make([]NotifyDeliveryDTO, 0, len(recs))
	for _, r := range recs {
		out = append(out, recordToDeliveryDTO(r))
	}
	return out, nil
}

// DeleteToolNotifications cascade-deletes all notification rules and delivery logs for a deleted tool.
func (s *Service) DeleteToolNotifications(toolID string) {
	if s == nil || s.app == nil || strings.TrimSpace(toolID) == "" {
		return
	}
	for _, col := range []string{schema.ColNotifyRules, schema.ColNotifyDeliveries} {
		for {
			rows, err := s.app.FindRecordsByFilter(col, "tool_id = {:tid}", "", 500, 0, dbx.Params{"tid": toolID})
			if err != nil || len(rows) == 0 {
				break
			}
			for _, r := range rows {
				_ = s.app.Delete(r)
			}
			if len(rows) < 500 {
				break
			}
		}
	}
}

// --- Cron Scheduler & Event Dispatch ---

// ProcessDueCronRules scans due cron rules, advances persisted next_run_at atomically under a lock,
// skips missed windows (>5m) with an audit log, and enqueues eligible rules for async delivery.
func (s *Service) ProcessDueCronRules(ctx context.Context, now time.Time) {
	if s == nil || s.app == nil {
		return
	}
	nowUTC := now.UTC()
	nowStr := nowUTC.Format(time.RFC3339)

	s.cronMu.Lock()
	defer s.cronMu.Unlock()

	dueRules, err := s.app.FindRecordsByFilter(
		schema.ColNotifyRules,
		"trigger_type = 'cron' && enabled = true && next_run_at != '' && next_run_at <= {:now}",
		"next_run_at",
		200,
		0,
		dbx.Params{"now": nowStr},
	)
	if err != nil || len(dueRules) == 0 {
		return
	}

	for _, rule := range dueRules {
		if ctx != nil && ctx.Err() != nil {
			return
		}
		scheduledStr := strings.TrimSpace(rule.GetString("next_run_at"))
		scheduledAt, parseErr := time.Parse(time.RFC3339, scheduledStr)
		if parseErr != nil {
			scheduledAt = nowUTC
		}

		sched, err := ParseCron(rule.GetString("cron_expr"))
		if err != nil {
			rule.Set("next_run_at", "")
			rule.Set("last_status", "error")
			rule.Set("last_error", truncateUTF8("invalid cron_expr: "+err.Error(), maxErrorBytes))
			_ = s.app.Save(rule)
			continue
		}
		loc, _, err := LoadTimezone(rule.GetString("timezone"))
		if err != nil {
			loc = time.UTC
		}

		nextRun := sched.Next(nowUTC, loc)
		if nextRun.IsZero() {
			rule.Set("next_run_at", "")
		} else {
			rule.Set("next_run_at", nextRun.UTC().Format(time.RFC3339))
		}

		// Missed-run grace window check (> 5m): advance watermark and write audit skip without sending stale alert.
		if nowUTC.Sub(scheduledAt) > MissedRunGraceWindow {
			rule.Set("last_status", "skipped")
			rule.Set("last_error", "missed_window_exceeded")
			if err := s.app.Save(rule); err != nil {
				slog.Warn("toolbay notify failed to save skipped cron watermark", "rule_id", rule.Id, "error", err)
				continue
			}
			s.recordDelivery(deliveryLogInput{
				RuleID:        rule.Id,
				ConnectionID:  rule.GetString("connection_id"),
				ToolID:        rule.GetString("tool_id"),
				ToolSlug:      rule.GetString("tool_slug"),
				DeliveryID:    randomDeliveryID(),
				TriggerSource: "cron",
				Status:        "skipped",
				Error:         "missed_window_exceeded",
			})
			continue
		}

		rule.Set("last_run_at", nowStr)
		if err := s.app.Save(rule); err != nil {
			slog.Warn("toolbay notify failed to advance cron watermark", "rule_id", rule.Id, "error", err)
			continue
		}

		job := deliveryJob{
			ruleID:        rule.Id,
			toolID:        rule.GetString("tool_id"),
			toolSlug:      rule.GetString("tool_slug"),
			triggerSource: "cron",
			triggeredAt:   nowUTC,
		}
		s.enqueue(job)
	}
}

// EmitEvent matches enabled event-triggered rules for a tool and enqueues them asynchronously without blocking callers.
func (s *Service) EmitEvent(toolID, slug, event string, data map[string]any) {
	if s == nil || s.app == nil {
		return
	}
	normEvent := strings.ToLower(strings.TrimSpace(event))
	if normEvent == "" {
		return
	}
	if strings.TrimSpace(toolID) == "" && strings.TrimSpace(slug) != "" {
		if toolRec, err := s.findToolRecord(slug); err == nil && toolRec != nil {
			toolID = toolRec.Id
			slug = toolRec.GetString("slug")
		}
	}
	if strings.TrimSpace(toolID) == "" {
		return
	}

	rules, err := s.app.FindRecordsByFilter(
		schema.ColNotifyRules,
		"tool_id = {:tid} && trigger_type = 'event' && enabled = true",
		"",
		MaxRulesPerTool,
		0,
		dbx.Params{"tid": toolID},
	)
	if err != nil || len(rules) == 0 {
		return
	}

	nowUTC := s.now()
	for _, rule := range rules {
		var events []string
		_ = rule.UnmarshalJSONField("events", &events)
		if !matchesNotifyEvent(events, normEvent) {
			continue
		}
		var filter map[string]string
		_ = rule.UnmarshalJSONField("event_filter", &filter)
		if !matchesEventFilter(filter, data) {
			continue
		}
		s.enqueue(deliveryJob{
			ruleID:        rule.Id,
			toolID:        toolID,
			toolSlug:      rule.GetString("tool_slug"),
			triggerSource: "event",
			eventName:     normEvent,
			eventData:     data,
			triggeredAt:   nowUTC,
		})
	}
}

func (s *Service) enqueue(job deliveryJob) {
	if s.queue == nil {
		return
	}
	select {
	case s.queue <- job:
	default:
		slog.Warn("toolbay notify queue full, dropping job", "rule_id", job.ruleID, "tool", job.toolSlug, "source", job.triggerSource)
	}
}

func (s *Service) executeRuleJob(ctx context.Context, job deliveryJob) (*NotifyDeliveryDTO, error) {
	ruleRec, err := s.app.FindRecordById(schema.ColNotifyRules, job.ruleID)
	if err != nil {
		return nil, err
	}
	toolRec, err := s.app.FindRecordById(schema.ColTools, ruleRec.GetString("tool_id"))
	if err != nil {
		return nil, err
	}
	connRec, connErr := s.app.FindRecordById(schema.ColConnections, ruleRec.GetString("connection_id"))

	now := job.triggeredAt
	if now.IsZero() {
		now = s.now()
	}
	loc, _, tzErr := LoadTimezone(ruleRec.GetString("timezone"))
	if tzErr != nil {
		loc = time.UTC
	}

	var (
		dataCtxSpec *NotifyDataContext
		cond        *NotifyCondition
		tpl         NotifyTemplate
	)
	_ = ruleRec.UnmarshalJSONField("data_context", &dataCtxSpec)
	_ = ruleRec.UnmarshalJSONField("condition", &cond)
	_ = ruleRec.UnmarshalJSONField("template", &tpl)

	var extraKV []string
	if cond != nil && cond.Key != "" {
		switch strings.ToLower(strings.TrimSpace(cond.Kind)) {
		case "kv_equals", "kv_contains_today_weekday", "kv_contains_tomorrow_weekday":
			extraKV = append(extraKV, cond.Key)
		}
	}

	toolSlug := toolRec.GetString("slug")
	dataVals, dataErr := LoadDataContextAt(s.app, toolSlug, dataCtxSpec, now.In(loc), extraKV...)
	if dataErr != nil {
		dto := s.recordRuleFailure(ruleRec, toolRec, job, "failed to load data_context: "+dataErr.Error(), 0, 0, "", "", "")
		return dto, nil
	}

	if !job.skipCondition {
		ok, skipReason := EvaluateCondition(cond, dataVals, now, loc)
		if !ok {
			dto := s.recordDelivery(deliveryLogInput{
				RuleID:        ruleRec.Id,
				ConnectionID:  ruleRec.GetString("connection_id"),
				ToolID:        toolRec.Id,
				ToolSlug:      toolSlug,
				DeliveryID:    randomDeliveryID(),
				TriggerSource: job.triggerSource,
				EventName:     job.eventName,
				Status:        "skipped",
				Error:         skipReason,
			})
			ruleRec.Set("last_status", "skipped")
			ruleRec.Set("last_error", truncateUTF8(skipReason, maxErrorBytes))
			ruleRec.Set("last_run_at", now.UTC().Format(time.RFC3339))
			_ = s.app.Save(ruleRec)
			return dto, nil
		}
	}

	deliveryID := randomDeliveryID()
	rendered := RenderTemplate(tpl, RenderVars{
		DeliveryID:    deliveryID,
		RuleID:        ruleRec.Id,
		ToolID:        toolRec.Id,
		ToolSlug:      toolSlug,
		ToolName:      toolRec.GetString("name"),
		ToolURL:       s.canonicalToolURL(toolSlug),
		TriggerSource: job.triggerSource,
		EventName:     job.eventName,
		EventData:     job.eventData,
		Now:           now,
		Loc:           loc,
		Data:          dataVals,
	})

	if connErr != nil || connRec == nil {
		dto := s.recordRuleFailure(ruleRec, toolRec, job, "bound connection not found", 0, 0, rendered.Title, rendered.Body, "")
		return dto, nil
	}
	if !connRec.GetBool("enabled") {
		dto := s.recordRuleFailure(ruleRec, toolRec, job, "bound connection is disabled", 0, 0, rendered.Title, rendered.Body, "")
		return dto, nil
	}

	adapter, err := GetAdapter(connRec.GetString("provider_type"))
	if err != nil {
		dto := s.recordRuleFailure(ruleRec, toolRec, job, err.Error(), 0, 0, rendered.Title, rendered.Body, "")
		return dto, nil
	}
	var connCfg map[string]any
	if err := s.box.DecryptJSON(connRec.GetString("config_enc"), &connCfg); err != nil {
		dto := s.recordRuleFailure(ruleRec, toolRec, job, "decrypt connection config failed", 0, 0, rendered.Title, rendered.Body, "")
		return dto, nil
	}

	maxAttempts := 1
	if !job.sync {
		maxAttempts = 1 + len(s.retryBackoffs)
	}

	client := s.outboundHTTPClient()
	started := time.Now()
	var (
		res      SendResult
		attempts int
	)
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		attempts = attempt
		reqCtx, reqCancel := context.WithTimeout(ctx, deliveryRequestTimeout)
		res = adapter.Send(reqCtx, client, connCfg, rendered)
		reqCancel()

		if res.Success || !res.Retryable || attempt == maxAttempts {
			break
		}
		backoff := s.retryBackoffs[attempt-1]
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			attempt = maxAttempts
		case <-timer.C:
		}
	}
	durationMs := time.Since(started).Milliseconds()

	status := "failed"
	ruleStatus := "error"
	if res.Success {
		status = "success"
		ruleStatus = "ok"
	}

	dto := s.recordDelivery(deliveryLogInput{
		RuleID:          ruleRec.Id,
		ConnectionID:    connRec.Id,
		ToolID:          toolRec.Id,
		ToolSlug:        toolSlug,
		DeliveryID:      deliveryID,
		TriggerSource:   job.triggerSource,
		EventName:       job.eventName,
		Status:          status,
		StatusCode:      res.StatusCode,
		Attempts:        attempts,
		DurationMs:      durationMs,
		Error:           res.Error,
		RenderedTitle:   rendered.Title,
		RenderedExcerpt: rendered.Body,
		ResponseExcerpt: res.ResponseExcerpt,
	})

	ruleRec.Set("last_status", ruleStatus)
	ruleRec.Set("last_error", truncateUTF8(res.Error, maxErrorBytes))
	ruleRec.Set("last_run_at", now.UTC().Format(time.RFC3339))
	_ = s.app.Save(ruleRec)

	return dto, nil
}

func (s *Service) recordRuleFailure(
	ruleRec, toolRec *core.Record,
	job deliveryJob,
	errMsg string,
	statusCode int,
	attempts int,
	title, body, respExcerpt string,
) *NotifyDeliveryDTO {
	dto := s.recordDelivery(deliveryLogInput{
		RuleID:          ruleRec.Id,
		ConnectionID:    ruleRec.GetString("connection_id"),
		ToolID:          toolRec.Id,
		ToolSlug:        toolRec.GetString("slug"),
		DeliveryID:      randomDeliveryID(),
		TriggerSource:   job.triggerSource,
		EventName:       job.eventName,
		Status:          "failed",
		StatusCode:      statusCode,
		Attempts:        attempts,
		Error:           errMsg,
		RenderedTitle:   title,
		RenderedExcerpt: body,
		ResponseExcerpt: respExcerpt,
	})
	ruleRec.Set("last_status", "error")
	ruleRec.Set("last_error", truncateUTF8(errMsg, maxErrorBytes))
	ruleRec.Set("last_run_at", s.now().Format(time.RFC3339))
	_ = s.app.Save(ruleRec)
	return dto
}

type deliveryLogInput struct {
	RuleID          string
	ConnectionID    string
	ToolID          string
	ToolSlug        string
	DeliveryID      string
	TriggerSource   string
	EventName       string
	Status          string
	StatusCode      int
	Attempts        int
	DurationMs      int64
	Error           string
	RenderedTitle   string
	RenderedExcerpt string
	ResponseExcerpt string
}

func (s *Service) recordDelivery(in deliveryLogInput) *NotifyDeliveryDTO {
	errMsg := truncateUTF8(in.Error, maxErrorBytes)
	title := truncateUTF8(in.RenderedTitle, maxRenderedTitleBytes)
	excerpt := truncateUTF8(in.RenderedExcerpt, maxRenderedExcerpt)
	respExcerpt := truncateUTF8(in.ResponseExcerpt, maxRenderedExcerpt)

	dto := &NotifyDeliveryDTO{
		RuleID:          in.RuleID,
		ConnectionID:    in.ConnectionID,
		ToolID:          in.ToolID,
		ToolSlug:        in.ToolSlug,
		DeliveryID:      in.DeliveryID,
		TriggerSource:   in.TriggerSource,
		EventName:       in.EventName,
		Status:          in.Status,
		StatusCode:      in.StatusCode,
		Attempts:        in.Attempts,
		DurationMs:      in.DurationMs,
		Error:           errMsg,
		RenderedTitle:   title,
		RenderedExcerpt: excerpt,
		ResponseExcerpt: respExcerpt,
		Created:         s.now().Format(time.RFC3339),
	}

	if s.app == nil {
		return dto
	}
	col, err := s.app.FindCollectionByNameOrId(schema.ColNotifyDeliveries)
	if err != nil {
		return dto
	}
	rec := core.NewRecord(col)
	rec.Set("rule_id", in.RuleID)
	rec.Set("connection_id", in.ConnectionID)
	rec.Set("tool_id", in.ToolID)
	rec.Set("tool_slug", in.ToolSlug)
	rec.Set("delivery_id", in.DeliveryID)
	rec.Set("trigger_source", in.TriggerSource)
	rec.Set("event_name", in.EventName)
	rec.Set("status", in.Status)
	rec.Set("status_code", in.StatusCode)
	rec.Set("attempts", in.Attempts)
	rec.Set("duration_ms", in.DurationMs)
	rec.Set("error", errMsg)
	rec.Set("rendered_title", title)
	rec.Set("rendered_excerpt", excerpt)
	rec.Set("response_excerpt", respExcerpt)
	if err := s.app.Save(rec); err == nil {
		dto.ID = rec.Id
		dto.Created = rec.GetDateTime("created").String()
	}
	if in.ToolID != "" {
		s.pruneToolDeliveries(in.ToolID)
	}
	return dto
}

func (s *Service) pruneToolDeliveries(toolID string) {
	excess, err := s.app.FindRecordsByFilter(
		schema.ColNotifyDeliveries,
		"tool_id = {:tid}",
		"-created",
		200,
		MaxDeliveriesPerTool,
		dbx.Params{"tid": toolID},
	)
	if err != nil {
		return
	}
	for _, r := range excess {
		_ = s.app.Delete(r)
	}
}

// --- RBAC & Lookup Helpers ---

func (s *Service) workspaceRole(actor *auth.Actor, workspaceID string) string {
	if actor == nil || s.access == nil || strings.TrimSpace(workspaceID) == "" {
		return ""
	}
	role, err := s.access.WorkspaceRole(actor, workspaceID)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(role))
}

func isUnscopedAdmin(actor *auth.Actor) bool {
	return actor != nil && actor.IsAdmin && !actor.IsScopedToken() && strings.TrimSpace(actor.WorkspaceID) == ""
}

func (s *Service) canManageWorkspaceConnections(actor *auth.Actor, workspaceID string) bool {
	if actor == nil || workspaceID == "" {
		return false
	}
	if !actor.AllowsWorkspace(workspaceID) {
		return false
	}
	if isUnscopedAdmin(actor) || (actor.IsAdmin && !actor.IsScopedToken()) {
		return true
	}
	role := s.workspaceRole(actor, workspaceID)
	return role == "owner" || role == "admin"
}

func (s *Service) canManageConnection(actor *auth.Actor, connRec *core.Record) bool {
	if actor == nil || connRec == nil {
		return false
	}
	if isUnscopedAdmin(actor) {
		return true
	}
	switch connRec.GetString("scope") {
	case "user":
		return connRec.GetString("owner_id") == actor.ID
	case "workspace":
		return s.canManageWorkspaceConnections(actor, connRec.GetString("workspace_id"))
	case "platform":
		return isUnscopedAdmin(actor)
	default:
		return false
	}
}

func (s *Service) canReadOrBindConnection(actor *auth.Actor, connRec *core.Record, toolWorkspaceID string) bool {
	if actor == nil || connRec == nil {
		return false
	}
	scope := connRec.GetString("scope")
	switch scope {
	case "platform":
		return true
	case "user":
		return connRec.GetString("owner_id") == actor.ID || isUnscopedAdmin(actor)
	case "workspace":
		connWS := connRec.GetString("workspace_id")
		if !actor.AllowsWorkspace(connWS) {
			return false
		}
		if toolWorkspaceID != "" && connWS != toolWorkspaceID && !isUnscopedAdmin(actor) {
			return false
		}
		if isUnscopedAdmin(actor) || (actor.IsAdmin && !actor.IsScopedToken()) {
			return true
		}
		role := s.workspaceRole(actor, connWS)
		return role == "owner" || role == "admin" || role == "developer"
	default:
		return false
	}
}

func (s *Service) canManageTool(actor *auth.Actor, toolRec *core.Record) bool {
	if actor == nil || toolRec == nil {
		return false
	}
	if !actor.AllowsSlug(toolRec.GetString("slug")) {
		return false
	}
	if !actor.AllowsWorkspace(toolRec.GetString("workspace_id")) {
		return false
	}
	if s.access != nil {
		return s.access.CanManageTool(actor, toolRec)
	}
	if isUnscopedAdmin(actor) || actor.IsAdmin {
		return true
	}
	if wsID := toolRec.GetString("workspace_id"); wsID != "" {
		role := s.workspaceRole(actor, wsID)
		if role == "owner" || role == "admin" || role == "developer" {
			return true
		}
	}
	ownerID := toolRec.GetString("owner_id")
	return ownerID != "" && ownerID == actor.ID
}

func (s *Service) canViewToolNotifications(actor *auth.Actor, toolRec *core.Record) bool {
	if actor == nil || toolRec == nil {
		return false
	}
	if !actor.AllowsSlug(toolRec.GetString("slug")) {
		return false
	}
	if !actor.AllowsWorkspace(toolRec.GetString("workspace_id")) {
		return false
	}
	if s.canManageTool(actor, toolRec) {
		return true
	}
	if wsID := toolRec.GetString("workspace_id"); wsID != "" {
		role := s.workspaceRole(actor, wsID)
		return role == "owner" || role == "admin" || role == "developer" || role == "viewer"
	}
	return false
}

func (s *Service) requireToolManage(slug string, actor *auth.Actor) (*core.Record, error) {
	toolRec, err := s.findToolRecord(slug)
	if err != nil {
		return nil, err
	}
	if !s.canManageTool(actor, toolRec) {
		return nil, ErrForbidden
	}
	return toolRec, nil
}

func (s *Service) requireToolNotificationRead(slug string, actor *auth.Actor) (*core.Record, error) {
	toolRec, err := s.findToolRecord(slug)
	if err != nil {
		return nil, err
	}
	if !s.canViewToolNotifications(actor, toolRec) {
		return nil, ErrForbidden
	}
	return toolRec, nil
}

func (s *Service) findToolRecord(slug string) (*core.Record, error) {
	norm := strings.ToLower(strings.TrimSpace(slug))
	if norm == "" {
		return nil, ErrNotFound
	}
	rec, err := s.app.FindFirstRecordByFilter(schema.ColTools, "slug = {:slug}", dbx.Params{"slug": norm})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return rec, nil
}

func (s *Service) findConnectionRecord(id string) (*core.Record, error) {
	cleanID := strings.TrimSpace(id)
	if cleanID == "" {
		return nil, ErrNotFound
	}
	rec, err := s.app.FindRecordById(schema.ColConnections, cleanID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return rec, nil
}

func (s *Service) findToolRuleRecord(toolID, ruleID string) (*core.Record, error) {
	cleanID := strings.TrimSpace(ruleID)
	if cleanID == "" {
		return nil, ErrNotFound
	}
	rec, err := s.app.FindFirstRecordByFilter(
		schema.ColNotifyRules,
		"id = {:id} && tool_id = {:tid}",
		dbx.Params{"id": cleanID, "tid": toolID},
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return rec, nil
}

func (s *Service) resolveWorkspaceID(idOrSlug string) (string, error) {
	trimmed := strings.TrimSpace(idOrSlug)
	if trimmed == "" {
		return "", nil
	}
	if s.app == nil {
		return trimmed, nil
	}
	if _, err := s.app.FindCollectionByNameOrId("tb_workspaces"); err != nil {
		// Workspaces table not initialized in isolated notify unit test; keep raw ID.
		return trimmed, nil
	}
	rec, err := s.app.FindFirstRecordByFilter(
		"tb_workspaces",
		"id = {:raw} || slug = {:slug}",
		dbx.Params{"raw": trimmed, "slug": strings.ToLower(trimmed)},
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("%w: workspace %q not found", ErrNotFound, trimmed)
		}
		return "", err
	}
	return rec.Id, nil
}

// --- DTO Mapping & Event Matching Helpers ---

type connectionMeta struct {
	name         string
	providerType string
}

func (s *Service) loadConnectionMetaMap(rules []*core.Record) map[string]connectionMeta {
	out := make(map[string]connectionMeta)
	seen := make(map[string]struct{})
	for _, r := range rules {
		cid := r.GetString("connection_id")
		if cid == "" {
			continue
		}
		if _, ok := seen[cid]; ok {
			continue
		}
		seen[cid] = struct{}{}
		if connRec, err := s.app.FindRecordById(schema.ColConnections, cid); err == nil && connRec != nil {
			out[cid] = connectionMeta{
				name:         connRec.GetString("name"),
				providerType: connRec.GetString("provider_type"),
			}
		}
	}
	return out
}

func (s *Service) recordToConnectionDTO(r *core.Record, canManage bool) ConnectionDTO {
	preview := make(map[string]any)
	_ = r.UnmarshalJSONField("config_preview", &preview)
	if preview == nil {
		preview = map[string]any{}
	}
	return ConnectionDTO{
		ID:             r.Id,
		Name:           r.GetString("name"),
		Description:    r.GetString("description"),
		Scope:          r.GetString("scope"),
		WorkspaceID:    r.GetString("workspace_id"),
		OwnerID:        r.GetString("owner_id"),
		OwnerName:      r.GetString("owner_name"),
		ProviderType:   r.GetString("provider_type"),
		ConfigPreview:  preview,
		Enabled:        r.GetBool("enabled"),
		CanManage:      canManage,
		LastTestStatus: r.GetString("last_test_status"),
		LastTestError:  r.GetString("last_test_error"),
		LastTestedAt:   r.GetString("last_tested_at"),
		Created:        r.GetDateTime("created").String(),
		Updated:        r.GetDateTime("updated").String(),
	}
}

func recordToRuleDTO(r *core.Record, meta map[string]connectionMeta) NotifyRuleDTO {
	var (
		events      []string
		eventFilter map[string]string
		dataCtx     *NotifyDataContext
		cond        *NotifyCondition
		tpl         NotifyTemplate
	)
	_ = r.UnmarshalJSONField("events", &events)
	_ = r.UnmarshalJSONField("event_filter", &eventFilter)
	_ = r.UnmarshalJSONField("data_context", &dataCtx)
	_ = r.UnmarshalJSONField("condition", &cond)
	_ = r.UnmarshalJSONField("template", &tpl)

	connID := r.GetString("connection_id")
	var connName, providerType string
	if meta != nil {
		if m, ok := meta[connID]; ok {
			connName = m.name
			providerType = m.providerType
		}
	}

	return NotifyRuleDTO{
		ID:             r.Id,
		ToolID:         r.GetString("tool_id"),
		ToolSlug:       r.GetString("tool_slug"),
		WorkspaceID:    r.GetString("workspace_id"),
		ConnectionID:   connID,
		ConnectionName: connName,
		ProviderType:   providerType,
		Name:           r.GetString("name"),
		Description:    r.GetString("description"),
		Enabled:        r.GetBool("enabled"),
		TriggerType:    r.GetString("trigger_type"),
		CronExpr:       r.GetString("cron_expr"),
		Timezone:       r.GetString("timezone"),
		Events:         events,
		EventFilter:    eventFilter,
		DataContext:    dataCtx,
		Condition:      cond,
		Template:       tpl,
		CreatedBy:      r.GetString("created_by"),
		LastRunAt:      r.GetString("last_run_at"),
		NextRunAt:      r.GetString("next_run_at"),
		LastStatus:     r.GetString("last_status"),
		LastError:      r.GetString("last_error"),
		Created:        r.GetDateTime("created").String(),
		Updated:        r.GetDateTime("updated").String(),
	}
}

func recordToDeliveryDTO(r *core.Record) NotifyDeliveryDTO {
	return NotifyDeliveryDTO{
		ID:              r.Id,
		RuleID:          r.GetString("rule_id"),
		ConnectionID:    r.GetString("connection_id"),
		ToolID:          r.GetString("tool_id"),
		ToolSlug:        r.GetString("tool_slug"),
		DeliveryID:      r.GetString("delivery_id"),
		TriggerSource:   r.GetString("trigger_source"),
		EventName:       r.GetString("event_name"),
		Status:          r.GetString("status"),
		StatusCode:      r.GetInt("status_code"),
		Attempts:        r.GetInt("attempts"),
		DurationMs:      int64(r.GetInt("duration_ms")),
		Error:           r.GetString("error"),
		RenderedTitle:   r.GetString("rendered_title"),
		RenderedExcerpt: r.GetString("rendered_excerpt"),
		ResponseExcerpt: r.GetString("response_excerpt"),
		Created:         r.GetDateTime("created").String(),
	}
}

func normalizeNotifyEvents(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("%w: at least one event is required for event trigger rules", ErrValidation)
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		ev := strings.ToLower(strings.TrimSpace(item))
		if ev == "" {
			continue
		}
		if _, ok := allowedNotifyEvents[ev]; !ok {
			return nil, fmt.Errorf("%w: unsupported notification event %q", ErrValidation, item)
		}
		if _, dup := seen[ev]; dup {
			continue
		}
		seen[ev] = struct{}{}
		out = append(out, ev)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: at least one event is required for event trigger rules", ErrValidation)
	}
	return out, nil
}

func normalizeEventFilter(raw map[string]string) (map[string]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make(map[string]string)
	for k, v := range raw {
		nk := strings.ToLower(strings.TrimSpace(k))
		nv := strings.TrimSpace(v)
		if nv == "" {
			continue
		}
		switch nk {
		case "table_name", "table":
			out["table_name"] = nv
		case "key":
			out["key"] = nv
		default:
			return nil, fmt.Errorf("%w: unsupported event_filter key %q (supported: table_name, key)", ErrValidation, k)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func matchesNotifyEvent(subscribed []string, event string) bool {
	for _, ev := range subscribed {
		if ev == "*" || ev == event {
			return true
		}
	}
	return false
}

func matchesEventFilter(filter map[string]string, data map[string]any) bool {
	if len(filter) == 0 {
		return true
	}
	if wantTable := strings.TrimSpace(filter["table_name"]); wantTable != "" {
		gotTable := strings.TrimSpace(formatScalarOrJSON(data["table"]))
		if gotTable == "" {
			gotTable = strings.TrimSpace(formatScalarOrJSON(data["table_name"]))
		}
		if gotTable != wantTable {
			return false
		}
	}
	if wantKey := strings.TrimSpace(filter["key"]); wantKey != "" {
		gotKey := strings.TrimSpace(formatScalarOrJSON(data["key"]))
		if gotKey != wantKey {
			return false
		}
	}
	return true
}

func actorDisplayName(actor *auth.Actor) string {
	if actor == nil {
		return ""
	}
	if s := strings.TrimSpace(actor.Name); s != "" {
		return s
	}
	if s := strings.TrimSpace(actor.Email); s != "" {
		return s
	}
	return actor.ID
}

func actorLabel(actor *auth.Actor) string {
	if actor == nil {
		return "anonymous"
	}
	if actor.Email != "" {
		return actor.Email
	}
	return actor.ID
}

func randomDeliveryID() string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("ntf_%d", time.Now().UnixNano())
	}
	return "ntf_" + hex.EncodeToString(buf)
}

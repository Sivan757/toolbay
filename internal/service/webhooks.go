package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/schema"
)

const (
	MaxWebhooksPerTool          = 5
	MaxDeliveriesPerTool        = 50
	webhookQueueCapacity        = 256
	webhookWorkerCount          = 4
	webhookDeliveryTimeout      = 8 * time.Second
	maxWebhookExcerptBytes      = 1024
	maxWebhookResponseReadBytes = 64 * 1024
)

var (
	_, cgnatCIDR, _ = net.ParseCIDR("100.64.0.0/10")
	_, ulaCIDR, _   = net.ParseCIDR("fc00::/7")

	allowedWebhookEvents = map[string]struct{}{
		"row.created":      {},
		"row.updated":      {},
		"row.deleted":      {},
		"kv.updated":       {},
		"action.executed":  {},
		"feedback.created": {},
		"*":                {},
	}
)

// WebhookDTO represents a configured outbound webhook without exposing its plaintext secret.
type WebhookDTO struct {
	ID              string   `json:"id"`
	ToolID          string   `json:"tool_id"`
	ToolSlug        string   `json:"tool_slug"`
	URL             string   `json:"url"`
	SecretPreview   string   `json:"secret_preview"`
	Events          []string `json:"events"`
	Enabled         bool     `json:"enabled"`
	Description     string   `json:"description"`
	CreatedBy       string   `json:"created_by"`
	LastStatus      int      `json:"last_status"`
	LastError       string   `json:"last_error"`
	LastDeliveredAt string   `json:"last_delivered_at"`
	Created         string   `json:"created"`
	Updated         string   `json:"updated"`
}

// WebhookCreatedDTO returns the newly created webhook along with its one-time plaintext signing secret.
type WebhookCreatedDTO struct {
	Webhook WebhookDTO `json:"webhook"`
	Secret  string     `json:"secret"`
}

// WebhookDeliveryDTO records one outbound webhook delivery attempt.
type WebhookDeliveryDTO struct {
	ID              string `json:"id"`
	WebhookID       string `json:"webhook_id"`
	ToolID          string `json:"tool_id"`
	Event           string `json:"event"`
	DeliveryID      string `json:"delivery_id"`
	URL             string `json:"url"`
	StatusCode      int    `json:"status_code"`
	DurationMs      int64  `json:"duration_ms"`
	Success         bool   `json:"success"`
	Error           string `json:"error"`
	RequestExcerpt  string `json:"request_excerpt"`
	ResponseExcerpt string `json:"response_excerpt"`
	Created         string `json:"created"`
}

// CreateWebhookInput specifies parameters for creating a tool webhook.
type CreateWebhookInput struct {
	URL         string   `json:"url"`
	Events      []string `json:"events"`
	Description string   `json:"description"`
	Enabled     *bool    `json:"enabled"`
}

// UpdateWebhookInput specifies partial updates for an existing tool webhook.
type UpdateWebhookInput struct {
	URL         *string   `json:"url"`
	Events      *[]string `json:"events"`
	Description *string   `json:"description"`
	Enabled     *bool     `json:"enabled"`
}

type webhookJob struct {
	webhookID string
	toolID    string
	slug      string
	url       string
	secret    string
	event     string
	data      map[string]any
}

// StartWebhookWorkers launches bounded worker goroutines to deliver queued webhook events.
func (s *Service) StartWebhookWorkers(ctx context.Context) {
	if s == nil {
		return
	}
	s.webhookWorkerMu.Lock()
	if s.webhookWorkerCancel != nil {
		s.webhookWorkerMu.Unlock()
		return
	}
	if s.webhookQueue == nil {
		s.webhookQueue = make(chan webhookJob, webhookQueueCapacity)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	workerCtx, cancel := context.WithCancel(ctx)
	s.webhookWorkerCancel = cancel
	for i := 0; i < webhookWorkerCount; i++ {
		s.webhookWorkerWG.Add(1)
		go func() {
			defer s.webhookWorkerWG.Done()
			for {
				select {
				case <-workerCtx.Done():
					s.drainWebhookQueue()
					return
				case job := <-s.webhookQueue:
					reqCtx, reqCancel := context.WithTimeout(workerCtx, webhookDeliveryTimeout)
					_, _ = s.deliverWebhook(reqCtx, job)
					reqCancel()
				}
			}
		}()
	}
	s.webhookWorkerMu.Unlock()
}

func (s *Service) drainWebhookQueue() {
	for {
		select {
		case job := <-s.webhookQueue:
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_, _ = s.deliverWebhook(ctx, job)
			cancel()
		default:
			return
		}
	}
}

// StopWebhookWorkers signals webhook workers to stop and waits for queued items to drain.
func (s *Service) StopWebhookWorkers() {
	if s == nil {
		return
	}
	s.webhookWorkerMu.Lock()
	cancel := s.webhookWorkerCancel
	s.webhookWorkerCancel = nil
	s.webhookWorkerMu.Unlock()

	if cancel != nil {
		cancel()
	}
	s.webhookWorkerWG.Wait()
}

// ListWebhooks returns configured webhooks (with masked secrets) and recent deliveries for a tool.
func (s *Service) ListWebhooks(slug string) ([]WebhookDTO, []WebhookDeliveryDTO, error) {
	toolRec, err := s.FindToolRecord(slug)
	if err != nil {
		return nil, nil, err
	}
	hookRecs, err := s.app.FindRecordsByFilter(
		schema.ColWebhooks,
		"tool_id = {:tid}",
		"-created",
		50,
		0,
		dbx.Params{"tid": toolRec.Id},
	)
	if err != nil {
		return nil, nil, err
	}
	webhooks := make([]WebhookDTO, 0, len(hookRecs))
	for _, r := range hookRecs {
		webhooks = append(webhooks, recordToWebhookDTO(r))
	}

	delivRecs, err := s.app.FindRecordsByFilter(
		schema.ColWebhookDeliveries,
		"tool_id = {:tid}",
		"-created",
		MaxDeliveriesPerTool,
		0,
		dbx.Params{"tid": toolRec.Id},
	)
	if err != nil {
		return nil, nil, err
	}
	deliveries := make([]WebhookDeliveryDTO, 0, len(delivRecs))
	for _, r := range delivRecs {
		deliveries = append(deliveries, recordToWebhookDeliveryDTO(r))
	}
	return webhooks, deliveries, nil
}

// CreateWebhook registers a new signed outbound webhook for a tool (max 5 per tool).
func (s *Service) CreateWebhook(slug string, in CreateWebhookInput, actor string) (*WebhookCreatedDTO, error) {
	toolRec, err := s.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	normSlug := toolRec.GetString("slug")

	count, err := s.app.CountRecords(schema.ColWebhooks, dbx.HashExp{"tool_id": toolRec.Id})
	if err != nil {
		return nil, err
	}
	if count >= MaxWebhooksPerTool {
		return nil, fmt.Errorf("%w: maximum of %d webhooks allowed per tool", ErrQuotaExceeded, MaxWebhooksPerTool)
	}

	cleanURL, err := validateWebhookURL(in.URL, s.allowPrivateWebhooks)
	if err != nil {
		return nil, err
	}
	events, err := normalizeWebhookEvents(in.Events, true)
	if err != nil {
		return nil, err
	}
	desc := strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(desc) > 500 {
		return nil, fmt.Errorf("%w: webhook description cannot exceed 500 characters", ErrValidation)
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	secret, err := generateWebhookSecret()
	if err != nil {
		return nil, err
	}

	col, err := s.app.FindCollectionByNameOrId(schema.ColWebhooks)
	if err != nil {
		return nil, err
	}
	rec := core.NewRecord(col)
	rec.Set("tool_id", toolRec.Id)
	rec.Set("tool_slug", normSlug)
	rec.Set("url", cleanURL)
	rec.Set("secret", secret)
	rec.Set("events", events)
	rec.Set("enabled", enabled)
	rec.Set("description", desc)
	rec.Set("created_by", strings.TrimSpace(actor))
	rec.Set("last_status", 0)
	rec.Set("last_error", "")
	rec.Set("last_delivered_at", "")
	if err := s.app.Save(rec); err != nil {
		return nil, err
	}

	return &WebhookCreatedDTO{
		Webhook: recordToWebhookDTO(rec),
		Secret:  secret,
	}, nil
}

// UpdateWebhook updates URL, subscribed events, description, or enabled flag on an existing webhook.
func (s *Service) UpdateWebhook(slug, id string, in UpdateWebhookInput) (*WebhookDTO, error) {
	toolRec, err := s.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	rec, err := s.findToolWebhookRecord(toolRec.Id, id)
	if err != nil {
		return nil, err
	}
	if in.URL != nil {
		cleanURL, err := validateWebhookURL(*in.URL, s.allowPrivateWebhooks)
		if err != nil {
			return nil, err
		}
		rec.Set("url", cleanURL)
	}
	if in.Events != nil {
		events, err := normalizeWebhookEvents(*in.Events, false)
		if err != nil {
			return nil, err
		}
		rec.Set("events", events)
	}
	if in.Description != nil {
		desc := strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(desc) > 500 {
			return nil, fmt.Errorf("%w: webhook description cannot exceed 500 characters", ErrValidation)
		}
		rec.Set("description", desc)
	}
	if in.Enabled != nil {
		rec.Set("enabled", *in.Enabled)
	}
	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	dto := recordToWebhookDTO(rec)
	return &dto, nil
}

// DeleteWebhook deletes a webhook scoped to the given tool.
func (s *Service) DeleteWebhook(slug, id string) error {
	toolRec, err := s.FindToolRecord(slug)
	if err != nil {
		return err
	}
	rec, err := s.findToolWebhookRecord(toolRec.Id, id)
	if err != nil {
		return err
	}
	return s.app.Delete(rec)
}

// TestWebhook sends a synchronous webhook.test event to verify connectivity and signature verification.
func (s *Service) TestWebhook(slug, id string) (*WebhookDeliveryDTO, error) {
	toolRec, err := s.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	rec, err := s.findToolWebhookRecord(toolRec.Id, id)
	if err != nil {
		return nil, err
	}
	job := webhookJob{
		webhookID: rec.Id,
		toolID:    toolRec.Id,
		slug:      toolRec.GetString("slug"),
		url:       rec.GetString("url"),
		secret:    rec.GetString("secret"),
		event:     "webhook.test",
		data: map[string]any{
			"message":    "ToolBay webhook test delivery",
			"webhook_id": rec.Id,
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), webhookDeliveryTimeout)
	defer cancel()
	return s.deliverWebhook(ctx, job)
}

// EmitWebhookEventBySlug resolves the tool ID for slug and enqueues matching webhooks asynchronously.
func (s *Service) EmitWebhookEventBySlug(slug, event string, data map[string]any) {
	if s == nil || s.app == nil {
		return
	}
	toolRec, err := s.FindToolRecord(slug)
	if err != nil || toolRec == nil {
		return
	}
	s.EmitWebhookEvent(toolRec.Id, toolRec.GetString("slug"), event, data)
}

// EmitWebhookEvent enqueues matching enabled webhooks and fires any registered event hook (e.g. notification rules) without blocking callers.
func (s *Service) EmitWebhookEvent(toolID, slug, event string, data map[string]any) {
	if s == nil || s.app == nil {
		return
	}
	if strings.TrimSpace(toolID) == "" && strings.TrimSpace(slug) != "" {
		if toolRec, err := s.FindToolRecord(slug); err == nil && toolRec != nil {
			toolID = toolRec.Id
			slug = toolRec.GetString("slug")
		}
	}
	if strings.TrimSpace(toolID) == "" {
		return
	}
	// Always dispatch to registered event hooks (e.g., notification rules) even if no legacy tb_webhooks exist.
	s.invokeEventHook(toolID, slug, event, data)
	if s.webhookQueue == nil {
		return
	}
	hooks, err := s.app.FindRecordsByFilter(
		schema.ColWebhooks,
		"tool_id = {:tid} && enabled = true",
		"",
		MaxWebhooksPerTool,
		0,
		dbx.Params{"tid": toolID},
	)
	if err != nil || len(hooks) == 0 {
		return
	}
	for _, h := range hooks {
		var events []string
		_ = h.UnmarshalJSONField("events", &events)
		if !webhookMatchesEvent(events, event) {
			continue
		}
		job := webhookJob{
			webhookID: h.Id,
			toolID:    toolID,
			slug:      slug,
			url:       h.GetString("url"),
			secret:    h.GetString("secret"),
			event:     event,
			data:      data,
		}
		select {
		case s.webhookQueue <- job:
		default:
			slog.Warn("toolbay webhook queue full, dropping event", "tool", slug, "event", event, "webhook_id", h.Id)
		}
	}
}

func (s *Service) findToolWebhookRecord(toolID, webhookID string) (*core.Record, error) {
	return s.app.FindFirstRecordByFilter(
		schema.ColWebhooks,
		"id = {:id} && tool_id = {:tid}",
		dbx.Params{"id": strings.TrimSpace(webhookID), "tid": toolID},
	)
}

func (s *Service) deleteWebhooksByToolID(toolID string) {
	if s == nil || s.app == nil || strings.TrimSpace(toolID) == "" {
		return
	}
	for _, col := range []string{schema.ColWebhooks, schema.ColWebhookDeliveries} {
		if rows, err := s.app.FindRecordsByFilter(col, "tool_id = {:tid}", "", 500, 0, dbx.Params{"tid": toolID}); err == nil {
			for _, r := range rows {
				_ = s.app.Delete(r)
			}
		}
	}
}

func (s *Service) deliverWebhook(ctx context.Context, job webhookJob) (*WebhookDeliveryDTO, error) {
	deliveryID := randomWebhookDeliveryID()
	now := time.Now().UTC()
	tsUnix := now.Unix()
	tsRFC3339 := now.Format(time.RFC3339)

	payload := map[string]any{
		"id":        deliveryID,
		"event":     job.event,
		"tool":      job.slug,
		"timestamp": tsRFC3339,
		"data":      job.data,
	}
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	reqExcerpt := truncateString(string(rawBody), maxWebhookExcerptBytes)
	sig := SignWebhookPayload(job.secret, tsUnix, rawBody)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, job.url, bytes.NewReader(rawBody))
	var statusCode int
	var respExcerpt string
	var errMsg string
	var success bool

	started := time.Now()
	if err != nil {
		errMsg = err.Error()
	} else {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "ToolBay-Webhook/1.0")
		req.Header.Set("X-ToolBay-Signature", sig)
		req.Header.Set("X-ToolBay-Event", job.event)
		req.Header.Set("X-ToolBay-Tool", job.slug)
		req.Header.Set("X-ToolBay-Delivery", deliveryID)
		req.Header.Set("X-ToolBay-Timestamp", fmt.Sprintf("%d", tsUnix))

		client := s.newWebhookHTTPClient()
		resp, doErr := client.Do(req)
		if doErr != nil {
			errMsg = doErr.Error()
		} else {
			statusCode = resp.StatusCode
			respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, maxWebhookResponseReadBytes))
			_ = resp.Body.Close()
			respExcerpt = truncateString(string(respBytes), maxWebhookExcerptBytes)
			if readErr != nil {
				errMsg = readErr.Error()
			} else if statusCode >= 300 && statusCode < 400 {
				errMsg = fmt.Sprintf("redirects are not allowed (HTTP %d)", statusCode)
			} else if statusCode >= 200 && statusCode < 300 {
				success = true
			} else {
				errMsg = fmt.Sprintf("unexpected HTTP status %d", statusCode)
			}
		}
	}
	durationMs := time.Since(started).Milliseconds()
	errMsg = truncateString(errMsg, 1000)

	dto := &WebhookDeliveryDTO{
		WebhookID:       job.webhookID,
		ToolID:          job.toolID,
		Event:           job.event,
		DeliveryID:      deliveryID,
		URL:             job.url,
		StatusCode:      statusCode,
		DurationMs:      durationMs,
		Success:         success,
		Error:           errMsg,
		RequestExcerpt:  reqExcerpt,
		ResponseExcerpt: respExcerpt,
		Created:         tsRFC3339,
	}

	if s.app != nil {
		if delivCol, colErr := s.app.FindCollectionByNameOrId(schema.ColWebhookDeliveries); colErr == nil {
			rec := core.NewRecord(delivCol)
			rec.Set("webhook_id", job.webhookID)
			rec.Set("tool_id", job.toolID)
			rec.Set("event", job.event)
			rec.Set("delivery_id", deliveryID)
			rec.Set("url", job.url)
			rec.Set("status_code", statusCode)
			rec.Set("duration_ms", durationMs)
			rec.Set("success", success)
			rec.Set("error", errMsg)
			rec.Set("request_excerpt", reqExcerpt)
			rec.Set("response_excerpt", respExcerpt)
			if saveErr := s.app.Save(rec); saveErr == nil {
				dto.ID = rec.Id
				dto.Created = rec.GetDateTime("created").String()
			}
			s.pruneWebhookDeliveries(job.toolID)
		}

		if hookRec, fErr := s.app.FindRecordById(schema.ColWebhooks, job.webhookID); fErr == nil && hookRec != nil {
			hookRec.Set("last_status", statusCode)
			hookRec.Set("last_error", errMsg)
			hookRec.Set("last_delivered_at", tsRFC3339)
			_ = s.app.Save(hookRec)
		}
	}

	return dto, nil
}

func (s *Service) pruneWebhookDeliveries(toolID string) {
	excess, err := s.app.FindRecordsByFilter(
		schema.ColWebhookDeliveries,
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

func (s *Service) newWebhookHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		Proxy:                 nil,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	if s.allowPrivateWebhooks {
		transport.DialContext = dialer.DialContext
	} else {
		transport.DialContext = ssrfSafeWebhookDialContext(dialer)
	}
	return &http.Client{
		Timeout:   webhookDeliveryTimeout,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func ssrfSafeWebhookDialContext(dialer *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid target address %q: %w", addr, err)
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("no IP addresses resolved for %q", host)
		}
		for _, ip := range ips {
			if isBlockedWebhookIP(ip.IP) {
				return nil, fmt.Errorf("webhook blocked private or non-routable target IP: %s", ip.IP.String())
			}
		}
		var lastErr error
		for _, ip := range ips {
			conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
}

func isBlockedWebhookIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
	}
	if ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified() {
		return true
	}
	if cgnatCIDR != nil && cgnatCIDR.Contains(ip) {
		return true
	}
	if ulaCIDR != nil && ulaCIDR.Contains(ip) {
		return true
	}
	return false
}

func validateWebhookURL(rawURL string, allowPrivate bool) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", fmt.Errorf("%w: webhook url is required", ErrValidation)
	}
	if len(trimmed) > 1000 {
		return "", fmt.Errorf("%w: webhook url exceeds 1000 characters", ErrValidation)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: invalid webhook url: %v", ErrValidation, err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", fmt.Errorf("%w: webhook url must use https:// or http://", ErrValidation)
	}
	if u.User != nil {
		return "", fmt.Errorf("%w: webhook url must not contain embedded credentials", ErrValidation)
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return "", fmt.Errorf("%w: webhook url must include a valid host", ErrValidation)
	}
	if !allowPrivate {
		lowerHost := strings.ToLower(host)
		if lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost") || strings.HasSuffix(lowerHost, ".local") || strings.HasSuffix(lowerHost, ".internal") {
			return "", fmt.Errorf("%w: webhook url cannot target private or local host %q", ErrValidation, host)
		}
		if ip := net.ParseIP(host); ip != nil && isBlockedWebhookIP(ip) {
			return "", fmt.Errorf("%w: webhook url cannot target private or non-routable IP %s", ErrValidation, ip.String())
		}
	}
	return u.String(), nil
}

func normalizeWebhookEvents(rawEvents []string, defaultAll bool) ([]string, error) {
	if len(rawEvents) == 0 {
		if defaultAll {
			return []string{"*"}, nil
		}
		return nil, fmt.Errorf("%w: at least one webhook event is required", ErrValidation)
	}
	out := make([]string, 0, len(rawEvents))
	seen := make(map[string]struct{}, len(rawEvents))
	for _, raw := range rawEvents {
		ev := strings.ToLower(strings.TrimSpace(raw))
		if ev == "" {
			continue
		}
		if _, ok := allowedWebhookEvents[ev]; !ok {
			return nil, fmt.Errorf("%w: unsupported webhook event %q", ErrValidation, raw)
		}
		if _, dup := seen[ev]; dup {
			continue
		}
		seen[ev] = struct{}{}
		out = append(out, ev)
	}
	if len(out) == 0 {
		if defaultAll {
			return []string{"*"}, nil
		}
		return nil, fmt.Errorf("%w: at least one webhook event is required", ErrValidation)
	}
	return out, nil
}

func webhookMatchesEvent(subscribed []string, event string) bool {
	for _, ev := range subscribed {
		if ev == "*" || ev == event {
			return true
		}
	}
	return false
}

// SignWebhookPayload computes the X-ToolBay-Signature header value ("sha256=<hex>").
func SignWebhookPayload(secret string, tsUnix int64, rawBody []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fmt.Sprintf("%d.", tsUnix)))
	mac.Write(rawBody)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func generateWebhookSecret() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "whsec_" + hex.EncodeToString(buf), nil
}

func randomWebhookDeliveryID() string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("whd_%d", time.Now().UnixNano())
	}
	return "whd_" + hex.EncodeToString(buf)
}

func maskWebhookSecret(secret string) string {
	trimmed := strings.TrimSpace(secret)
	if len(trimmed) <= 10 {
		return "whsec_••••"
	}
	return "whsec_••••" + trimmed[len(trimmed)-4:]
}

func truncateString(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	cut := s[:maxBytes]
	for !utf8.ValidString(cut) && len(cut) > 0 {
		cut = cut[:len(cut)-1]
	}
	return cut
}

func recordToWebhookDTO(r *core.Record) WebhookDTO {
	var events []string
	_ = r.UnmarshalJSONField("events", &events)
	if events == nil {
		events = []string{}
	}
	return WebhookDTO{
		ID:              r.Id,
		ToolID:          r.GetString("tool_id"),
		ToolSlug:        r.GetString("tool_slug"),
		URL:             r.GetString("url"),
		SecretPreview:   maskWebhookSecret(r.GetString("secret")),
		Events:          events,
		Enabled:         r.GetBool("enabled"),
		Description:     r.GetString("description"),
		CreatedBy:       r.GetString("created_by"),
		LastStatus:      r.GetInt("last_status"),
		LastError:       r.GetString("last_error"),
		LastDeliveredAt: r.GetString("last_delivered_at"),
		Created:         r.GetDateTime("created").String(),
		Updated:         r.GetDateTime("updated").String(),
	}
}

func recordToWebhookDeliveryDTO(r *core.Record) WebhookDeliveryDTO {
	return WebhookDeliveryDTO{
		ID:              r.Id,
		WebhookID:       r.GetString("webhook_id"),
		ToolID:          r.GetString("tool_id"),
		Event:           r.GetString("event"),
		DeliveryID:      r.GetString("delivery_id"),
		URL:             r.GetString("url"),
		StatusCode:      r.GetInt("status_code"),
		DurationMs:      int64(r.GetInt("duration_ms")),
		Success:         r.GetBool("success"),
		Error:           r.GetString("error"),
		RequestExcerpt:  r.GetString("request_excerpt"),
		ResponseExcerpt: r.GetString("response_excerpt"),
		Created:         r.GetDateTime("created").String(),
	}
}

// Verify errors imported cleanly without unused warning if errors package needed.
var _ = errors.New

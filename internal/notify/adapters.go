package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Sivan757/toolbay/internal/secretbox"
)

const (
	ProviderTypeFeishuWebhook  = "feishu_webhook"
	ProviderTypeGenericWebhook = "generic_webhook"
	ProviderTypeFeishuAppBot   = "feishu_app_bot"

	PayloadModeRendered = "rendered"
	PayloadModeRawEvent = "raw_event"

	maxNotifyResponseReadBytes = 64 * 1024
	maxNotifyResponseExcerpt   = 2048
	maxCustomHeaders           = 10
)

var forbiddenCustomHeaderKeys = map[string]struct{}{
	"host":                {},
	"content-length":      {},
	"content-type":        {},
	"transfer-encoding":   {},
	"connection":          {},
	"x-toolbay-signature": {},
	"x-toolbay-event":     {},
	"x-toolbay-tool":      {},
	"x-toolbay-delivery":  {},
	"x-toolbay-timestamp": {},
	"x-toolbay-trigger":   {},
}

// RenderedMessage holds the post-template notification payload handed to a ChannelAdapter.
type RenderedMessage struct {
	DeliveryID    string
	RuleID        string
	ToolID        string
	ToolSlug      string
	ToolName      string
	TriggerSource string
	EventName     string
	Format        string
	Title         string
	Body          string
	LinkURL       string
	LinkText      string
	MentionAll    bool
	Timestamp     time.Time
	Context       map[string]any
	EventData     map[string]any
}

// SendResult captures the outcome of a single outbound delivery attempt.
type SendResult struct {
	Success         bool
	Retryable       bool
	StatusCode      int
	Error           string
	ResponseExcerpt string
}

// ChannelAdapter encapsulates validation, credential masking, and outbound delivery for one provider_type.
type ChannelAdapter interface {
	Type() string
	ValidateAndNormalize(rawConfig map[string]any, existingConfig map[string]any, allowPrivate bool) (normalized map[string]any, preview map[string]any, err error)
	Send(ctx context.Context, client *http.Client, config map[string]any, msg RenderedMessage) SendResult
}

var defaultAdapters = map[string]ChannelAdapter{
	ProviderTypeFeishuWebhook:  &FeishuWebhookAdapter{},
	ProviderTypeGenericWebhook: &GenericWebhookAdapter{},
	ProviderTypeFeishuAppBot:   &FeishuAppBotAdapter{},
	ProviderTypeUpstreamMCP:    &UpstreamMCPAdapter{},
	ProviderTypeLLMProvider:    &LLMProviderAdapter{},
	ProviderTypeExternalHTTP:   &ExternalHTTPAdapter{},
}

// GetAdapter resolves the ChannelAdapter registered for providerType.
func GetAdapter(providerType string) (ChannelAdapter, error) {
	norm := strings.ToLower(strings.TrimSpace(providerType))
	adapter, ok := defaultAdapters[norm]
	if !ok {
		return nil, fmt.Errorf("%w: unsupported provider_type %q", ErrValidation, providerType)
	}
	return adapter, nil
}

// FeishuWebhookAdapter delivers messages to Feishu / Lark custom group bot v2 webhooks.
type FeishuWebhookAdapter struct{}

func (a *FeishuWebhookAdapter) Type() string {
	return ProviderTypeFeishuWebhook
}

func (a *FeishuWebhookAdapter) ValidateAndNormalize(
	rawConfig map[string]any,
	existingConfig map[string]any,
	allowPrivate bool,
) (map[string]any, map[string]any, error) {
	webhookURL := stringFromMap(rawConfig, "webhook_url")
	if webhookURL == "" {
		webhookURL = stringFromMap(rawConfig, "url")
	}
	if webhookURL == "" && existingConfig != nil {
		webhookURL = stringFromMap(existingConfig, "webhook_url")
	}
	cleanURL, err := ValidateFeishuWebhookURL(webhookURL, allowPrivate)
	if err != nil {
		return nil, nil, err
	}

	signSecret := stringFromMap(rawConfig, "sign_secret")
	if signSecret == "" {
		signSecret = stringFromMap(rawConfig, "secret")
	}
	clearSecret := boolFromMap(rawConfig, "clear_sign_secret")
	if signSecret == "" && !clearSecret && existingConfig != nil {
		signSecret = stringFromMap(existingConfig, "sign_secret")
	}
	if len(signSecret) > 256 {
		return nil, nil, fmt.Errorf("%w: feishu sign_secret exceeds 256 characters", ErrValidation)
	}

	normalized := map[string]any{
		"webhook_url": cleanURL,
	}
	if signSecret != "" {
		normalized["sign_secret"] = signSecret
	}
	preview := map[string]any{
		"url_masked":      secretbox.MaskFeishuWebhookURL(cleanURL),
		"has_sign_secret": signSecret != "",
	}
	return normalized, preview, nil
}

// GenFeishuSign computes the Feishu custom bot v2 signature:
// Base64(HMAC-SHA256(key="{timestamp}\n{secret}", msg="")).
func GenFeishuSign(secret string, timestamp int64) string {
	stringToSign := fmt.Sprintf("%d\n%s", timestamp, secret)
	mac := hmac.New(sha256.New, []byte(stringToSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// BuildFeishuPayload constructs the Feishu Bot v2 JSON request payload for text, markdown (post), or card (interactive).
func BuildFeishuPayload(msg RenderedMessage, signSecret string) map[string]any {
	ts := msg.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}

	format := strings.ToLower(strings.TrimSpace(msg.Format))
	if format == "" {
		format = "card"
	}

	title := strings.TrimSpace(msg.Title)
	body := strings.TrimSpace(msg.Body)
	linkURL := strings.TrimSpace(msg.LinkURL)
	linkText := strings.TrimSpace(msg.LinkText)
	if linkText == "" && linkURL != "" {
		linkText = "立即打开"
	}

	var payload map[string]any
	switch format {
	case "text":
		var sb strings.Builder
		if msg.MentionAll {
			sb.WriteString(`<at user_id="all">所有人</at> `)
		}
		if title != "" {
			sb.WriteString(title)
			if body != "" {
				sb.WriteString("\n")
			}
		}
		if body != "" {
			sb.WriteString(body)
		}
		if linkURL != "" {
			if sb.Len() > 0 {
				sb.WriteString("\n")
			}
			if linkText != "" && linkText != linkURL {
				sb.WriteString(linkText)
				sb.WriteString(": ")
			}
			sb.WriteString(linkURL)
		}
		payload = map[string]any{
			"msg_type": "text",
			"content": map[string]any{
				"text": sb.String(),
			},
		}

	case "markdown":
		rows := make([][]map[string]any, 0, 4)
		if msg.MentionAll {
			rows = append(rows, []map[string]any{
				{"tag": "at", "user_id": "all", "user_name": "所有人"},
			})
		}
		if body != "" {
			for _, line := range strings.Split(body, "\n") {
				rows = append(rows, []map[string]any{
					{"tag": "text", "text": line},
				})
			}
		}
		if linkURL != "" {
			rows = append(rows, []map[string]any{
				{"tag": "a", "text": linkText, "href": linkURL},
			})
		}
		if len(rows) == 0 {
			rows = append(rows, []map[string]any{
				{"tag": "text", "text": title},
			})
		}
		postTitle := title
		if postTitle == "" {
			postTitle = msg.ToolName
		}
		if postTitle == "" {
			postTitle = "ToolBay 通知"
		}
		payload = map[string]any{
			"msg_type": "post",
			"content": map[string]any{
				"post": map[string]any{
					"zh_cn": map[string]any{
						"title":   postTitle,
						"content": rows,
					},
				},
			},
		}

	default: // "card" (Feishu interactive card)
		cardTitle := title
		if cardTitle == "" {
			cardTitle = msg.ToolName
		}
		if cardTitle == "" {
			cardTitle = "ToolBay 通知"
		}
		mdBody := body
		if msg.MentionAll {
			if mdBody != "" {
				mdBody = "<at id=all></at>\n" + mdBody
			} else {
				mdBody = "<at id=all></at>"
			}
		}
		elements := []map[string]any{
			{
				"tag": "div",
				"text": map[string]any{
					"tag":     "lark_md",
					"content": mdBody,
				},
			},
		}
		if linkURL != "" {
			elements = append(elements, map[string]any{
				"tag": "action",
				"actions": []map[string]any{
					{
						"tag": "button",
						"text": map[string]any{
							"tag":     "plain_text",
							"content": linkText,
						},
						"url":  linkURL,
						"type": "primary",
					},
				},
			})
		}
		payload = map[string]any{
			"msg_type": "interactive",
			"card": map[string]any{
				"config": map[string]any{
					"wide_screen_mode": true,
					"enable_forward":   true,
				},
				"header": map[string]any{
					"template": "blue",
					"title": map[string]any{
						"tag":     "plain_text",
						"content": cardTitle,
					},
				},
				"elements": elements,
			},
		}
	}

	if secret := strings.TrimSpace(signSecret); secret != "" {
		tsUnix := ts.Unix()
		payload["timestamp"] = strconv.FormatInt(tsUnix, 10)
		payload["sign"] = GenFeishuSign(secret, tsUnix)
	}
	return payload
}

func (a *FeishuWebhookAdapter) Send(ctx context.Context, client *http.Client, config map[string]any, msg RenderedMessage) SendResult {
	webhookURL := stringFromMap(config, "webhook_url")
	signSecret := stringFromMap(config, "sign_secret")
	if webhookURL == "" {
		return SendResult{Success: false, Retryable: false, Error: "missing feishu webhook_url"}
	}

	payload := BuildFeishuPayload(msg, signSecret)
	rawBody, err := marshalJSONNoEscape(payload)
	if err != nil {
		return SendResult{Success: false, Retryable: false, Error: fmt.Sprintf("marshal feishu payload: %v", err)}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(rawBody))
	if err != nil {
		return SendResult{Success: false, Retryable: false, Error: err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "ToolBay-Notify/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return SendResult{Success: false, Retryable: true, Error: err.Error()}
	}
	defer resp.Body.Close()

	respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, maxNotifyResponseReadBytes))
	excerpt := truncateUTF8(string(respBytes), maxNotifyResponseExcerpt)
	statusCode := resp.StatusCode

	if readErr != nil {
		return SendResult{
			Success:         false,
			Retryable:       true,
			StatusCode:      statusCode,
			Error:           readErr.Error(),
			ResponseExcerpt: excerpt,
		}
	}
	if statusCode >= 300 && statusCode < 400 {
		return SendResult{
			Success:         false,
			Retryable:       false,
			StatusCode:      statusCode,
			Error:           fmt.Sprintf("redirects are not allowed (HTTP %d)", statusCode),
			ResponseExcerpt: excerpt,
		}
	}
	if statusCode >= 500 {
		return SendResult{
			Success:         false,
			Retryable:       true,
			StatusCode:      statusCode,
			Error:           fmt.Sprintf("feishu returned HTTP %d", statusCode),
			ResponseExcerpt: excerpt,
		}
	}
	if statusCode < 200 || statusCode >= 300 {
		return SendResult{
			Success:         false,
			Retryable:       false,
			StatusCode:      statusCode,
			Error:           fmt.Sprintf("feishu returned HTTP %d", statusCode),
			ResponseExcerpt: excerpt,
		}
	}

	var parsed struct {
		Code          *int   `json:"code"`
		Msg           string `json:"msg"`
		StatusCode    *int   `json:"StatusCode"`
		StatusMessage string `json:"StatusMessage"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return SendResult{
			Success:         false,
			Retryable:       false,
			StatusCode:      statusCode,
			Error:           fmt.Sprintf("invalid feishu JSON response: %v", err),
			ResponseExcerpt: excerpt,
		}
	}
	if parsed.Code != nil {
		if *parsed.Code != 0 {
			return SendResult{
				Success:         false,
				Retryable:       false,
				StatusCode:      statusCode,
				Error:           fmt.Sprintf("feishu error code %d: %s", *parsed.Code, strings.TrimSpace(parsed.Msg)),
				ResponseExcerpt: excerpt,
			}
		}
		return SendResult{Success: true, StatusCode: statusCode, ResponseExcerpt: excerpt}
	}
	if parsed.StatusCode != nil {
		if *parsed.StatusCode != 0 {
			return SendResult{
				Success:         false,
				Retryable:       false,
				StatusCode:      statusCode,
				Error:           fmt.Sprintf("feishu status %d: %s", *parsed.StatusCode, strings.TrimSpace(parsed.StatusMessage)),
				ResponseExcerpt: excerpt,
			}
		}
		return SendResult{Success: true, StatusCode: statusCode, ResponseExcerpt: excerpt}
	}

	return SendResult{
		Success:         false,
		Retryable:       false,
		StatusCode:      statusCode,
		Error:           "feishu response missing code/StatusCode",
		ResponseExcerpt: excerpt,
	}
}

// GenericWebhookAdapter delivers signed JSON notifications to arbitrary HTTP(S) endpoints.
type GenericWebhookAdapter struct{}

func (a *GenericWebhookAdapter) Type() string {
	return ProviderTypeGenericWebhook
}

func (a *GenericWebhookAdapter) ValidateAndNormalize(
	rawConfig map[string]any,
	existingConfig map[string]any,
	allowPrivate bool,
) (map[string]any, map[string]any, error) {
	targetURL := stringFromMap(rawConfig, "url")
	if targetURL == "" {
		targetURL = stringFromMap(rawConfig, "webhook_url")
	}
	if targetURL == "" && existingConfig != nil {
		targetURL = stringFromMap(existingConfig, "url")
	}
	cleanURL, err := ValidateOutboundURL(targetURL, allowPrivate)
	if err != nil {
		return nil, nil, err
	}

	secret := stringFromMap(rawConfig, "hmac_secret")
	if secret == "" {
		secret = stringFromMap(rawConfig, "secret")
	}
	clearSecret := boolFromMap(rawConfig, "clear_hmac_secret") || boolFromMap(rawConfig, "clear_secret")
	if secret == "" && !clearSecret && existingConfig != nil {
		secret = stringFromMap(existingConfig, "hmac_secret")
		if secret == "" {
			secret = stringFromMap(existingConfig, "secret")
		}
	}
	if len(secret) > 256 {
		return nil, nil, fmt.Errorf("%w: webhook secret exceeds 256 characters", ErrValidation)
	}

	payloadMode := strings.ToLower(stringFromMap(rawConfig, "payload_mode"))
	if payloadMode == "" && existingConfig != nil {
		payloadMode = strings.ToLower(stringFromMap(existingConfig, "payload_mode"))
	}
	if payloadMode == "" {
		payloadMode = PayloadModeRendered
	}
	switch payloadMode {
	case PayloadModeRendered, PayloadModeRawEvent:
	default:
		return nil, nil, fmt.Errorf("%w: payload_mode must be rendered or raw_event", ErrValidation)
	}

	var headers map[string]string
	if rawHeaders, exists := rawConfig["custom_headers"]; exists {
		parsed, hErr := parseCustomHeaders(rawHeaders)
		if hErr != nil {
			return nil, nil, hErr
		}
		headers = parsed
	} else if existingConfig != nil {
		if existingHeaders, ok := existingConfig["custom_headers"]; ok {
			if parsed, hErr := parseCustomHeaders(existingHeaders); hErr == nil {
				headers = parsed
			}
		}
	}

	headerKeys := make([]string, 0, len(headers))
	for k := range headers {
		headerKeys = append(headerKeys, k)
	}
	sort.Strings(headerKeys)

	normalized := map[string]any{
		"url":          cleanURL,
		"payload_mode": payloadMode,
	}
	if secret != "" {
		normalized["hmac_secret"] = secret
		normalized["secret"] = secret
	}
	if len(headers) > 0 {
		normalized["custom_headers"] = headers
	}

	preview := map[string]any{
		"url_masked":      secretbox.MaskURL(cleanURL),
		"has_secret":      secret != "",
		"has_hmac_secret": secret != "",
		"payload_mode":    payloadMode,
		"header_keys":     headerKeys,
	}
	return normalized, preview, nil
}

// SignGenericPayload matches internal/service.SignWebhookPayload ("sha256=<hex>").
func SignGenericPayload(secret string, tsUnix int64, rawBody []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fmt.Sprintf("%d.", tsUnix)))
	mac.Write(rawBody)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func (a *GenericWebhookAdapter) Send(ctx context.Context, client *http.Client, config map[string]any, msg RenderedMessage) SendResult {
	targetURL := stringFromMap(config, "url")
	secret := stringFromMap(config, "hmac_secret")
	if secret == "" {
		secret = stringFromMap(config, "secret")
	}
	payloadMode := strings.ToLower(stringFromMap(config, "payload_mode"))
	if payloadMode == "" {
		payloadMode = PayloadModeRendered
	}
	if targetURL == "" {
		return SendResult{Success: false, Retryable: false, Error: "missing generic webhook url"}
	}

	ts := msg.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	tsUnix := ts.Unix()
	eventName := strings.TrimSpace(msg.EventName)
	if eventName == "" {
		eventName = strings.TrimSpace(msg.TriggerSource)
	}

	var payload map[string]any
	if payloadMode == PayloadModeRawEvent {
		eventData := msg.EventData
		if eventData == nil {
			if ev, ok := msg.Context["event"].(map[string]any); ok && ev != nil {
				eventData = ev
			} else {
				eventData = map[string]any{}
			}
		}
		payload = map[string]any{
			"id":        msg.DeliveryID,
			"event":     eventName,
			"tool":      msg.ToolSlug,
			"timestamp": ts.UTC().Format(time.RFC3339),
			"data":      eventData,
		}
	} else {
		payload = map[string]any{
			"delivery_id":    msg.DeliveryID,
			"rule_id":        msg.RuleID,
			"tool":           msg.ToolSlug,
			"trigger_source": msg.TriggerSource,
			"title":          msg.Title,
			"body":           msg.Body,
			"link_url":       msg.LinkURL,
			"timestamp":      ts.UTC().Format(time.RFC3339),
			"context":        msg.Context,
		}
	}
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return SendResult{Success: false, Retryable: false, Error: fmt.Sprintf("marshal webhook payload: %v", err)}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(rawBody))
	if err != nil {
		return SendResult{Success: false, Retryable: false, Error: err.Error()}
	}

	if rawHeaders, ok := config["custom_headers"]; ok {
		if headers, hErr := parseCustomHeaders(rawHeaders); hErr == nil {
			for k, v := range headers {
				req.Header.Set(k, v)
			}
		}
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "ToolBay-Notify/1.0")
	req.Header.Set("X-ToolBay-Delivery", msg.DeliveryID)
	req.Header.Set("X-ToolBay-Timestamp", strconv.FormatInt(tsUnix, 10))
	req.Header.Set("X-ToolBay-Trigger", msg.TriggerSource)
	if eventName != "" {
		req.Header.Set("X-ToolBay-Event", eventName)
	}
	if msg.ToolSlug != "" {
		req.Header.Set("X-ToolBay-Tool", msg.ToolSlug)
	}
	if secret != "" {
		req.Header.Set("X-ToolBay-Signature", SignGenericPayload(secret, tsUnix, rawBody))
	}

	resp, err := client.Do(req)
	if err != nil {
		return SendResult{Success: false, Retryable: true, Error: err.Error()}
	}
	defer resp.Body.Close()

	respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, maxNotifyResponseReadBytes))
	excerpt := truncateUTF8(string(respBytes), maxNotifyResponseExcerpt)
	statusCode := resp.StatusCode

	if readErr != nil {
		return SendResult{
			Success:         false,
			Retryable:       true,
			StatusCode:      statusCode,
			Error:           readErr.Error(),
			ResponseExcerpt: excerpt,
		}
	}
	if statusCode >= 300 && statusCode < 400 {
		return SendResult{
			Success:         false,
			Retryable:       false,
			StatusCode:      statusCode,
			Error:           fmt.Sprintf("redirects are not allowed (HTTP %d)", statusCode),
			ResponseExcerpt: excerpt,
		}
	}
	if statusCode >= 200 && statusCode < 300 {
		return SendResult{Success: true, StatusCode: statusCode, ResponseExcerpt: excerpt}
	}
	if statusCode >= 500 {
		return SendResult{
			Success:         false,
			Retryable:       true,
			StatusCode:      statusCode,
			Error:           fmt.Sprintf("unexpected HTTP status %d", statusCode),
			ResponseExcerpt: excerpt,
		}
	}
	return SendResult{
		Success:         false,
		Retryable:       false,
		StatusCode:      statusCode,
		Error:           fmt.Sprintf("unexpected HTTP status %d", statusCode),
		ResponseExcerpt: excerpt,
	}
}

// FeishuAppBotAdapter is reserved as the P1 extension point for Feishu self-built app bots.
type FeishuAppBotAdapter struct{}

func (a *FeishuAppBotAdapter) Type() string {
	return ProviderTypeFeishuAppBot
}

func (a *FeishuAppBotAdapter) ValidateAndNormalize(
	_ map[string]any,
	_ map[string]any,
	_ bool,
) (map[string]any, map[string]any, error) {
	return nil, nil, fmt.Errorf("%w: feishu_app_bot is reserved for a future release and not yet enabled", ErrNotImplemented)
}

func (a *FeishuAppBotAdapter) Send(_ context.Context, _ *http.Client, _ map[string]any, _ RenderedMessage) SendResult {
	return SendResult{
		Success:    false,
		Retryable:  false,
		StatusCode: http.StatusNotImplemented,
		Error:      "feishu_app_bot is not yet enabled",
	}
}

func parseCustomHeaders(raw any) (map[string]string, error) {
	if raw == nil {
		return nil, nil
	}
	out := make(map[string]string)
	switch typed := raw.(type) {
	case map[string]string:
		for k, v := range typed {
			if err := putCustomHeader(out, k, v); err != nil {
				return nil, err
			}
		}
	case map[string]any:
		for k, v := range typed {
			sv, ok := v.(string)
			if !ok {
				return nil, fmt.Errorf("%w: custom header %q value must be a string", ErrValidation, k)
			}
			if err := putCustomHeader(out, k, sv); err != nil {
				return nil, err
			}
		}
	default:
		return nil, fmt.Errorf("%w: custom_headers must be an object of string key-value pairs", ErrValidation)
	}
	if len(out) > maxCustomHeaders {
		return nil, fmt.Errorf("%w: custom_headers cannot exceed %d entries", ErrValidation, maxCustomHeaders)
	}
	return out, nil
}

func putCustomHeader(dst map[string]string, rawKey, rawVal string) error {
	key := strings.TrimSpace(rawKey)
	val := strings.TrimSpace(rawVal)
	if key == "" {
		return fmt.Errorf("%w: custom header name cannot be empty", ErrValidation)
	}
	if len(key) > 64 || len(val) > 512 {
		return fmt.Errorf("%w: custom header %q exceeds length limits", ErrValidation, key)
	}
	if strings.ContainsAny(key, "\r\n: \t") || strings.ContainsAny(val, "\r\n") {
		return fmt.Errorf("%w: custom header %q contains invalid characters", ErrValidation, key)
	}
	if _, forbidden := forbiddenCustomHeaderKeys[strings.ToLower(key)]; forbidden {
		return fmt.Errorf("%w: custom header %q is reserved", ErrValidation, key)
	}
	dst[key] = val
	return nil
}

func stringFromMap(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func boolFromMap(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	v, ok := m[key]
	if !ok || v == nil {
		return false
	}
	b, _ := v.(bool)
	return b
}

func truncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	cut := s[:maxBytes]
	for !utf8.ValidString(cut) && len(cut) > 0 {
		cut = cut[:len(cut)-1]
	}
	return cut
}

// marshalJSONNoEscape marshals v to compact JSON without escaping '<', '>', or '&'
// so Feishu <at id=all></at> tags and query URLs stay clean on the wire.
func marshalJSONNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

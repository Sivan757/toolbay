package notify

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestGenericWebhookAdapterHMACSecretAndRawEventByteCompatibility(t *testing.T) {
	adapter := &GenericWebhookAdapter{}

	// Invalid payload_mode must be rejected.
	if _, _, err := adapter.ValidateAndNormalize(map[string]any{
		"url":          "https://hooks.example.com/events",
		"payload_mode": "invalid_mode",
	}, nil, false); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for invalid payload_mode, got %v", err)
	}

	// Validate hmac_secret + raw_event normalization and secret preservation on partial update.
	const hookSecret = "whsec_legacy_compat_secret_9988"
	norm, preview, err := adapter.ValidateAndNormalize(map[string]any{
		"url":          "https://hooks.example.com/events",
		"hmac_secret":  hookSecret,
		"payload_mode": PayloadModeRawEvent,
	}, nil, false)
	if err != nil {
		t.Fatalf("ValidateAndNormalize: %v", err)
	}
	if norm["hmac_secret"] != hookSecret || norm["secret"] != hookSecret || norm["payload_mode"] != PayloadModeRawEvent {
		t.Fatalf("unexpected normalized config: %+v", norm)
	}
	if preview["has_hmac_secret"] != true || preview["has_secret"] != true || preview["payload_mode"] != PayloadModeRawEvent {
		t.Fatalf("unexpected preview: %+v", preview)
	}

	// Updating without hmac_secret preserves existing secret & payload_mode.
	norm2, _, err := adapter.ValidateAndNormalize(map[string]any{
		"url": "https://hooks.example.com/events-v2",
	}, norm, false)
	if err != nil {
		t.Fatalf("ValidateAndNormalize preserve: %v", err)
	}
	if norm2["hmac_secret"] != hookSecret || norm2["payload_mode"] != PayloadModeRawEvent {
		t.Fatalf("expected preserved secret & payload_mode, got %+v", norm2)
	}

	// Verify raw_event wire payload and X-ToolBay-Signature byte-for-byte match legacy HMAC contract.
	var (
		gotBody   []byte
		gotSig    string
		gotTS     string
		gotEvent  string
		gotTool   string
		gotDeliv  string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		gotSig = r.Header.Get("X-ToolBay-Signature")
		gotTS = r.Header.Get("X-ToolBay-Timestamp")
		gotEvent = r.Header.Get("X-ToolBay-Event")
		gotTool = r.Header.Get("X-ToolBay-Tool")
		gotDeliv = r.Header.Get("X-ToolBay-Delivery")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	fixedTime := time.Date(2026, 12, 20, 8, 30, 0, 0, time.UTC)
	msg := RenderedMessage{
		DeliveryID:    "whd_test_123456",
		RuleID:        "rule_1",
		ToolID:        "tool_1",
		ToolSlug:      "demo-orders",
		TriggerSource: "event",
		EventName:     "row.created",
		Timestamp:     fixedTime,
		EventData: map[string]any{
			"table": "orders",
			"id":    "row_42",
		},
	}
	res := adapter.Send(context.Background(), srv.Client(), map[string]any{
		"url":          srv.URL,
		"hmac_secret":  hookSecret,
		"payload_mode": PayloadModeRawEvent,
	}, msg)
	if !res.Success || res.StatusCode != http.StatusOK {
		t.Fatalf("expected raw_event send success, got %+v", res)
	}

	if gotEvent != "row.created" || gotTool != "demo-orders" || gotDeliv != "whd_test_123456" {
		t.Fatalf("unexpected webhook headers: event=%q tool=%q deliv=%q", gotEvent, gotTool, gotDeliv)
	}
	if gotTS != strconv.FormatInt(fixedTime.Unix(), 10) {
		t.Fatalf("unexpected timestamp header: got %q want %d", gotTS, fixedTime.Unix())
	}

	// Independently compute legacy HMAC-SHA256(secret, "{ts}.{rawBody}").
	mac := hmac.New(sha256.New, []byte(hookSecret))
	mac.Write([]byte(fmt.Sprintf("%d.", fixedTime.Unix())))
	mac.Write(gotBody)
	expectedSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if gotSig != expectedSig {
		t.Fatalf("signature mismatch: got %q want %q", gotSig, expectedSig)
	}

	// Verify raw_event envelope schema strictly matches legacy webhook format.
	var env map[string]any
	if err := json.Unmarshal(gotBody, &env); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if env["id"] != "whd_test_123456" || env["event"] != "row.created" || env["tool"] != "demo-orders" || env["timestamp"] != "2026-12-20T08:30:00Z" {
		t.Fatalf("unexpected raw_event envelope: %+v", env)
	}
	dataMap, ok := env["data"].(map[string]any)
	if !ok || dataMap["table"] != "orders" || dataMap["id"] != "row_42" {
		t.Fatalf("unexpected raw_event data: %+v", env["data"])
	}
	if _, hasRenderedTitle := env["title"]; hasRenderedTitle {
		t.Fatalf("raw_event payload must not include rendered fields like title: %+v", env)
	}
}

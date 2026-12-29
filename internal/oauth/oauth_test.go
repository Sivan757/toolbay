package oauth

import (
	"crypto/sha256"
	"encoding/base64"
	"testing"
	"time"

	"github.com/Sivan757/toolbay/internal/auth"
)

func TestValidateLoopbackRedirectURI(t *testing.T) {
	valid := []string{
		"http://127.0.0.1:54321/callback",
		"http://localhost:8999/cb",
		"http://[::1]:5000/callback",
	}
	for _, u := range valid {
		if err := ValidateLoopbackRedirectURI(u); err != nil {
			t.Errorf("expected valid redirect URI %q, got error: %v", u, err)
		}
	}

	invalid := []string{
		"",
		"https://evil.com/callback",
		"http://192.168.1.1:8080/cb",
		"http://localhost/cb",
		"javascript:alert(1)",
	}
	for _, u := range invalid {
		if err := ValidateLoopbackRedirectURI(u); err == nil {
			t.Errorf("expected error for invalid redirect URI %q", u)
		}
	}
}

func TestPKCEFlow(t *testing.T) {
	store := NewStore()
	verifier := "abcdefghijklmnopqrstuvwxyz0123456789_ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	actor := auth.Actor{ID: "u1", Email: "dev@example.com", Name: "Dev", Role: "user"}
	code, err := store.CreateAuthCode("toolbay-cli", "http://127.0.0.1:51111/callback", challenge, "S256", "MacBook", actor)
	if err != nil {
		t.Fatalf("CreateAuthCode failed: %v", err)
	}

	// Wrong verifier fails AND invalidates code (single-use)
	if _, err := store.ConsumeAuthCode(code, "toolbay-cli", "http://127.0.0.1:51111/callback", "wrong-verifier-that-is-at-least-32-chars"); err == nil {
		t.Fatal("expected mismatch error for wrong code_verifier")
	}
	if _, err := store.ConsumeAuthCode(code, "toolbay-cli", "http://127.0.0.1:51111/callback", verifier); err == nil {
		t.Fatal("expected code to be burned after failed attempt")
	}

	// Fresh code + matching verifier succeeds once, then rejects replay
	code2, err := store.CreateAuthCode("toolbay-cli", "http://127.0.0.1:51111/callback", challenge, "S256", "MacBook", actor)
	if err != nil {
		t.Fatalf("CreateAuthCode 2 failed: %v", err)
	}
	got, err := store.ConsumeAuthCode(code2, "toolbay-cli", "http://127.0.0.1:51111/callback", verifier)
	if err != nil {
		t.Fatalf("ConsumeAuthCode failed: %v", err)
	}
	if got.Actor.ID != "u1" || got.DeviceName != "MacBook" {
		t.Fatalf("unexpected consumed code: %+v", got)
	}
	if _, err := store.ConsumeAuthCode(code2, "toolbay-cli", "http://127.0.0.1:51111/callback", verifier); err == nil {
		t.Fatal("expected replay error")
	}
}

func TestDeviceFlowApproveAndDeny(t *testing.T) {
	store := NewStore()
	dev, err := store.CreateDeviceCode("toolbay-cli", "Linux SSH")
	if err != nil {
		t.Fatalf("CreateDeviceCode failed: %v", err)
	}
	if len(dev.UserCode) != 9 || dev.UserCode[4] != '-' {
		t.Fatalf("unexpected user code format: %q", dev.UserCode)
	}

	// Initial poll -> authorization_pending
	status, _, _, _ := store.PollDeviceCode(dev.DeviceCode, "toolbay-cli")
	if status != "authorization_pending" {
		t.Fatalf("expected authorization_pending, got %q", status)
	}

	// Lookup works case-insensitively without hyphen
	looked, err := store.LookupUserCode(" " + dev.UserCode[:4] + dev.UserCode[5:] + " ")
	if err != nil || looked.DeviceName != "Linux SSH" {
		t.Fatalf("LookupUserCode failed: %+v err=%v", looked, err)
	}

	// Approve -> poll returns approved actor, then replay returns expired_token
	actor := auth.Actor{ID: "u2", Email: "alice@example.com", Name: "Alice", Role: "user"}
	if _, err := store.ApproveDevice(dev.UserCode, actor, true); err != nil {
		t.Fatalf("ApproveDevice failed: %v", err)
	}
	status, gotActor, gotDev, _ := store.PollDeviceCode(dev.DeviceCode, "toolbay-cli")
	if status != "approved" || gotActor == nil || gotActor.ID != "u2" || gotDev != "Linux SSH" {
		t.Fatalf("unexpected approved poll result: status=%q actor=%+v dev=%q", status, gotActor, gotDev)
	}
	status2, _, _, _ := store.PollDeviceCode(dev.DeviceCode, "toolbay-cli")
	if status2 != "expired_token" {
		t.Fatalf("expected expired_token after consumption, got %q", status2)
	}

	// Deny flow
	dev2, err := store.CreateDeviceCode("toolbay-cli", "Denied Box")
	if err != nil {
		t.Fatalf("CreateDeviceCode 2 failed: %v", err)
	}
	if _, err := store.ApproveDevice(dev2.UserCode, actor, false); err != nil {
		t.Fatalf("ApproveDevice deny failed: %v", err)
	}
	statusDeny, _, _, _ := store.PollDeviceCode(dev2.DeviceCode, "toolbay-cli")
	if statusDeny != "access_denied" {
		t.Fatalf("expected access_denied, got %q", statusDeny)
	}
}

func TestSandboxAuthTxFlowAndGuards(t *testing.T) {
	store := NewStore()
	txID := "tx_0123456789abcdef0123456789"
	secret := "secret_0123456789abcdef0123456789abcdef"
	origin := "https://demo.app.example.com"

	// Validation errors
	if err := store.RegisterSandboxAuthTx("short", secret, "demo", origin); err == nil {
		t.Fatal("expected error for short tx_id")
	}
	if err := store.RegisterSandboxAuthTx(txID, "too-short", "demo", origin); err == nil {
		t.Fatal("expected error for short poll_secret")
	}

	if err := store.RegisterSandboxAuthTx(txID, secret, "Demo", origin+"/"); err != nil {
		t.Fatalf("RegisterSandboxAuthTx failed: %v", err)
	}
	// Duplicate tx_id rejected
	if err := store.RegisterSandboxAuthTx(txID, secret, "demo", origin); err == nil {
		t.Fatal("expected duplicate tx_id error")
	}

	// Pending poll
	if status, code := store.PollSandboxAuthTx(txID, secret, "demo"); status != "pending" || code != "" {
		t.Fatalf("expected pending, got status=%q code=%q", status, code)
	}
	// Wrong secret or slug returns expired without burning
	if status, _ := store.PollSandboxAuthTx(txID, "wrong_secret_0123456789abcdef01234567", "demo"); status != "expired" {
		t.Fatalf("expected expired for wrong secret, got %q", status)
	}
	if status, _ := store.PollSandboxAuthTx(txID, secret, "other"); status != "expired" {
		t.Fatalf("expected expired for wrong slug, got %q", status)
	}
	// Mismatched origin or slug cannot complete
	if store.CompleteSandboxAuthTx(txID, "demo", "https://evil.example.com", "code-1") {
		t.Fatal("expected CompleteSandboxAuthTx to reject mismatched origin")
	}
	if store.CompleteSandboxAuthTx(txID, "other", origin, "code-1") {
		t.Fatal("expected CompleteSandboxAuthTx to reject mismatched slug")
	}
	// Valid complete + single-use consume
	if !store.CompleteSandboxAuthTx(txID, "DEMO", origin, "vcode-123") {
		t.Fatal("expected CompleteSandboxAuthTx to succeed")
	}
	if store.CompleteSandboxAuthTx(txID, "demo", origin, "vcode-999") {
		t.Fatal("expected second CompleteSandboxAuthTx to fail")
	}
	if status, code := store.PollSandboxAuthTx(txID, secret, "demo"); status != "approved" || code != "vcode-123" {
		t.Fatalf("expected approved vcode-123, got status=%q code=%q", status, code)
	}
	if status, _ := store.PollSandboxAuthTx(txID, secret, "demo"); status != "expired" {
		t.Fatalf("expected expired after single-use consume, got %q", status)
	}

	// Deny flow
	txDeny := "tx_deny_0123456789abcdef012345"
	if err := store.RegisterSandboxAuthTx(txDeny, secret, "demo", origin); err != nil {
		t.Fatalf("RegisterSandboxAuthTx deny failed: %v", err)
	}
	if store.DenySandboxAuthTx(txDeny, "demo", "https://evil.example.com") {
		t.Fatal("expected DenySandboxAuthTx to reject mismatched origin")
	}
	if !store.DenySandboxAuthTx(txDeny, "demo", origin) {
		t.Fatal("expected DenySandboxAuthTx to succeed")
	}
	if status, _ := store.PollSandboxAuthTx(txDeny, secret, "demo"); status != "denied" {
		t.Fatalf("expected denied, got %q", status)
	}
	if status, _ := store.PollSandboxAuthTx(txDeny, secret, "demo"); status != "expired" {
		t.Fatalf("expected expired after denied consume, got %q", status)
	}

	// Expiry pruning
	txExp := "tx_exp_0123456789abcdef0123456"
	if err := store.RegisterSandboxAuthTx(txExp, secret, "demo", origin); err != nil {
		t.Fatalf("RegisterSandboxAuthTx exp failed: %v", err)
	}
	store.mu.Lock()
	store.sandboxTxs[txExp].ExpiresAt = time.Now().Add(-time.Second)
	store.mu.Unlock()
	if status, _ := store.PollSandboxAuthTx(txExp, secret, "demo"); status != "expired" {
		t.Fatalf("expected expired for past ExpiresAt, got %q", status)
	}
}

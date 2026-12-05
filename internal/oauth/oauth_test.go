package oauth

import (
	"crypto/sha256"
	"encoding/base64"
	"testing"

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

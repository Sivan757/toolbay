package token

import (
	"strings"
	"testing"
	"time"
)

func TestSandboxTokenIsolation(t *testing.T) {
	signer := NewSigner("super-secret-key-for-testing")
	tok, err := signer.IssueSandboxToken("team-lunch", time.Hour)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}

	if _, err := signer.VerifySandboxToken(tok, "team-lunch"); err != nil {
		t.Fatalf("expected valid token for matching slug: %v", err)
	}
	if _, err := signer.VerifySandboxToken(tok, "quick-feedback"); err == nil {
		t.Fatal("expected cross-tool token verification to be rejected")
	}
	if _, err := signer.VerifySandboxToken(tok+"x", "team-lunch"); err == nil {
		t.Fatal("expected tampered signature to be rejected")
	}

	expired, err := signer.IssueSandboxToken("team-lunch", -time.Minute)
	if err != nil {
		t.Fatalf("issue expired token: %v", err)
	}
	if _, err := signer.VerifySandboxToken(expired, "team-lunch"); err == nil {
		t.Fatal("expected expired token to be rejected")
	}
}

func TestGenerateAPIToken(t *testing.T) {
	raw, prefix, hash, err := GenerateAPIToken()
	if err != nil {
		t.Fatalf("generate api token: %v", err)
	}
	if !strings.HasPrefix(raw, "tb_") || len(raw) < 40 {
		t.Fatalf("unexpected raw token format: %s", raw)
	}
	if !strings.HasPrefix(prefix, "tb_") {
		t.Fatalf("unexpected prefix: %s", prefix)
	}
	if HashAPIToken(raw) != hash {
		t.Fatal("token hash mismatch")
	}
}

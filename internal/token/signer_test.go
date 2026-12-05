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

func TestPasscodeAndPreviewTokenIsolation(t *testing.T) {
	signer := NewSigner("super-secret-key-for-testing")
	slug := "team-lunch"
	hash1 := HashPasscode(slug, "1234")
	hash2 := HashPasscode(slug, "5678")
	if hash1 == hash2 {
		t.Fatal("expected distinct passcode hashes")
	}
	if HashPasscode("other-tool", "1234") == hash1 {
		t.Fatal("expected passcode hash to be salted by slug")
	}

	prefix1 := hash1[:16]
	prefix2 := hash2[:16]

	dataTok, err := signer.IssueSandboxToken(slug, time.Hour)
	if err != nil {
		t.Fatalf("issue data token: %v", err)
	}
	passTok, err := signer.IssuePasscodeCookie(slug, prefix1, time.Hour)
	if err != nil {
		t.Fatalf("issue pass token: %v", err)
	}
	previewTok, err := signer.IssuePreviewToken(slug, time.Hour)
	if err != nil {
		t.Fatalf("issue preview token: %v", err)
	}

	// Valid verification
	if _, err := signer.VerifyPasscodeCookie(passTok, slug, prefix1); err != nil {
		t.Fatalf("expected valid pass token: %v", err)
	}
	if _, err := signer.VerifyPreviewToken(previewTok, slug); err != nil {
		t.Fatalf("expected valid preview token: %v", err)
	}

	// Cross-kind rejection
	if _, err := signer.VerifySandboxToken(passTok, slug); err == nil {
		t.Fatal("expected pass token to be rejected by VerifySandboxToken")
	}
	if _, err := signer.VerifySandboxToken(previewTok, slug); err == nil {
		t.Fatal("expected preview token to be rejected by VerifySandboxToken")
	}
	if _, err := signer.VerifyPasscodeCookie(dataTok, slug, prefix1); err == nil {
		t.Fatal("expected data token to be rejected by VerifyPasscodeCookie")
	}
	if _, err := signer.VerifyPasscodeCookie(previewTok, slug, prefix1); err == nil {
		t.Fatal("expected preview token to be rejected by VerifyPasscodeCookie")
	}
	if _, err := signer.VerifyPreviewToken(dataTok, slug); err == nil {
		t.Fatal("expected data token to be rejected by VerifyPreviewToken")
	}
	if _, err := signer.VerifyPreviewToken(passTok, slug); err == nil {
		t.Fatal("expected pass token to be rejected by VerifyPreviewToken")
	}

	// Passcode change invalidation
	if _, err := signer.VerifyPasscodeCookie(passTok, slug, prefix2); err == nil {
		t.Fatal("expected old pass token to be invalidated when passcode hash changes")
	}

	// Cross-slug rejection
	if _, err := signer.VerifyPasscodeCookie(passTok, "other-tool", prefix1); err == nil {
		t.Fatal("expected cross-slug pass token to be rejected")
	}
	if _, err := signer.VerifyPreviewToken(previewTok, "other-tool"); err == nil {
		t.Fatal("expected cross-slug preview token to be rejected")
	}
}

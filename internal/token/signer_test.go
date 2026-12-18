package token

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"
)

func TestDomainSeparatedKeysAndCrossKindRejection(t *testing.T) {
	s := NewSigner("unit-test-master-secret")
	domains := []string{
		domainSandboxData,
		domainSandboxPass,
		domainSandboxPreview,
		domainVisitorCode,
		domainVisitorSession,
		domainStudioSession,
	}
	for i, d1 := range domains {
		k1 := s.deriveDomainKey(d1)
		if len(k1) != 32 {
			t.Fatalf("expected 32-byte derived key for %s, got %d", d1, len(k1))
		}
		for j, d2 := range domains {
			if i != j && bytes.Equal(k1, s.deriveDomainKey(d2)) {
				t.Fatalf("derived keys collided between %s and %s", d1, d2)
			}
		}
	}

	dataTok, err := s.IssueSandboxToken("demo", 5*time.Minute)
	if err != nil {
		t.Fatalf("IssueSandboxToken: %v", err)
	}
	if _, err := s.VerifySandboxToken(dataTok, "demo"); err != nil {
		t.Fatalf("VerifySandboxToken: %v", err)
	}
	if _, err := s.VerifyPreviewToken(dataTok, "demo"); err == nil {
		t.Fatalf("data token must not verify as preview token")
	}
	if _, err := s.VerifyPasscodeCookie(dataTok, "demo", "abcd"); err == nil {
		t.Fatalf("data token must not verify as passcode cookie")
	}

	vcode, err := s.IssueVisitorCode("demo", "usr_1", "Alice", "alice", "", time.Minute)
	if err != nil {
		t.Fatalf("IssueVisitorCode: %v", err)
	}
	if _, err := s.VerifyVisitorCode(vcode, "demo"); err != nil {
		t.Fatalf("VerifyVisitorCode: %v", err)
	}
	if _, err := s.VerifyVisitorSession(vcode, "demo"); err == nil {
		t.Fatalf("visitor code must not verify as visitor session")
	}

	jwt, err := s.IssueStudioSession(StudioSessionClaims{UserID: "usr_1", Email: "a@b.c"}, time.Hour)
	if err != nil {
		t.Fatalf("IssueStudioSession: %v", err)
	}
	if claims, err := s.VerifyStudioSession(jwt); err != nil || claims.UserID != "usr_1" {
		t.Fatalf("VerifyStudioSession failed: claims=%+v err=%v", claims, err)
	}
}

func TestLegacyRawHMACSmoothUpgradeCompatibility(t *testing.T) {
	s := NewSigner("rolling-upgrade-secret")
	rawPayload, _ := json.Marshal(SandboxClaims{
		Slug: "legacy-app",
		Kind: "pass",
		Ver:  "12345678",
		Exp:  time.Now().Add(10 * time.Minute).Unix(),
	})
	enc := base64.RawURLEncoding.EncodeToString(rawPayload)
	legacyTok := enc + "." + s.signLegacy(enc)

	if _, err := s.VerifyPasscodeCookie(legacyTok, "legacy-app", "12345678"); err != nil {
		t.Fatalf("expected legacy passcode cookie to remain valid during rolling upgrade: %v", err)
	}
	if _, err := s.VerifyPreviewToken(legacyTok, "legacy-app"); err == nil {
		t.Fatalf("legacy passcode cookie must still be rejected by VerifyPreviewToken")
	}
}

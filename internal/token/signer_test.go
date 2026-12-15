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

func TestVisitorAuthTokens(t *testing.T) {
	signer := NewSigner("super-secret-key-for-testing")
	slug := "plugin-hub"
	avatar := "https://cdn.example.com/avatars/alice.png"

	code, err := signer.IssueVisitorCode(slug, "u_123", "Alice", "alice", avatar, 2*time.Minute)
	if err != nil {
		t.Fatalf("issue visitor code: %v", err)
	}
	claims, err := signer.VerifyVisitorCode(code, slug)
	if err != nil {
		t.Fatalf("verify visitor code: %v", err)
	}
	if claims.Slug != slug || claims.UserID != "u_123" || claims.Name != "Alice" || claims.Handle != "alice" || claims.Avatar != avatar || claims.Kind != "vcode" {
		t.Fatalf("unexpected visitor code claims: %+v", claims)
	}

	sess, err := signer.IssueVisitorSession(slug, "u_123", "Alice", "alice", avatar, 7*24*time.Hour)
	if err != nil {
		t.Fatalf("issue visitor session: %v", err)
	}
	sessClaims, err := signer.VerifyVisitorSession(sess, slug)
	if err != nil {
		t.Fatalf("verify visitor session: %v", err)
	}
	if sessClaims.Slug != slug || sessClaims.UserID != "u_123" || sessClaims.Name != "Alice" || sessClaims.Handle != "alice" || sessClaims.Avatar != avatar || sessClaims.Kind != "vsess" {
		t.Fatalf("unexpected visitor session claims: %+v", sessClaims)
	}

	// Cross-slug rejection
	if _, err := signer.VerifyVisitorCode(code, "other-tool"); err == nil {
		t.Fatal("expected cross-slug visitor code to be rejected")
	}
	if _, err := signer.VerifyVisitorSession(sess, "other-tool"); err == nil {
		t.Fatal("expected cross-slug visitor session to be rejected")
	}

	// Kind swap rejection
	if _, err := signer.VerifyVisitorSession(code, slug); err == nil {
		t.Fatal("expected vcode to be rejected by VerifyVisitorSession")
	}
	if _, err := signer.VerifyVisitorCode(sess, slug); err == nil {
		t.Fatal("expected vsess to be rejected by VerifyVisitorCode")
	}
	if _, err := signer.VerifySandboxToken(code, slug); err == nil {
		t.Fatal("expected vcode to be rejected by VerifySandboxToken")
	}
	if _, err := signer.VerifySandboxToken(sess, slug); err == nil {
		t.Fatal("expected vsess to be rejected by VerifySandboxToken")
	}
	dataTok, err := signer.IssueSandboxToken(slug, time.Hour)
	if err != nil {
		t.Fatalf("issue data token: %v", err)
	}
	if _, err := signer.VerifyVisitorCode(dataTok, slug); err == nil {
		t.Fatal("expected data token to be rejected by VerifyVisitorCode")
	}
	if _, err := signer.VerifyVisitorSession(dataTok, slug); err == nil {
		t.Fatal("expected data token to be rejected by VerifyVisitorSession")
	}

	// Expired token rejection
	expiredCode, err := signer.IssueVisitorCode(slug, "u_123", "Alice", "alice", "", -time.Minute)
	if err != nil {
		t.Fatalf("issue expired code: %v", err)
	}
	if _, err := signer.VerifyVisitorCode(expiredCode, slug); err == nil {
		t.Fatal("expected expired visitor code to be rejected")
	}
	expiredSess, err := signer.IssueVisitorSession(slug, "u_123", "Alice", "alice", "", -time.Minute)
	if err != nil {
		t.Fatalf("issue expired session: %v", err)
	}
	if _, err := signer.VerifyVisitorSession(expiredSess, slug); err == nil {
		t.Fatal("expected expired visitor session to be rejected")
	}

	// Tampered signature rejection
	if _, err := signer.VerifyVisitorCode(code+"x", slug); err == nil {
		t.Fatal("expected tampered visitor code signature to be rejected")
	}
	if _, err := signer.VerifyVisitorSession(sess+"x", slug); err == nil {
		t.Fatal("expected tampered visitor session signature to be rejected")
	}

	// Missing user ID rejection
	if _, err := signer.IssueVisitorCode(slug, "", "Alice", "alice", "", time.Minute); err == nil {
		t.Fatal("expected empty userID to be rejected")
	}
}

func TestStudioSessionJWT(t *testing.T) {
	signer := NewSigner("studio-session-test-secret-0123456789")
	otherSigner := NewSigner("different-secret-9876543210")

	jwtStr, err := signer.IssueStudioSession(StudioSessionClaims{
		UserID: "usr_abc123456789012",
		Email:  "alice@example.com",
		Name:   "Alice",
		Handle: "alice",
		Avatar: "https://cdn.example.com/a.png",
		Role:   "admin",
	}, time.Hour)
	if err != nil {
		t.Fatalf("IssueStudioSession: %v", err)
	}
	if len(strings.Split(jwtStr, ".")) != 3 {
		t.Fatalf("expected 3-segment JWT, got %q", jwtStr)
	}

	claims, err := signer.VerifyStudioSession(jwtStr)
	if err != nil {
		t.Fatalf("VerifyStudioSession: %v", err)
	}
	if claims.UserID != "usr_abc123456789012" || claims.Email != "alice@example.com" || claims.Avatar != "https://cdn.example.com/a.png" || claims.Role != "admin" {
		t.Fatalf("unexpected studio session claims: %+v", claims)
	}

	// Wrong secret rejected.
	if _, err := otherSigner.VerifyStudioSession(jwtStr); err == nil {
		t.Fatal("expected wrong secret to reject studio session")
	}
	// Tampered signature rejected.
	if _, err := signer.VerifyStudioSession(jwtStr + "x"); err == nil {
		t.Fatal("expected tampered JWT to be rejected")
	}
	// Expired token rejected.
	expiredJWT, err := signer.IssueStudioSession(StudioSessionClaims{UserID: "usr_1"}, -time.Minute)
	if err != nil {
		t.Fatalf("issue expired studio session: %v", err)
	}
	if _, err := signer.VerifyStudioSession(expiredJWT); err == nil {
		t.Fatal("expected expired studio session to be rejected")
	}
	// Alg=none rejected.
	if _, err := signer.VerifyStudioSession("eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0.eyJ0eXAiOiJ0Yl9zdHVkaW9fc2Vzc2lvbiIsInN1YiI6InVzcl8xIiwiZXhwIjo5OTk5OTk5OTk5fQ."); err == nil {
		t.Fatal("expected alg=none to be rejected")
	}
	// Sandbox/visitor tokens rejected as studio session.
	vSess, _ := signer.IssueVisitorSession("meal", "usr_1", "A", "a", "", time.Hour)
	if _, err := signer.VerifyStudioSession(vSess); err == nil {
		t.Fatal("expected visitor session to be rejected as studio session")
	}
}

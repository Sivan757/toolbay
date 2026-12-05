package token

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// SandboxClaims binds a signed runtime token to a single tool slug.
type SandboxClaims struct {
	Slug string `json:"slug"`
	Kind string `json:"kind,omitempty"`
	Ver  string `json:"ver,omitempty"`
	Exp  int64  `json:"exp"`
}

// Signer signs and verifies tool-scoped HMAC-SHA256 tokens.
type Signer struct {
	secret []byte
}

// NewSigner creates a Signer using the given HMAC secret.
func NewSigner(secret string) *Signer {
	return &Signer{secret: []byte(secret)}
}

// IssueSandboxToken produces a compact HMAC token valid for ttl scoped strictly to slug.
func (s *Signer) IssueSandboxToken(slug string, ttl time.Duration) (string, error) {
	return s.issueClaims(SandboxClaims{
		Slug: slug,
		Kind: "data",
		Exp:  time.Now().Add(ttl).Unix(),
	})
}

// VerifySandboxToken validates signature, expiration, token kind, and exact slug match.
func (s *Signer) VerifySandboxToken(tok, expectedSlug string) (*SandboxClaims, error) {
	claims, err := s.verifyTokenRaw(tok, expectedSlug)
	if err != nil {
		return nil, err
	}
	if claims.Kind != "" && claims.Kind != "data" {
		return nil, errors.New("invalid token kind")
	}
	return claims, nil
}

// IssuePasscodeCookie produces a signed passcode-unlock cookie token scoped to slug and passcode hash prefix.
func (s *Signer) IssuePasscodeCookie(slug, codeHashPrefix string, ttl time.Duration) (string, error) {
	return s.issueClaims(SandboxClaims{
		Slug: slug,
		Kind: "pass",
		Ver:  codeHashPrefix,
		Exp:  time.Now().Add(ttl).Unix(),
	})
}

// VerifyPasscodeCookie validates a passcode cookie token against slug and current passcode hash prefix.
func (s *Signer) VerifyPasscodeCookie(tok, slug, codeHashPrefix string) (*SandboxClaims, error) {
	claims, err := s.verifyTokenRaw(tok, slug)
	if err != nil {
		return nil, err
	}
	if claims.Kind != "pass" {
		return nil, errors.New("invalid token kind")
	}
	if codeHashPrefix == "" || !hmac.Equal([]byte(claims.Ver), []byte(codeHashPrefix)) {
		return nil, errors.New("passcode has changed")
	}
	return claims, nil
}

// IssuePreviewToken produces a short-lived preview token allowing owner preview without passcode prompt.
func (s *Signer) IssuePreviewToken(slug string, ttl time.Duration) (string, error) {
	return s.issueClaims(SandboxClaims{
		Slug: slug,
		Kind: "preview",
		Exp:  time.Now().Add(ttl).Unix(),
	})
}

// VerifyPreviewToken validates a preview token against exact slug.
func (s *Signer) VerifyPreviewToken(tok, slug string) (*SandboxClaims, error) {
	claims, err := s.verifyTokenRaw(tok, slug)
	if err != nil {
		return nil, err
	}
	if claims.Kind != "preview" {
		return nil, errors.New("invalid token kind")
	}
	return claims, nil
}

// HashPasscode computes the deterministic SHA-256 hex digest for a tool's access passcode.
func HashPasscode(slug, passcode string) string {
	sum := sha256.Sum256([]byte("tb-pass:" + slug + ":" + passcode))
	return hex.EncodeToString(sum[:])
}

func (s *Signer) issueClaims(claims SandboxClaims) (string, error) {
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	sig := s.sign(encodedPayload)
	return encodedPayload + "." + sig, nil
}

func (s *Signer) verifyTokenRaw(tok, expectedSlug string) (*SandboxClaims, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 2 {
		return nil, errors.New("malformed sandbox token")
	}
	expectedSig := s.sign(parts[0])
	if !hmac.Equal([]byte(parts[1]), []byte(expectedSig)) {
		return nil, errors.New("invalid token signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("invalid token encoding")
	}
	var claims SandboxClaims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return nil, errors.New("invalid token payload")
	}
	if time.Now().Unix() > claims.Exp {
		return nil, errors.New("sandbox token expired")
	}
	if claims.Slug == "" || claims.Slug != expectedSlug {
		return nil, errors.New("token does not match target tool")
	}
	return &claims, nil
}

func (s *Signer) sign(payload string) string {
	mac := hmac.New(sha256.New, s.secret)
	_, _ = mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// GenerateAPIToken creates a `tb_...` token, its short display prefix, and its SHA-256 hash.
func GenerateAPIToken() (raw string, prefix string, hash string, err error) {
	buf := make([]byte, 24)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", err
	}
	raw = "tb_" + hex.EncodeToString(buf)
	prefix = raw[:11] + "..."
	hash = HashAPIToken(raw)
	return raw, prefix, hash, nil
}

// HashAPIToken computes the SHA-256 hex digest of an API token.
func HashAPIToken(raw string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return hex.EncodeToString(sum[:])
}

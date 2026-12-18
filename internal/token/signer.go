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

// Domain-separation tags ensuring every token category uses a cryptographically independent HMAC key.
const (
	domainSandboxData    = "sandbox:data"
	domainSandboxPass    = "sandbox:pass"
	domainSandboxPreview = "sandbox:preview"
	domainVisitorCode    = "visitor:vcode"
	domainVisitorSession = "visitor:vsess"
	domainStudioSession  = "studio:session"

	studioSessionTokenType = "tb_studio_session"
)

// SandboxClaims binds a signed runtime token to a single tool slug.
type SandboxClaims struct {
	Slug string `json:"slug"`
	Kind string `json:"kind,omitempty"`
	Ver  string `json:"ver,omitempty"`
	Exp  int64  `json:"exp"`
}

// VisitorClaims binds a signed visitor auth code or session token to a tool slug and user identity.
type VisitorClaims struct {
	Slug   string `json:"slug"`
	UserID string `json:"uid"`
	Name   string `json:"name,omitempty"`
	Handle string `json:"handle,omitempty"`
	Avatar string `json:"avatar,omitempty"`
	Kind   string `json:"kind"`
	Exp    int64  `json:"exp"`
}

// StudioSessionClaims represents claims inside a ToolBay platform Studio Session JWT (HS256).
type StudioSessionClaims struct {
	Type   string `json:"typ"`
	UserID string `json:"sub"`
	Email  string `json:"email,omitempty"`
	Name   string `json:"name,omitempty"`
	Handle string `json:"handle,omitempty"`
	Avatar string `json:"avatar,omitempty"`
	Role   string `json:"role,omitempty"`
	Iat    int64  `json:"iat"`
	Exp    int64  `json:"exp"`
}

// Signer signs and verifies domain-separated HMAC-SHA256 tokens across Studio and Sandbox surfaces.
type Signer struct {
	secret []byte
}

// NewSigner creates a Signer using the given master HMAC secret.
func NewSigner(secret string) *Signer {
	return &Signer{secret: []byte(secret)}
}

func (s *Signer) deriveDomainKey(domain string) []byte {
	var prefix string
	if domain == domainStudioSession {
		prefix = "toolbay-studio-session-v1:"
	} else {
		prefix = "toolbay-token-v2:" + domain + ":"
	}
	buf := make([]byte, 0, len(prefix)+len(s.secret))
	buf = append(buf, prefix...)
	buf = append(buf, s.secret...)
	sum := sha256.Sum256(buf)
	return sum[:]
}

func (s *Signer) signDomain(domain, payload string) string {
	mac := hmac.New(sha256.New, s.deriveDomainKey(domain))
	_, _ = mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// signLegacy computes the pre-v2 raw-secret HMAC signature so pre-upgrade cookies/tokens remain valid until expiry.
func (s *Signer) signLegacy(payload string) string {
	mac := hmac.New(sha256.New, s.secret)
	_, _ = mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Signer) verifySignature(domain, payload, sig string, allowLegacy bool) bool {
	if hmac.Equal([]byte(sig), []byte(s.signDomain(domain, payload))) {
		return true
	}
	if allowLegacy && hmac.Equal([]byte(sig), []byte(s.signLegacy(payload))) {
		return true
	}
	return false
}

// IssueSandboxToken produces a compact HMAC token valid for ttl scoped strictly to slug.
func (s *Signer) IssueSandboxToken(slug string, ttl time.Duration) (string, error) {
	return s.issueClaims(domainSandboxData, SandboxClaims{
		Slug: slug,
		Kind: "data",
		Exp:  time.Now().Add(ttl).Unix(),
	})
}

// VerifySandboxToken validates signature, expiration, token kind, and exact slug match.
func (s *Signer) VerifySandboxToken(tok, expectedSlug string) (*SandboxClaims, error) {
	claims, usedDomainKey, err := s.verifyTokenRaw(domainSandboxData, tok, expectedSlug)
	if err != nil {
		return nil, err
	}
	if usedDomainKey {
		if claims.Kind != "data" {
			return nil, errors.New("invalid token kind")
		}
	} else if claims.Kind != "" && claims.Kind != "data" {
		return nil, errors.New("invalid token kind")
	}
	return claims, nil
}

// IssuePasscodeCookie produces a signed passcode-unlock cookie token scoped to slug and passcode hash prefix.
func (s *Signer) IssuePasscodeCookie(slug, codeHashPrefix string, ttl time.Duration) (string, error) {
	return s.issueClaims(domainSandboxPass, SandboxClaims{
		Slug: slug,
		Kind: "pass",
		Ver:  codeHashPrefix,
		Exp:  time.Now().Add(ttl).Unix(),
	})
}

// VerifyPasscodeCookie validates a passcode cookie token against slug and current passcode hash prefix.
func (s *Signer) VerifyPasscodeCookie(tok, slug, codeHashPrefix string) (*SandboxClaims, error) {
	claims, _, err := s.verifyTokenRaw(domainSandboxPass, tok, slug)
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
	return s.issueClaims(domainSandboxPreview, SandboxClaims{
		Slug: slug,
		Kind: "preview",
		Exp:  time.Now().Add(ttl).Unix(),
	})
}

// VerifyPreviewToken validates a preview token against exact slug.
func (s *Signer) VerifyPreviewToken(tok, slug string) (*SandboxClaims, error) {
	claims, _, err := s.verifyTokenRaw(domainSandboxPreview, tok, slug)
	if err != nil {
		return nil, err
	}
	if claims.Kind != "preview" {
		return nil, errors.New("invalid token kind")
	}
	return claims, nil
}

// IssueVisitorCode produces a short-lived visitor auth exchange code bound to slug and user identity.
func (s *Signer) IssueVisitorCode(slug string, userID, name, handle, avatar string, ttl time.Duration) (string, error) {
	return s.issueVisitorClaims(domainVisitorCode, VisitorClaims{
		Slug:   slug,
		UserID: userID,
		Name:   name,
		Handle: handle,
		Avatar: avatar,
		Kind:   "vcode",
		Exp:    time.Now().Add(ttl).Unix(),
	})
}

// VerifyVisitorCode validates a visitor auth exchange code against exact slug and kind.
func (s *Signer) VerifyVisitorCode(tok, expectedSlug string) (*VisitorClaims, error) {
	return s.verifyVisitorToken(domainVisitorCode, tok, expectedSlug, "vcode")
}

// IssueVisitorSession produces a visitor session token bound to slug and user identity.
func (s *Signer) IssueVisitorSession(slug string, userID, name, handle, avatar string, ttl time.Duration) (string, error) {
	return s.issueVisitorClaims(domainVisitorSession, VisitorClaims{
		Slug:   slug,
		UserID: userID,
		Name:   name,
		Handle: handle,
		Avatar: avatar,
		Kind:   "vsess",
		Exp:    time.Now().Add(ttl).Unix(),
	})
}

// VerifyVisitorSession validates a visitor session token against exact slug and kind.
func (s *Signer) VerifyVisitorSession(tok, expectedSlug string) (*VisitorClaims, error) {
	return s.verifyVisitorToken(domainVisitorSession, tok, expectedSlug, "vsess")
}

// IssueStudioSession mints a platform Studio Session JWT (HS256) bound to a ToolBay user identity.
func (s *Signer) IssueStudioSession(claims StudioSessionClaims, ttl time.Duration) (string, error) {
	if s == nil || len(s.secret) == 0 {
		return "", errors.New("missing signing secret")
	}
	if strings.TrimSpace(claims.UserID) == "" {
		return "", errors.New("missing user id")
	}
	now := time.Now()
	claims.Type = studioSessionTokenType
	claims.UserID = strings.TrimSpace(claims.UserID)
	claims.Iat = now.Unix()
	claims.Exp = now.Add(ttl).Unix()
	if strings.TrimSpace(claims.Role) == "" {
		claims.Role = "user"
	}

	headerBytes, err := json.Marshal(map[string]string{
		"alg": "HS256",
		"typ": "JWT",
	})
	if err != nil {
		return "", err
	}
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signingInput := base64.RawURLEncoding.EncodeToString(headerBytes) + "." + base64.RawURLEncoding.EncodeToString(payloadBytes)
	sig := s.signDomain(domainStudioSession, signingInput)
	return signingInput + "." + sig, nil
}

// VerifyStudioSession validates an HS256 ToolBay Studio Session JWT and returns its claims.
func (s *Signer) VerifyStudioSession(rawJWT string) (*StudioSessionClaims, error) {
	if s == nil || len(s.secret) == 0 {
		return nil, errors.New("missing signing secret")
	}
	parts := strings.Split(strings.TrimSpace(rawJWT), ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed studio session token")
	}
	headerRaw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("invalid jwt header encoding")
	}
	var hdr struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(headerRaw, &hdr); err != nil {
		return nil, errors.New("invalid jwt header")
	}
	if hdr.Alg != "HS256" {
		return nil, errors.New("unsupported jwt algorithm")
	}

	signingInput := parts[0] + "." + parts[1]
	if !s.verifySignature(domainStudioSession, signingInput, parts[2], false) {
		return nil, errors.New("invalid studio session signature")
	}

	payloadRaw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("invalid jwt payload encoding")
	}
	var claims StudioSessionClaims
	if err := json.Unmarshal(payloadRaw, &claims); err != nil {
		return nil, errors.New("invalid jwt payload")
	}
	if claims.Type != studioSessionTokenType {
		return nil, errors.New("invalid studio session token type")
	}
	if strings.TrimSpace(claims.UserID) == "" {
		return nil, errors.New("missing studio session subject")
	}
	if time.Now().Unix() > claims.Exp {
		return nil, errors.New("studio session expired")
	}
	return &claims, nil
}

func (s *Signer) issueVisitorClaims(domain string, claims VisitorClaims) (string, error) {
	if strings.TrimSpace(claims.Slug) == "" {
		return "", errors.New("missing slug")
	}
	if strings.TrimSpace(claims.UserID) == "" {
		return "", errors.New("missing user id")
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	sig := s.signDomain(domain, encodedPayload)
	return encodedPayload + "." + sig, nil
}

func (s *Signer) verifyVisitorToken(domain, tok, expectedSlug, expectedKind string) (*VisitorClaims, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 2 {
		return nil, errors.New("malformed visitor token")
	}
	if !s.verifySignature(domain, parts[0], parts[1], true) {
		return nil, errors.New("invalid token signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("invalid token encoding")
	}
	var claims VisitorClaims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return nil, errors.New("invalid token payload")
	}
	if time.Now().Unix() > claims.Exp {
		return nil, errors.New("visitor token expired")
	}
	if claims.Kind != expectedKind {
		return nil, errors.New("invalid token kind")
	}
	if claims.Slug == "" || claims.Slug != expectedSlug {
		return nil, errors.New("token does not match target tool")
	}
	if strings.TrimSpace(claims.UserID) == "" {
		return nil, errors.New("invalid visitor identity")
	}
	return &claims, nil
}

// HashPasscode computes the deterministic SHA-256 hex digest for a tool's access passcode.
func HashPasscode(slug, passcode string) string {
	sum := sha256.Sum256([]byte("tb-pass:" + slug + ":" + passcode))
	return hex.EncodeToString(sum[:])
}

func (s *Signer) issueClaims(domain string, claims SandboxClaims) (string, error) {
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	sig := s.signDomain(domain, encodedPayload)
	return encodedPayload + "." + sig, nil
}

func (s *Signer) verifyTokenRaw(domain, tok, expectedSlug string) (*SandboxClaims, bool, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 2 {
		return nil, false, errors.New("malformed sandbox token")
	}
	usedDomainKey := hmac.Equal([]byte(parts[1]), []byte(s.signDomain(domain, parts[0])))
	if !usedDomainKey && !hmac.Equal([]byte(parts[1]), []byte(s.signLegacy(parts[0]))) {
		return nil, false, errors.New("invalid token signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, false, errors.New("invalid token encoding")
	}
	var claims SandboxClaims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return nil, false, errors.New("invalid token payload")
	}
	if time.Now().Unix() > claims.Exp {
		return nil, false, errors.New("sandbox token expired")
	}
	if claims.Slug == "" || claims.Slug != expectedSlug {
		return nil, false, errors.New("token does not match target tool")
	}
	return &claims, usedDomainKey, nil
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

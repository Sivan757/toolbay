package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Sivan757/toolbay/internal/auth"
)

const (
	authCodeTTL       = 5 * time.Minute
	deviceCodeTTL     = 10 * time.Minute
	sandboxTxTTL      = 5 * time.Minute
	maxSandboxTxCount = 4096
	userCodeChars     = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

// AuthCode holds one short-lived PKCE authorization code bound to a validated actor.
type AuthCode struct {
	Code          string
	ClientID      string
	RedirectURI   string
	CodeChallenge string
	DeviceName    string
	Actor         auth.Actor
	ExpiresAt     time.Time
}

// DeviceRecord holds an RFC 8628 device authorization session.
type DeviceRecord struct {
	DeviceCode string
	UserCode   string
	ClientID   string
	DeviceName string
	Status     string // "pending", "approved", "denied"
	Actor      *auth.Actor
	ExpiresAt  time.Time
}

// SandboxAuthTx holds a short-lived server-side handoff transaction for sandbox visitor login.
// It decouples popup/OIDC completion from fragile window.opener / popup.closed state across COOP redirects.
type SandboxAuthTx struct {
	TxID           string
	PollSecretHash string
	Slug           string
	Origin         string
	Status         string // "pending", "approved", "denied"
	Code           string
	ExpiresAt      time.Time
}

// Store manages short-lived OAuth2 PKCE codes, Device Flow records, and sandbox auth handoff transactions in memory.
type Store struct {
	mu         sync.Mutex
	codes      map[string]*AuthCode
	devices    map[string]*DeviceRecord // keyed by DeviceCode
	byUser     map[string]*DeviceRecord // keyed by normalized UserCode (no hyphen)
	sandboxTxs map[string]*SandboxAuthTx
}

// NewStore creates a new in-memory OAuth2 session store.
func NewStore() *Store {
	return &Store{
		codes:      make(map[string]*AuthCode),
		devices:    make(map[string]*DeviceRecord),
		byUser:     make(map[string]*DeviceRecord),
		sandboxTxs: make(map[string]*SandboxAuthTx),
	}
}

// ValidateLoopbackRedirectURI allows only http loopback callbacks (127.0.0.1, localhost, [::1]).
func ValidateLoopbackRedirectURI(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return errors.New("redirect_uri is required")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return errors.New("invalid redirect_uri")
	}
	if !strings.EqualFold(u.Scheme, "http") {
		return errors.New("redirect_uri must use http loopback scheme")
	}
	host := strings.ToLower(u.Hostname())
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return errors.New("redirect_uri host must be localhost or 127.0.0.1")
	}
	if u.Port() == "" {
		return errors.New("redirect_uri must specify an explicit loopback port")
	}
	return nil
}

// CreateAuthCode issues a single-use PKCE S256 authorization code for actor.
func (s *Store) CreateAuthCode(clientID, redirectURI, codeChallenge, method, deviceName string, actor auth.Actor) (string, error) {
	cid := strings.TrimSpace(clientID)
	if cid == "" {
		cid = "toolbay-cli"
	}
	if err := ValidateLoopbackRedirectURI(redirectURI); err != nil {
		return "", err
	}
	if !strings.EqualFold(strings.TrimSpace(method), "S256") {
		return "", errors.New("code_challenge_method must be S256")
	}
	challenge := strings.TrimSpace(codeChallenge)
	if len(challenge) < 16 {
		return "", errors.New("invalid code_challenge")
	}
	dev := strings.TrimSpace(deviceName)
	if dev == "" {
		dev = "CLI"
	}

	code, err := randomHex(24)
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()
	s.codes[code] = &AuthCode{
		Code:          code,
		ClientID:      cid,
		RedirectURI:   strings.TrimSpace(redirectURI),
		CodeChallenge: challenge,
		DeviceName:    dev,
		Actor:         actor,
		ExpiresAt:     time.Now().Add(authCodeTTL),
	}
	return code, nil
}

// ConsumeAuthCode validates PKCE verifier and single-use code, deleting it on verification.
func (s *Store) ConsumeAuthCode(code, clientID, redirectURI, codeVerifier string) (*AuthCode, error) {
	c := strings.TrimSpace(code)
	if c == "" {
		return nil, errors.New("invalid_grant: missing code")
	}
	verifier := strings.TrimSpace(codeVerifier)
	if len(verifier) < 32 {
		return nil, errors.New("invalid_grant: invalid code_verifier")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()

	rec, ok := s.codes[c]
	if !ok {
		return nil, errors.New("invalid_grant: unknown or expired code")
	}
	// Single-use regardless of outcome to avoid brute-force or replay.
	delete(s.codes, c)

	if time.Now().After(rec.ExpiresAt) {
		return nil, errors.New("invalid_grant: code expired")
	}
	if clientID != "" && rec.ClientID != strings.TrimSpace(clientID) {
		return nil, errors.New("invalid_grant: client_id mismatch")
	}
	if strings.TrimSpace(redirectURI) != rec.RedirectURI {
		return nil, errors.New("invalid_grant: redirect_uri mismatch")
	}

	sum := sha256.Sum256([]byte(verifier))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	if subtle.ConstantTimeCompare([]byte(computed), []byte(rec.CodeChallenge)) != 1 {
		return nil, errors.New("invalid_grant: code_verifier mismatch")
	}
	return rec, nil
}

// CreateDeviceCode issues a new Device Flow pair (device_code + XXXX-XXXX user_code).
func (s *Store) CreateDeviceCode(clientID, deviceName string) (*DeviceRecord, error) {
	cid := strings.TrimSpace(clientID)
	if cid == "" {
		cid = "toolbay-cli"
	}
	dev := strings.TrimSpace(deviceName)
	if dev == "" {
		dev = "CLI"
	}

	deviceCode, err := randomHex(24)
	if err != nil {
		return nil, err
	}
	userKey, err := randomUserCodeKey()
	if err != nil {
		return nil, err
	}
	formatted := userKey[:4] + "-" + userKey[4:]

	rec := &DeviceRecord{
		DeviceCode: deviceCode,
		UserCode:   formatted,
		ClientID:   cid,
		DeviceName: dev,
		Status:     "pending",
		ExpiresAt:  time.Now().Add(deviceCodeTTL),
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()
	s.devices[deviceCode] = rec
	s.byUser[userKey] = rec
	return cloneDeviceRecord(rec), nil
}

// LookupUserCode retrieves an active device session by user code (case/hyphen insensitive).
func (s *Store) LookupUserCode(userCode string) (*DeviceRecord, error) {
	key := normalizeUserCode(userCode)
	if key == "" {
		return nil, errors.New("请输入有效的授权码")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()
	rec, ok := s.byUser[key]
	if !ok || time.Now().After(rec.ExpiresAt) {
		return nil, errors.New("授权码不存在或已过期")
	}
	return cloneDeviceRecord(rec), nil
}

// ApproveDevice approves or denies a pending device session on behalf of actor.
func (s *Store) ApproveDevice(userCode string, actor auth.Actor, approve bool) (*DeviceRecord, error) {
	key := normalizeUserCode(userCode)
	if key == "" {
		return nil, errors.New("请输入有效的授权码")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()
	rec, ok := s.byUser[key]
	if !ok || time.Now().After(rec.ExpiresAt) {
		return nil, errors.New("授权码不存在或已过期")
	}
	if rec.Status != "pending" {
		return nil, errors.New("该授权码已处理，无法重复使用")
	}
	if approve {
		a := actor
		rec.Actor = &a
		rec.Status = "approved"
	} else {
		rec.Status = "denied"
	}
	return cloneDeviceRecord(rec), nil
}

// PollDeviceCode checks a device_code status. Once approved or denied, deletes the session.
func (s *Store) PollDeviceCode(deviceCode, clientID string) (status string, actor *auth.Actor, deviceName string, err error) {
	dc := strings.TrimSpace(deviceCode)
	if dc == "" {
		return "expired_token", nil, "", errors.New("missing device_code")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()

	rec, ok := s.devices[dc]
	if !ok || time.Now().After(rec.ExpiresAt) {
		return "expired_token", nil, "", errors.New("device code expired or invalid")
	}
	if clientID != "" && rec.ClientID != strings.TrimSpace(clientID) {
		return "access_denied", nil, "", errors.New("client_id mismatch")
	}

	switch rec.Status {
	case "pending":
		return "authorization_pending", nil, rec.DeviceName, nil
	case "denied":
		s.deleteDeviceLocked(rec)
		return "access_denied", nil, rec.DeviceName, nil
	case "approved":
		if rec.Actor == nil {
			s.deleteDeviceLocked(rec)
			return "access_denied", nil, rec.DeviceName, nil
		}
		a := *rec.Actor
		dev := rec.DeviceName
		s.deleteDeviceLocked(rec)
		return "approved", &a, dev, nil
	default:
		return "access_denied", nil, rec.DeviceName, nil
	}
}

func (s *Store) deleteDeviceLocked(rec *DeviceRecord) {
	delete(s.devices, rec.DeviceCode)
	delete(s.byUser, normalizeUserCode(rec.UserCode))
}

// ErrDuplicateSandboxTx indicates that a sandbox auth transaction ID is already registered.
var ErrDuplicateSandboxTx = errors.New("sandbox auth transaction already exists")

// RegisterSandboxAuthTx creates a pending sandbox visitor auth handoff transaction.
func (s *Store) RegisterSandboxAuthTx(txID, pollSecret, slug, origin string) error {
	tid := strings.TrimSpace(txID)
	if len(tid) < 16 || len(tid) > 128 {
		return errors.New("invalid tx_id")
	}
	secret := strings.TrimSpace(pollSecret)
	if len(secret) < 32 {
		return errors.New("invalid poll_secret")
	}
	normSlug := strings.ToLower(strings.TrimSpace(slug))
	if normSlug == "" {
		return errors.New("invalid slug")
	}
	normOrigin := strings.TrimRight(strings.TrimSpace(origin), "/")
	if normOrigin == "" {
		return errors.New("invalid origin")
	}

	sum := sha256.Sum256([]byte(secret))
	secretHash := hex.EncodeToString(sum[:])

	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()
	if _, exists := s.sandboxTxs[tid]; exists {
		return ErrDuplicateSandboxTx
	}
	if len(s.sandboxTxs) >= maxSandboxTxCount {
		return errors.New("too many pending auth transactions")
	}
	s.sandboxTxs[tid] = &SandboxAuthTx{
		TxID:           tid,
		PollSecretHash: secretHash,
		Slug:           normSlug,
		Origin:         normOrigin,
		Status:         "pending",
		ExpiresAt:      time.Now().Add(sandboxTxTTL),
	}
	return nil
}

// CompleteSandboxAuthTx attaches a single-use visitor auth code to a matching pending transaction.
func (s *Store) CompleteSandboxAuthTx(txID, slug, origin, code string) bool {
	tid := strings.TrimSpace(txID)
	normSlug := strings.ToLower(strings.TrimSpace(slug))
	normOrigin := strings.TrimRight(strings.TrimSpace(origin), "/")
	c := strings.TrimSpace(code)
	if tid == "" || normSlug == "" || normOrigin == "" || c == "" {
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()
	rec, ok := s.sandboxTxs[tid]
	if !ok || time.Now().After(rec.ExpiresAt) || rec.Status != "pending" {
		return false
	}
	if rec.Slug != normSlug || !strings.EqualFold(rec.Origin, normOrigin) {
		return false
	}
	rec.Status = "approved"
	rec.Code = c
	return true
}

// DenySandboxAuthTx marks a matching pending sandbox auth transaction as denied.
func (s *Store) DenySandboxAuthTx(txID, slug, origin string) bool {
	tid := strings.TrimSpace(txID)
	normSlug := strings.ToLower(strings.TrimSpace(slug))
	normOrigin := strings.TrimRight(strings.TrimSpace(origin), "/")
	if tid == "" || normSlug == "" || normOrigin == "" {
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()
	rec, ok := s.sandboxTxs[tid]
	if !ok || time.Now().After(rec.ExpiresAt) || rec.Status != "pending" {
		return false
	}
	if rec.Slug != normSlug || !strings.EqualFold(rec.Origin, normOrigin) {
		return false
	}
	rec.Status = "denied"
	return true
}

// PollSandboxAuthTx checks a sandbox auth transaction using its poll_secret.
// Terminal states ("approved" or "denied") delete the transaction on read (single-use).
func (s *Store) PollSandboxAuthTx(txID, pollSecret, slug string) (status string, code string) {
	tid := strings.TrimSpace(txID)
	secret := strings.TrimSpace(pollSecret)
	normSlug := strings.ToLower(strings.TrimSpace(slug))
	if tid == "" || secret == "" || normSlug == "" {
		return "expired", ""
	}
	sum := sha256.Sum256([]byte(secret))
	secretHash := hex.EncodeToString(sum[:])

	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()
	rec, ok := s.sandboxTxs[tid]
	if !ok || time.Now().After(rec.ExpiresAt) {
		return "expired", ""
	}
	if rec.Slug != normSlug {
		return "expired", ""
	}
	if subtle.ConstantTimeCompare([]byte(secretHash), []byte(rec.PollSecretHash)) != 1 {
		return "expired", ""
	}
	switch rec.Status {
	case "pending":
		return "pending", ""
	case "denied":
		delete(s.sandboxTxs, tid)
		return "denied", ""
	case "approved":
		outCode := rec.Code
		delete(s.sandboxTxs, tid)
		return "approved", outCode
	default:
		delete(s.sandboxTxs, tid)
		return "expired", ""
	}
}

func (s *Store) pruneLocked() {
	now := time.Now()
	for k, c := range s.codes {
		if now.After(c.ExpiresAt) {
			delete(s.codes, k)
		}
	}
	for k, d := range s.devices {
		if now.After(d.ExpiresAt) {
			delete(s.devices, k)
			delete(s.byUser, normalizeUserCode(d.UserCode))
		}
	}
	for k, tx := range s.sandboxTxs {
		if now.After(tx.ExpiresAt) {
			delete(s.sandboxTxs, k)
		}
	}
}

func normalizeUserCode(raw string) string {
	cleaned := strings.ToUpper(strings.TrimSpace(raw))
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	if len(cleaned) != 8 {
		return ""
	}
	return cleaned
}

func cloneDeviceRecord(rec *DeviceRecord) *DeviceRecord {
	cp := *rec
	if rec.Actor != nil {
		a := *rec.Actor
		cp.Actor = &a
	}
	return &cp
}

func randomHex(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func randomUserCodeKey() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	out := make([]byte, 8)
	for i, b := range buf {
		out[i] = userCodeChars[int(b)%len(userCodeChars)]
	}
	return string(out), nil
}

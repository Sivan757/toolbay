package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
)

const (
	// Prefix marks ciphertexts produced by this package's AES-256-GCM envelope.
	Prefix      = "enc:v1:"
	keyDomain   = "toolbay-secretbox-v1:"
	nonceLength = 12
)

// Box encrypts and decrypts secrets using AES-256-GCM with a key derived from the platform secret.
type Box struct {
	aead cipher.AEAD
}

// DeriveKey derives the deterministic 32-byte AES-256 key per ADR-0002 §4.2:
// key = SHA256("toolbay-secretbox-v1:" + secret).
func DeriveKey(secret string) [32]byte {
	return sha256.Sum256([]byte(keyDomain + secret))
}

// New constructs a Box from the ToolBay secret.
func New(secret string) (*Box, error) {
	if secret == "" {
		return nil, errors.New("secretbox: secret must not be empty")
	}
	key := DeriveKey(secret)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// IsEncrypted reports whether value carries the secretbox ciphertext prefix.
func IsEncrypted(value string) bool {
	return strings.HasPrefix(strings.TrimSpace(value), Prefix)
}

// Encrypt encrypts plaintext bytes and returns "enc:v1:" + base64.RawStdEncoding(nonce || ciphertext || tag).
func (b *Box) Encrypt(plaintext []byte) (string, error) {
	if b == nil || b.aead == nil {
		return "", errors.New("secretbox: uninitialized box")
	}
	nonce := make([]byte, nonceLength)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := b.aead.Seal(nonce, nonce, plaintext, nil)
	return Prefix + base64.RawStdEncoding.EncodeToString(sealed), nil
}

// EncryptString encrypts a UTF-8 string into the enc:v1: format.
func (b *Box) EncryptString(plaintext string) (string, error) {
	return b.Encrypt([]byte(plaintext))
}

// EncryptJSON marshals v to JSON and seals it into an enc:v1: envelope.
func (b *Box) EncryptJSON(v any) (string, error) {
	if b == nil || b.aead == nil {
		return "", errors.New("secretbox: uninitialized box")
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("secretbox: marshal json: %w", err)
	}
	return b.Encrypt(raw)
}

// Decrypt decrypts an enc:v1: ciphertext and returns the original plaintext bytes.
func (b *Box) Decrypt(encoded string) ([]byte, error) {
	if b == nil || b.aead == nil {
		return nil, errors.New("secretbox: uninitialized box")
	}
	trimmed := strings.TrimSpace(encoded)
	if !strings.HasPrefix(trimmed, Prefix) {
		return nil, errors.New("secretbox: missing enc:v1: prefix")
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(trimmed, Prefix))
	if err != nil {
		return nil, errors.New("secretbox: invalid base64 ciphertext")
	}
	minLen := nonceLength + b.aead.Overhead()
	if len(raw) < minLen {
		return nil, errors.New("secretbox: ciphertext too short")
	}
	nonce := raw[:nonceLength]
	ciphertext := raw[nonceLength:]
	plain, err := b.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, errors.New("secretbox: decryption failed")
	}
	return plain, nil
}

// DecryptString decrypts an enc:v1: ciphertext into a string.
func (b *Box) DecryptString(encoded string) (string, error) {
	plain, err := b.Decrypt(encoded)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// DecryptJSON opens an enc:v1: envelope and unmarshals the JSON payload into dst.
func (b *Box) DecryptJSON(encoded string, dst any) error {
	plain, err := b.Decrypt(encoded)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(plain, dst); err != nil {
		return fmt.Errorf("secretbox: unmarshal json: %w", err)
	}
	return nil
}

// EncryptString is a convenience helper that derives a Box from secret and encrypts plaintext.
func EncryptString(secret, plaintext string) (string, error) {
	box, err := New(secret)
	if err != nil {
		return "", err
	}
	return box.EncryptString(plaintext)
}

// DecryptString is a convenience helper that derives a Box from secret and decrypts encoded.
func DecryptString(secret, encoded string) (string, error) {
	box, err := New(secret)
	if err != nil {
		return "", err
	}
	return box.DecryptString(encoded)
}

// MaskTail masks all characters except the trailing keepLast runes.
func MaskTail(raw string, keepLast int) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	runes := []rune(trimmed)
	if keepLast <= 0 || len(runes) <= keepLast {
		return "••••"
	}
	return "••••" + string(runes[len(runes)-keepLast:])
}

// MaskSecret returns a masked preview ("••••" + last4) without leaking full secret material.
func MaskSecret(raw string) string {
	return MaskTail(raw, 4)
}

// MaskURL masks the path/token tail of a URL while keeping scheme and host visible.
func MaskURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "••••"
	}
	return u.Scheme + "://" + u.Host + "/••••"
}

// MaskFeishuWebhookURL preserves the Feishu hook prefix and masks the token tail.
// Example: "https://open.feishu.cn/open-apis/bot/v2/hook/••••a1b2".
func MaskFeishuWebhookURL(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "••••"
	}
	path := strings.TrimRight(u.Path, "/")
	idx := strings.LastIndex(path, "/")
	if idx < 0 || idx == len(path)-1 {
		return u.Scheme + "://" + u.Host + "/••••"
	}
	prefix := path[:idx+1]
	token := path[idx+1:]
	return u.Scheme + "://" + u.Host + prefix + MaskTail(token, 4)
}

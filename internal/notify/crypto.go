package notify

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
	secretBoxPrefix    = "enc:v1:"
	secretBoxKeyDomain = "toolbay-secretbox-v1:"
)

// SecretBox encrypts and decrypts sensitive configuration blobs using AES-256-GCM.
// Wire format ("enc:v1:" + base64.RawStdEncoding(nonce_12B || ciphertext || tag_16B))
// and key derivation SHA256("toolbay-secretbox-v1:" + secret) are byte-compatible with internal/secretbox.
type SecretBox struct {
	key [32]byte
}

// NewSecretBox derives a 32-byte AES-256 key from the application secret.
func NewSecretBox(secret string) *SecretBox {
	sum := sha256.Sum256([]byte(secretBoxKeyDomain + secret))
	return &SecretBox{key: sum}
}

// IsEncrypted reports whether value uses the enc:v1: wire format.
func IsEncrypted(value string) bool {
	return strings.HasPrefix(value, secretBoxPrefix)
}

// Encrypt seals plaintext into the enc:v1: AES-256-GCM envelope.
func (b *SecretBox) Encrypt(plaintext []byte) (string, error) {
	if b == nil {
		return "", errors.New("secretbox is nil")
	}
	block, err := aes.NewCipher(b.key[:])
	if err != nil {
		return "", fmt.Errorf("init cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("init gcm: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	sealed := gcm.Seal(nonce, nonce, plaintext, nil)
	return secretBoxPrefix + base64.RawStdEncoding.EncodeToString(sealed), nil
}

// EncryptString seals a UTF-8 string into the enc:v1: AES-256-GCM envelope.
func (b *SecretBox) EncryptString(plaintext string) (string, error) {
	return b.Encrypt([]byte(plaintext))
}

// EncryptJSON marshals v to JSON and seals it into an enc:v1: envelope.
func (b *SecretBox) EncryptJSON(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("marshal secret config: %w", err)
	}
	return b.Encrypt(raw)
}

// Decrypt opens an enc:v1: AES-256-GCM envelope and returns the plaintext bytes.
func (b *SecretBox) Decrypt(encoded string) ([]byte, error) {
	if b == nil {
		return nil, errors.New("secretbox is nil")
	}
	trimmed := strings.TrimSpace(encoded)
	if !strings.HasPrefix(trimmed, secretBoxPrefix) {
		return nil, errors.New("invalid ciphertext prefix")
	}
	payload := strings.TrimPrefix(trimmed, secretBoxPrefix)
	raw, err := base64.RawStdEncoding.DecodeString(payload)
	if err != nil {
		return nil, fmt.Errorf("decode ciphertext: %w", err)
	}
	block, err := aes.NewCipher(b.key[:])
	if err != nil {
		return nil, fmt.Errorf("init cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("init gcm: %w", err)
	}
	nonceSize := gcm.NonceSize()
	if len(raw) < nonceSize+gcm.Overhead() {
		return nil, errors.New("ciphertext too short")
	}
	nonce, ciphertext := raw[:nonceSize], raw[nonceSize:]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("decrypt ciphertext: %w", err)
	}
	return plain, nil
}

// DecryptString opens an enc:v1: envelope and returns the UTF-8 string.
func (b *SecretBox) DecryptString(encoded string) (string, error) {
	plain, err := b.Decrypt(encoded)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// DecryptJSON opens an enc:v1: envelope and unmarshals the JSON into dst.
func (b *SecretBox) DecryptJSON(encoded string, dst any) error {
	plain, err := b.Decrypt(encoded)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(plain, dst); err != nil {
		return fmt.Errorf("unmarshal secret config: %w", err)
	}
	return nil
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

// MaskGenericWebhookURL hides path, query, and credentials behind scheme://host/••••.
func MaskGenericWebhookURL(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "••••"
	}
	return u.Scheme + "://" + u.Host + "/••••"
}

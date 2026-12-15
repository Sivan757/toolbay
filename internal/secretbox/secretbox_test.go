package secretbox

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestSecretBoxRoundTripAndFormat(t *testing.T) {
	box, err := New("super-secret-toolbay-key-1234567890")
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	plain := "feishu-client-secret-value-xyz9"
	enc1, err := box.EncryptString(plain)
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}
	enc2, err := box.EncryptString(plain)
	if err != nil {
		t.Fatalf("EncryptString second: %v", err)
	}

	if !IsEncrypted(enc1) {
		t.Fatalf("expected enc:v1: prefix, got %q", enc1)
	}
	if enc1 == enc2 {
		t.Fatal("expected random nonce to produce distinct ciphertexts")
	}
	if strings.Contains(enc1, plain) {
		t.Fatal("ciphertext must not contain plaintext")
	}

	// Verify RawStdEncoding envelope structure: nonce(12) + plaintext + tag(16).
	decoded, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(enc1, Prefix))
	if err != nil {
		t.Fatalf("expected valid RawStdEncoding payload: %v", err)
	}
	if len(decoded) != 12+len(plain)+16 {
		t.Fatalf("expected %d envelope bytes, got %d", 12+len(plain)+16, len(decoded))
	}

	got, err := box.DecryptString(enc1)
	if err != nil {
		t.Fatalf("DecryptString: %v", err)
	}
	if got != plain {
		t.Fatalf("round-trip mismatch: got %q want %q", got, plain)
	}

	// Empty plaintext round-trip.
	emptyEnc, err := box.Encrypt([]byte{})
	if err != nil {
		t.Fatalf("encrypt empty: %v", err)
	}
	emptyDec, err := box.Decrypt(emptyEnc)
	if err != nil {
		t.Fatalf("decrypt empty: %v", err)
	}
	if !bytes.Equal(emptyDec, []byte{}) {
		t.Fatalf("expected empty bytes, got %q", emptyDec)
	}
}

func TestSecretBoxRejectionCases(t *testing.T) {
	if _, err := New(""); err == nil {
		t.Fatal("expected empty secret to fail")
	}

	boxA, _ := New("secret-A")
	boxB, _ := New("secret-B")

	enc, err := boxA.EncryptString("top-secret")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}

	if _, err := boxB.DecryptString(enc); err == nil {
		t.Fatal("expected wrong key decryption to fail")
	}

	// Tampered last byte must fail GCM authentication.
	raw, _ := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(enc, Prefix))
	raw[len(raw)-1] ^= 0xff
	tampered := Prefix + base64.RawStdEncoding.EncodeToString(raw)
	if _, err := boxA.DecryptString(tampered); err == nil {
		t.Fatal("expected tampered ciphertext to fail")
	}

	if _, err := boxA.DecryptString("plain-not-encrypted"); err == nil {
		t.Fatal("expected missing prefix to fail")
	}
	if _, err := boxA.DecryptString(Prefix + "short"); err == nil {
		t.Fatal("expected short ciphertext to fail")
	}
}

func TestMaskHelpers(t *testing.T) {
	if got := MaskSecret(""); got != "" {
		t.Fatalf("expected empty mask, got %q", got)
	}
	if got := MaskSecret("abc"); got != "••••" {
		t.Fatalf("expected •••• for short secret, got %q", got)
	}
	if got := MaskSecret("client_secret_9876"); got != "••••9876" {
		t.Fatalf("expected ••••9876, got %q", got)
	}
	if got := MaskURL("https://open.feishu.cn/open-apis/bot/v2/hook/secret-token"); got != "https://open.feishu.cn/••••" {
		t.Fatalf("unexpected masked URL: %q", got)
	}
}

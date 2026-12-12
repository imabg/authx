package secret

import (
	"encoding/base64"
	"strings"
	"testing"
)

const testKeyHex = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"

func TestDecryptRejectsTruncatedNonce(t *testing.T) {
	box, err := NewBox(testKeyHex)
	if err != nil {
		t.Fatalf("NewBox: %v", err)
	}
	short := prefix + base64.StdEncoding.EncodeToString(make([]byte, 11))
	if _, err := box.Decrypt(short); err == nil || !strings.Contains(err.Error(), "too short") {
		t.Fatalf("11-byte ciphertext error = %v, want too short", err)
	}
	exactNonce := prefix + base64.StdEncoding.EncodeToString(make([]byte, 12))
	_, err = box.Decrypt(exactNonce)
	if err == nil {
		t.Fatal("expected authentication failure for empty body")
	}
	if strings.Contains(err.Error(), "too short") {
		t.Fatalf("12-byte ciphertext should reach authentication, got %v", err)
	}
}

func TestParseKeyRequiresExactly32Bytes(t *testing.T) {
	// 32 hex characters decode to 16 bytes, which is not a valid AES-256 key.
	if _, err := NewBox("00112233445566778899aabbccddeeff"); err == nil {
		t.Fatal("expected error for 16-byte hex key")
	}
	// Base64 of 16 bytes is also not a valid AES-256 key.
	key16 := base64.StdEncoding.EncodeToString(make([]byte, 16))
	if _, err := NewBox(key16); err == nil {
		t.Fatal("expected error for 16-byte base64 key")
	}
}

func TestNewBoxAcceptsBase64Key(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	box, err := NewBox(key)
	if err != nil {
		t.Fatalf("NewBox(base64 32-byte key): %v", err)
	}
	ct, err := box.Encrypt("round-trip")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if got, err := box.Decrypt(ct); err != nil || got != "round-trip" {
		t.Fatalf("Decrypt = %q, %v", got, err)
	}
}

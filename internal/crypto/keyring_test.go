package crypto

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func newTestKeyring(t *testing.T) *Keyring {
	t.Helper()

	key := bytes.Repeat([]byte{0x42}, keySize)
	ring, err := NewKeyring(base64.StdEncoding.EncodeToString(key))
	if err != nil {
		t.Fatalf("NewKeyring: %v", err)
	}
	return ring
}

func TestKeyring_RoundTrip(t *testing.T) {
	ring := newTestKeyring(t)
	aad := []byte("client:42:secret:api_key")

	ciphertext, version, err := ring.Encrypt([]byte("super-secret"), aad)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if version != currentKeyVersion {
		t.Fatalf("key version = %d, want %d", version, currentKeyVersion)
	}

	plaintext, err := ring.Decrypt(ciphertext, version, aad)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if string(plaintext) != "super-secret" {
		t.Fatalf("plaintext = %q, want %q", plaintext, "super-secret")
	}
}

func TestKeyring_WrongAADFails(t *testing.T) {
	ring := newTestKeyring(t)

	ciphertext, version, err := ring.Encrypt([]byte("secret"), []byte("row-1"))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	if _, err := ring.Decrypt(ciphertext, version, []byte("row-2")); err == nil {
		t.Fatal("Decrypt with wrong aad succeeded, want error")
	}
}

func TestKeyring_TamperedCiphertextFails(t *testing.T) {
	ring := newTestKeyring(t)

	ciphertext, version, err := ring.Encrypt([]byte("secret"), []byte("row"))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	ciphertext[len(ciphertext)-1] ^= 0xff

	if _, err := ring.Decrypt(ciphertext, version, []byte("row")); err == nil {
		t.Fatal("Decrypt of tampered ciphertext succeeded, want error")
	}
}

func TestKeyring_UnknownKeyVersionFails(t *testing.T) {
	ring := newTestKeyring(t)

	ciphertext, _, err := ring.Encrypt([]byte("secret"), nil)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	if _, err := ring.Decrypt(ciphertext, 99, nil); err == nil {
		t.Fatal("Decrypt with unknown key version succeeded, want error")
	}
}

func TestNewKeyring_RejectsWrongKeyLength(t *testing.T) {
	cases := []struct {
		name string
		size int
	}{
		{name: "too short", size: keySize - 1},
		{name: "too long", size: keySize + 1},
		{name: "empty", size: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			encoded := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x01}, tc.size))
			if _, err := NewKeyring(encoded); err == nil {
				t.Fatalf("NewKeyring accepted %d-byte key, want error", tc.size)
			}
		})
	}
}

func TestNewKeyring_RejectsInvalidBase64(t *testing.T) {
	if _, err := NewKeyring("not valid base64!!!"); err == nil {
		t.Fatal("NewKeyring accepted invalid base64, want error")
	}
}

func TestKeyring_EncryptionsDiffer(t *testing.T) {
	ring := newTestKeyring(t)
	aad := []byte("row")

	first, _, err := ring.Encrypt([]byte("same text"), aad)
	if err != nil {
		t.Fatalf("Encrypt first: %v", err)
	}
	second, _, err := ring.Encrypt([]byte("same text"), aad)
	if err != nil {
		t.Fatalf("Encrypt second: %v", err)
	}

	if bytes.Equal(first, second) {
		t.Fatal("two encryptions of the same plaintext are identical, want distinct nonces")
	}
}

func TestRandomToken_LengthAndUniqueness(t *testing.T) {
	const n = 32

	token, err := RandomToken(n)
	if err != nil {
		t.Fatalf("RandomToken: %v", err)
	}
	wantLen := base64.RawURLEncoding.EncodedLen(n)
	if len(token) != wantLen {
		t.Fatalf("token length = %d, want %d", len(token), wantLen)
	}
	if strings.ContainsAny(token, "=+/") {
		t.Fatalf("token %q is not raw base64url", token)
	}

	seen := make(map[string]bool, 100)
	for i := 0; i < 100; i++ {
		tok, err := RandomToken(n)
		if err != nil {
			t.Fatalf("RandomToken: %v", err)
		}
		if seen[tok] {
			t.Fatalf("duplicate token generated: %q", tok)
		}
		seen[tok] = true
	}
}

func TestRandomToken_ZeroLength(t *testing.T) {
	token, err := RandomToken(0)
	if err != nil {
		t.Fatalf("RandomToken(0): %v", err)
	}
	if token != "" {
		t.Fatalf("token = %q, want empty string", token)
	}
}

func TestRandomToken_NegativeLengthFails(t *testing.T) {
	if _, err := RandomToken(-1); err == nil {
		t.Fatal("RandomToken(-1) succeeded, want error")
	}
}

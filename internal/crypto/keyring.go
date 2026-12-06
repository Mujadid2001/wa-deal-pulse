package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
)

const (
	currentKeyVersion = 1
	keySize           = 32
	nonceSize         = 12
)

type Keyring struct {
	keys    map[int][]byte
	current int
}

func NewKeyring(masterKeyB64 string) (*Keyring, error) {
	key, err := base64.StdEncoding.DecodeString(masterKeyB64)
	if err != nil {
		return nil, fmt.Errorf("decode master key: %w", err)
	}
	if len(key) != keySize {
		return nil, fmt.Errorf("master key must decode to exactly %d bytes, got %d", keySize, len(key))
	}

	return &Keyring{
		keys:    map[int][]byte{currentKeyVersion: key},
		current: currentKeyVersion,
	}, nil
}

func (k *Keyring) Encrypt(plaintext, aad []byte) ([]byte, int, error) {
	key, ok := k.keys[k.current]
	if !ok {
		return nil, 0, fmt.Errorf("encryption key version %d not found", k.current)
	}

	gcm, err := newGCM(key)
	if err != nil {
		return nil, 0, err
	}

	nonce := make([]byte, nonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, 0, fmt.Errorf("generate nonce: %w", err)
	}

	ciphertext := make([]byte, 0, nonceSize+len(plaintext)+gcm.Overhead())
	ciphertext = append(ciphertext, nonce...)
	ciphertext = gcm.Seal(ciphertext, nonce, plaintext, aad)

	return ciphertext, k.current, nil
}

func (k *Keyring) Decrypt(ciphertext []byte, keyVersion int, aad []byte) ([]byte, error) {
	key, ok := k.keys[keyVersion]
	if !ok {
		return nil, fmt.Errorf("encryption key version %d not found", keyVersion)
	}

	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}

	if len(ciphertext) < nonceSize {
		return nil, fmt.Errorf("ciphertext too short: %d bytes", len(ciphertext))
	}

	nonce := ciphertext[:nonceSize]
	sealed := ciphertext[nonceSize:]

	plaintext, err := gcm.Open(nil, nonce, sealed, aad)
	if err != nil {
		return nil, fmt.Errorf("decrypt ciphertext: %w", err)
	}

	return plaintext, nil
}

func RandomToken(n int) (string, error) {
	if n < 0 {
		return "", fmt.Errorf("token size must not be negative, got %d", n)
	}

	buf := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create AES cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create GCM: %w", err)
	}
	return gcm, nil
}

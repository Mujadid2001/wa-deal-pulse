package store

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"testing"

	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/google/uuid"
)

func newTestKeyring(t *testing.T) *crypto.Keyring {
	t.Helper()

	key := bytes.Repeat([]byte{0x11}, 32)
	kr, err := crypto.NewKeyring(base64.StdEncoding.EncodeToString(key))
	if err != nil {
		t.Fatalf("new keyring: %v", err)
	}
	return kr
}

func TestSaveAndGetSecret(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	kr := newTestKeyring(t)

	const plaintext = "super-secret-token"
	if err := SaveSecret(ctx, db.Pool, kr, client.ID, SecretWAToken, plaintext); err != nil {
		t.Fatalf("save secret: %v", err)
	}

	got, err := GetSecret(ctx, db.Pool, kr, client.ID, SecretWAToken)
	if err != nil {
		t.Fatalf("get secret: %v", err)
	}
	if got != plaintext {
		t.Fatalf("secret = %q, want %q", got, plaintext)
	}

	var ciphertext []byte
	var keyVersion int
	if err := db.Pool.QueryRow(ctx,
		`SELECT ciphertext, key_version FROM client_secrets WHERE client_id = $1 AND kind = $2`,
		client.ID, SecretWAToken).Scan(&ciphertext, &keyVersion); err != nil {
		t.Fatalf("read ciphertext: %v", err)
	}
	if bytes.Equal(ciphertext, []byte(plaintext)) {
		t.Fatal("stored ciphertext equals plaintext")
	}
	if keyVersion != 1 {
		t.Errorf("key_version = %d, want 1", keyVersion)
	}
}

func TestListSecretKinds(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	kr := newTestKeyring(t)

	if err := SaveSecret(ctx, db.Pool, kr, client.ID, SecretWAToken, "token"); err != nil {
		t.Fatalf("save token: %v", err)
	}
	if err := SaveSecret(ctx, db.Pool, kr, client.ID, SecretLLMKey, "key"); err != nil {
		t.Fatalf("save key: %v", err)
	}

	kinds, err := ListSecretKinds(ctx, db.Pool, client.ID)
	if err != nil {
		t.Fatalf("list secret kinds: %v", err)
	}
	if !kinds[SecretWAToken] || !kinds[SecretLLMKey] {
		t.Errorf("kinds = %v, want token and llm key", kinds)
	}
	if kinds[SecretWAAppSecret] {
		t.Error("app secret reported as set")
	}

	other, err := ListSecretKinds(ctx, db.Pool, uuid.New())
	if err != nil {
		t.Fatalf("list other secret kinds: %v", err)
	}
	if len(other) != 0 {
		t.Errorf("other client kinds = %v, want empty", other)
	}
}

func TestSaveSecretUpsert(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	kr := newTestKeyring(t)

	if err := SaveSecret(ctx, db.Pool, kr, client.ID, SecretLLMKey, "first"); err != nil {
		t.Fatalf("save first secret: %v", err)
	}
	if err := SaveSecret(ctx, db.Pool, kr, client.ID, SecretLLMKey, "second"); err != nil {
		t.Fatalf("save second secret: %v", err)
	}

	got, err := GetSecret(ctx, db.Pool, kr, client.ID, SecretLLMKey)
	if err != nil {
		t.Fatalf("get secret: %v", err)
	}
	if got != "second" {
		t.Fatalf("secret = %q, want second", got)
	}
}

func TestSaveSecretRejectsUnknownKind(t *testing.T) {
	db := newTestDB(t)
	client := createTestClient(t, db)
	kr := newTestKeyring(t)

	err := SaveSecret(context.Background(), db.Pool, kr, client.ID, "bogus", "value")
	if err == nil {
		t.Fatal("expected error for unknown secret kind")
	}
}

func TestGetSecretNotFound(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	kr := newTestKeyring(t)

	if _, err := GetSecret(ctx, db.Pool, kr, client.ID, SecretWAAppSecret); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestGetSecretWrongClientFails(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	kr := newTestKeyring(t)

	if err := SaveSecret(ctx, db.Pool, kr, client.ID, SecretWAToken, "value"); err != nil {
		t.Fatalf("save secret: %v", err)
	}

	if _, err := GetSecret(ctx, db.Pool, kr, uuid.New(), SecretWAToken); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

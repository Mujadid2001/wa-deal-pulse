package store

import (
	"context"
	"fmt"

	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/google/uuid"
)

const (
	SecretWAToken     = "wa_token"
	SecretWAAppSecret = "wa_app_secret"
	SecretLLMKey      = "llm_key"
)

func validSecretKind(kind string) bool {
	switch kind {
	case SecretWAToken, SecretWAAppSecret, SecretLLMKey:
		return true
	default:
		return false
	}
}

func secretAAD(clientID uuid.UUID, kind string) []byte {
	return []byte(clientID.String() + ":" + kind)
}

func SaveSecret(ctx context.Context, q Querier, kr *crypto.Keyring, clientID uuid.UUID, kind, plaintext string) error {
	if !validSecretKind(kind) {
		return fmt.Errorf("unknown secret kind %q", kind)
	}

	ciphertext, keyVersion, err := kr.Encrypt([]byte(plaintext), secretAAD(clientID, kind))
	if err != nil {
		return fmt.Errorf("encrypt secret: %w", err)
	}

	_, err = q.Exec(ctx,
		`INSERT INTO client_secrets (client_id, kind, ciphertext, key_version)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (client_id, kind) DO UPDATE SET
			ciphertext = EXCLUDED.ciphertext,
			key_version = EXCLUDED.key_version,
			updated_at = now()`,
		clientID, kind, ciphertext, keyVersion,
	)
	if err != nil {
		return fmt.Errorf("save secret: %w", err)
	}

	return nil
}

func ListSecretKinds(ctx context.Context, q Querier, clientID uuid.UUID) (map[string]bool, error) {
	rows, err := q.Query(ctx,
		`SELECT kind FROM client_secrets WHERE client_id = $1`, clientID)
	if err != nil {
		return nil, fmt.Errorf("list secret kinds: %w", err)
	}
	defer rows.Close()

	kinds := make(map[string]bool)
	for rows.Next() {
		var kind string
		if err := rows.Scan(&kind); err != nil {
			return nil, fmt.Errorf("scan secret kind: %w", err)
		}
		kinds[kind] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list secret kinds: %w", err)
	}

	return kinds, nil
}

func GetSecret(ctx context.Context, q Querier, kr *crypto.Keyring, clientID uuid.UUID, kind string) (string, error) {
	var ciphertext []byte
	var keyVersion int

	err := q.QueryRow(ctx,
		`SELECT ciphertext, key_version FROM client_secrets WHERE client_id = $1 AND kind = $2`,
		clientID, kind,
	).Scan(&ciphertext, &keyVersion)
	if err != nil {
		return "", mapNoRows(err)
	}

	plaintext, err := kr.Decrypt(ciphertext, keyVersion, secretAAD(clientID, kind))
	if err != nil {
		return "", fmt.Errorf("decrypt secret: %w", err)
	}

	return string(plaintext), nil
}

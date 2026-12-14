package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type AuditEvent struct {
	ID        uuid.UUID
	ClientID  uuid.UUID
	Type      string
	Payload   json.RawMessage
	CreatedAt time.Time
}

func InsertAuditEvent(ctx context.Context, q Querier, clientID uuid.UUID, eventType string, payload any) error {
	payloadBytes := []byte("{}")
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("marshal audit payload: %w", err)
		}
		payloadBytes = encoded
	}

	if _, err := q.Exec(ctx,
		`INSERT INTO audit_events (client_id, type, payload) VALUES ($1, $2, $3::jsonb)`,
		clientID, eventType, string(payloadBytes)); err != nil {
		return fmt.Errorf("insert audit event: %w", err)
	}
	return nil
}

func LatestAuditEvent(ctx context.Context, q Querier, clientID uuid.UUID, eventType, matchPayloadKey, matchPayloadValue string) (*AuditEvent, error) {
	var event AuditEvent
	err := q.QueryRow(ctx,
		`SELECT id, client_id, type, payload, created_at FROM audit_events
		 WHERE client_id = $1 AND type = $2
		   AND ($3 = '' OR payload->>$3 = $4)
		 ORDER BY created_at DESC, id DESC
		 LIMIT 1`,
		clientID, eventType, matchPayloadKey, matchPayloadValue,
	).Scan(&event.ID, &event.ClientID, &event.Type, &event.Payload, &event.CreatedAt)
	if err != nil {
		return nil, mapNoRows(err)
	}
	return &event, nil
}

func InsertSyncLog(ctx context.Context, q Querier, clientID, leadID uuid.UUID, target, status string, attempts int, errText string) error {
	if attempts <= 0 {
		attempts = 1
	}

	tag, err := q.Exec(ctx,
		`INSERT INTO sync_logs (lead_id, target, status, attempts, error)
		 SELECT id, $3, $4, $5, NULLIF($6, '')
		 FROM leads WHERE id = $2 AND client_id = $1`,
		clientID, leadID, target, status, attempts, errText)
	if err != nil {
		return fmt.Errorf("insert sync log: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

package store

import (
	"context"
	"errors"
	"testing"
)

func TestInsertAndLatestAuditEvent(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)

	if err := InsertAuditEvent(ctx, db.Pool, client.ID, "takeover_lock", map[string]string{
		"conversation_id": "conv-1",
	}); err != nil {
		t.Fatalf("insert audit event: %v", err)
	}

	event, err := LatestAuditEvent(ctx, db.Pool, client.ID, "takeover_lock", "conversation_id", "conv-1")
	if err != nil {
		t.Fatalf("latest audit event: %v", err)
	}
	if event.Type != "takeover_lock" {
		t.Errorf("type = %q, want takeover_lock", event.Type)
	}
	if event.Payload == nil {
		t.Error("payload is nil")
	}

	if err := InsertAuditEvent(ctx, db.Pool, client.ID, "takeover_lock", map[string]string{
		"conversation_id": "conv-2",
	}); err != nil {
		t.Fatalf("insert second audit event: %v", err)
	}

	event, err = LatestAuditEvent(ctx, db.Pool, client.ID, "takeover_lock", "conversation_id", "conv-2")
	if err != nil {
		t.Fatalf("latest audit event for conv-2: %v", err)
	}
	if event.ID == [16]byte{} {
		t.Error("expected audit event id")
	}

	if _, err := LatestAuditEvent(ctx, db.Pool, client.ID, "takeover_lock", "conversation_id", "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestInsertAuditEventNilPayload(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)

	if err := InsertAuditEvent(ctx, db.Pool, client.ID, "no_payload", nil); err != nil {
		t.Fatalf("insert audit event with nil payload: %v", err)
	}

	event, err := LatestAuditEvent(ctx, db.Pool, client.ID, "no_payload", "", "")
	if err != nil {
		t.Fatalf("latest audit event: %v", err)
	}
	if string(event.Payload) != "{}" {
		t.Errorf("payload = %s, want {}", event.Payload)
	}
}

func TestInsertSyncLog(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-sync-1")
	lead := createTestLead(t, db, client.ID, number.ID, "+9000001")

	if err := InsertSyncLog(ctx, db.Pool, lead.ClientID, lead.ID, "sheets", "failed", 2, "boom"); err != nil {
		t.Fatalf("insert sync log: %v", err)
	}
	if err := InsertSyncLog(ctx, db.Pool, lead.ClientID, lead.ID, "crm", "ok", 0, ""); err != nil {
		t.Fatalf("insert sync log with defaults: %v", err)
	}

	var target, status string
	var attempts int
	var errText *string
	if err := db.Pool.QueryRow(ctx,
		`SELECT target, status, attempts, error FROM sync_logs WHERE lead_id = $1 ORDER BY created_at, id LIMIT 1`,
		lead.ID).Scan(&target, &status, &attempts, &errText); err != nil {
		t.Fatalf("read sync log: %v", err)
	}
	if target != "sheets" || status != "failed" || attempts != 2 {
		t.Errorf("sync log = %s/%s/%d, want sheets/failed/2", target, status, attempts)
	}
	if errText == nil || *errText != "boom" {
		t.Errorf("error = %v, want boom", errText)
	}

	var secondAttempts int
	var secondErr *string
	if err := db.Pool.QueryRow(ctx,
		`SELECT attempts, error FROM sync_logs WHERE lead_id = $1 AND target = 'crm'`,
		lead.ID).Scan(&secondAttempts, &secondErr); err != nil {
		t.Fatalf("read crm sync log: %v", err)
	}
	if secondAttempts != 1 {
		t.Errorf("attempts = %d, want default 1", secondAttempts)
	}
	if secondErr != nil {
		t.Errorf("error = %v, want NULL", secondErr)
	}
}

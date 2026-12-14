package store

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
)

const testDBLockKey int64 = 0x77615f74657374

func newTestDB(t *testing.T) *DB {
	t.Helper()

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	db, err := Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(db.Close)

	lockTestDB(t, db)

	if err := Migrate(ctx, url); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	if _, err := db.Pool.Exec(ctx,
		`TRUNCATE clients, whatsapp_numbers, client_secrets, knowledge_bases,
			leads, conversations, messages, follow_ups, sync_logs, audit_events
		 RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	return db
}

func lockTestDB(t *testing.T, db *DB) {
	t.Helper()

	ctx := context.Background()
	conn, err := db.Pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire test lock connection: %v", err)
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, testDBLockKey); err != nil {
		conn.Release()
		t.Fatalf("lock test database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, testDBLockKey); err != nil {
			t.Errorf("unlock test database: %v", err)
		}
		conn.Release()
	})
}

func createTestClient(t *testing.T, db *DB) *Client {
	t.Helper()

	c := &Client{Name: "Test Client"}
	if err := CreateClient(context.Background(), db.Pool, c); err != nil {
		t.Fatalf("create client: %v", err)
	}
	return c
}

func strPtr(s string) *string {
	return &s
}

func createTestNumber(t *testing.T, db *DB, clientID uuid.UUID, phoneNumberID string) *Number {
	t.Helper()

	n := &Number{ClientID: clientID, PhoneNumberID: phoneNumberID}
	if err := CreateNumber(context.Background(), db.Pool, n); err != nil {
		t.Fatalf("create number: %v", err)
	}
	return n
}

func createTestLead(t *testing.T, db *DB, clientID, numberID uuid.UUID, phone string) Lead {
	t.Helper()

	l, _, err := UpsertLeadByPhone(context.Background(), db.Pool, clientID, numberID, phone, "Test Lead")
	if err != nil {
		t.Fatalf("create lead: %v", err)
	}
	return l
}

func createTestConversation(t *testing.T, db *DB, clientID, leadID uuid.UUID) Conversation {
	t.Helper()

	c, err := GetOrCreateConversation(context.Background(), db.Pool, clientID, leadID)
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	return c
}

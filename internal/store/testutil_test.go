package store

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
)

func newTestDB(t *testing.T) *DB {
	t.Helper()

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	if err := Migrate(ctx, url); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	db, err := Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(db.Close)

	if _, err := db.Pool.Exec(ctx,
		`TRUNCATE clients, whatsapp_numbers, client_secrets, knowledge_bases,
			leads, conversations, messages, follow_ups, sync_logs, audit_events
		 RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	return db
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

func createTestConversation(t *testing.T, db *DB, leadID uuid.UUID) Conversation {
	t.Helper()

	c, err := GetOrCreateConversation(context.Background(), db.Pool, leadID)
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	return c
}

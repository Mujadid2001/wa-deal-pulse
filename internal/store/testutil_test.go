package store

import (
	"context"
	"os"
	"testing"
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

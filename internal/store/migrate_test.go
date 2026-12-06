package store

import (
	"context"
	"testing"
)

func TestMigrationsCreateTables(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	tables := []string{
		"clients",
		"whatsapp_numbers",
		"client_secrets",
		"knowledge_bases",
		"leads",
		"conversations",
		"messages",
		"follow_ups",
		"sync_logs",
		"audit_events",
		"river_job",
		"river_migration",
		"river_queue",
		"river_notification",
	}

	for _, table := range tables {
		var exists bool
		err := db.Pool.QueryRow(ctx,
			`SELECT EXISTS (
				SELECT 1 FROM information_schema.tables
				WHERE table_schema = 'public' AND table_name = $1
			)`, table).Scan(&exists)
		if err != nil {
			t.Fatalf("check table %s: %v", table, err)
		}
		if !exists {
			t.Errorf("table %s does not exist", table)
		}
	}
}

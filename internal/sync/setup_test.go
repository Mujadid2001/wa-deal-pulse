package sync

import (
	"context"
	"os"
	"testing"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

const testDBLockKey int64 = 0x77615f74657374

type fixture struct {
	client store.Client
	number store.Number
	lead   *store.Lead
}

func newTestDB(t *testing.T) *store.DB {
	t.Helper()

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	db, err := store.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(db.Close)

	conn, err := db.Pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire test lock: %v", err)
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

	if err := store.Migrate(ctx, url); err != nil {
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

func newFixture(t *testing.T, db *store.DB, sheetID, crmURL, crmSecret *string) fixture {
	t.Helper()

	ctx := context.Background()
	client := &store.Client{
		Name:             "Acme",
		SheetID:          sheetID,
		CRMWebhookURL:    crmURL,
		CRMWebhookSecret: crmSecret,
	}
	if err := store.CreateClient(ctx, db.Pool, client); err != nil {
		t.Fatalf("create client: %v", err)
	}

	number := &store.Number{ClientID: client.ID, PhoneNumberID: "pn-sync"}
	if err := store.CreateNumber(ctx, db.Pool, number); err != nil {
		t.Fatalf("create number: %v", err)
	}

	lead, _, err := store.UpsertLeadByPhone(ctx, db.Pool, client.ID, number.ID, "+923001234567", "Ali")
	if err != nil {
		t.Fatalf("create lead: %v", err)
	}

	name := "Ali"
	service := "website"
	budget := "1000 USD"
	urgency := "high"
	if err := store.UpdateLeadExtraction(ctx, db.Pool, client.ID, lead.ID, store.LeadUpdate{
		Name:          &name,
		ServiceNeeded: &service,
		Budget:        &budget,
		Urgency:       &urgency,
		Status:        store.LeadQualified,
		Score:         "hot",
	}); err != nil {
		t.Fatalf("update lead: %v", err)
	}

	loaded, err := store.GetLead(ctx, db.Pool, client.ID, lead.ID)
	if err != nil {
		t.Fatalf("load lead: %v", err)
	}

	return fixture{client: *client, number: *number, lead: loaded}
}

func loadLead(t *testing.T, db *store.DB, f fixture) *store.Lead {
	t.Helper()

	lead, err := store.GetLead(context.Background(), db.Pool, f.client.ID, f.lead.ID)
	if err != nil {
		t.Fatalf("load lead: %v", err)
	}
	return lead
}

func countSyncLogs(t *testing.T, db *store.DB, leadID any) int {
	t.Helper()

	var count int
	if err := db.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM sync_logs WHERE lead_id = $1`, leadID).Scan(&count); err != nil {
		t.Fatalf("count sync logs: %v", err)
	}
	return count
}

func ptr(value string) *string {
	return &value
}

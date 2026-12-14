package sync

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

func TestWorkerSyncsSheetsAndStoresRow(t *testing.T) {
	db := newTestDB(t)
	f := newFixture(t, db, ptr("sheet-123"), nil, nil)
	dir := t.TempDir()
	worker := &Worker{DB: db, Sheets: &FakeSheets{Dir: dir}, CRM: &CRM{}}
	job := jobs.SyncLead{ClientID: f.client.ID, LeadID: f.lead.ID}
	ctx := context.Background()

	if err := worker.Run(ctx, job, jobs.Meta{Attempt: 1, MaxAttempts: 3}); err != nil {
		t.Fatalf("first run: %v", err)
	}

	stored := loadLead(t, db, f)
	if stored.SheetRow != 2 {
		t.Fatalf("sheet_row after first run = %d, want 2", stored.SheetRow)
	}
	records := readRecords(t, dir, "sheet-123")
	if len(records) != 2 {
		t.Fatalf("records after first run = %d, want 2", len(records))
	}
	if records[1][5] != store.LeadQualified {
		t.Errorf("status after first run = %q, want %q", records[1][5], store.LeadQualified)
	}

	if err := store.SetLeadStatus(ctx, db.Pool, f.client.ID, f.lead.ID, store.LeadBooked); err != nil {
		t.Fatalf("set lead status: %v", err)
	}
	if err := worker.Run(ctx, job, jobs.Meta{Attempt: 1, MaxAttempts: 3}); err != nil {
		t.Fatalf("second run: %v", err)
	}

	stored = loadLead(t, db, f)
	if stored.SheetRow != 2 {
		t.Fatalf("sheet_row after second run = %d, want 2", stored.SheetRow)
	}
	records = readRecords(t, dir, "sheet-123")
	if len(records) != 2 {
		t.Fatalf("records after second run = %d, want 2", len(records))
	}
	if records[1][5] != store.LeadBooked {
		t.Errorf("status after second run = %q, want %q", records[1][5], store.LeadBooked)
	}
}

func TestWorkerLogsFailureOnlyOnLastAttempt(t *testing.T) {
	db := newTestDB(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	f := newFixture(t, db, nil, ptr(server.URL), ptr("secret"))
	worker := &Worker{DB: db, CRM: &CRM{Client: server.Client()}}
	job := jobs.SyncLead{ClientID: f.client.ID, LeadID: f.lead.ID}
	ctx := context.Background()

	if err := worker.Run(ctx, job, jobs.Meta{Attempt: 1, MaxAttempts: 3}); err == nil {
		t.Fatal("expected error on first attempt")
	}
	if err := worker.Run(ctx, job, jobs.Meta{Attempt: 2, MaxAttempts: 3}); err == nil {
		t.Fatal("expected error on second attempt")
	}
	if count := countSyncLogs(t, db, f.lead.ID); count != 0 {
		t.Fatalf("sync logs before final attempt = %d, want 0", count)
	}

	if err := worker.Run(ctx, job, jobs.Meta{Attempt: 3, MaxAttempts: 3}); err == nil {
		t.Fatal("expected error on final attempt")
	}

	var target, status string
	var attempts int
	if err := db.Pool.QueryRow(context.Background(),
		`SELECT target, status, attempts FROM sync_logs WHERE lead_id = $1`, f.lead.ID).
		Scan(&target, &status, &attempts); err != nil {
		t.Fatalf("load sync log: %v", err)
	}
	if target != targetCRM {
		t.Errorf("target = %q, want %q", target, targetCRM)
	}
	if status != "failed" {
		t.Errorf("status = %q, want failed", status)
	}
	if attempts != 3 {
		t.Errorf("attempts = %d, want 3", attempts)
	}
}

func TestWorkerLogsSuccess(t *testing.T) {
	db := newTestDB(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	f := newFixture(t, db, nil, ptr(server.URL), ptr("secret"))
	worker := &Worker{DB: db, CRM: &CRM{Client: server.Client()}}

	if err := worker.Run(context.Background(), jobs.SyncLead{ClientID: f.client.ID, LeadID: f.lead.ID},
		jobs.Meta{Attempt: 1, MaxAttempts: 3}); err != nil {
		t.Fatalf("run: %v", err)
	}

	var target, status string
	if err := db.Pool.QueryRow(context.Background(),
		`SELECT target, status FROM sync_logs WHERE lead_id = $1`, f.lead.ID).
		Scan(&target, &status); err != nil {
		t.Fatalf("load sync log: %v", err)
	}
	if target != targetCRM || status != "ok" {
		t.Errorf("log = %s/%s, want %s/ok", target, status, targetCRM)
	}
}

func TestWorkerUnconfiguredIsNoOp(t *testing.T) {
	db := newTestDB(t)
	f := newFixture(t, db, nil, nil, nil)
	worker := &Worker{DB: db}

	if err := worker.Run(context.Background(), jobs.SyncLead{ClientID: f.client.ID, LeadID: f.lead.ID},
		jobs.Meta{Attempt: 1, MaxAttempts: 3}); err != nil {
		t.Fatalf("run: %v", err)
	}

	if count := countSyncLogs(t, db, f.lead.ID); count != 0 {
		t.Fatalf("sync logs = %d, want 0", count)
	}
}

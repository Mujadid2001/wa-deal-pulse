package brief

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
)

func TestScanEnqueuesOncePerDay(t *testing.T) {
	db := newTestDB(t)
	client := createClient(t, db, "Acme", "UTC", "20:00")

	enqueuer := &jobs.FakeEnqueuer{}
	clk := fakeClock(time.Date(2026, 12, 14, 19, 59, 0, 0, time.UTC))
	worker := &Worker{DB: db, Enqueuer: enqueuer, Clock: clk}
	ctx := context.Background()

	if err := worker.Scan(ctx, jobs.BriefScan{}, jobs.Meta{}); err != nil {
		t.Fatalf("scan before brief time: %v", err)
	}
	if enqueuer.Len() != 0 {
		t.Fatalf("jobs before brief time = %d, want 0", enqueuer.Len())
	}

	clk.Set(time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC))
	if err := worker.Scan(ctx, jobs.BriefScan{}, jobs.Meta{}); err != nil {
		t.Fatalf("first scan at brief time: %v", err)
	}
	if enqueuer.Len() != 1 {
		t.Fatalf("jobs after first scan = %d, want 1", enqueuer.Len())
	}
	assertSendBriefJob(t, enqueuer, client.ID)

	stored := loadClient(t, db, client.ID)
	if stored.LastBriefOn == nil || stored.LastBriefOn.Format("2006-01-02") != "2026-12-14" {
		t.Fatalf("last_brief_on = %v, want 2026-12-14", stored.LastBriefOn)
	}

	if err := worker.Scan(ctx, jobs.BriefScan{}, jobs.Meta{}); err != nil {
		t.Fatalf("second scan same day: %v", err)
	}
	if enqueuer.Len() != 1 {
		t.Fatalf("jobs after second scan = %d, want 1", enqueuer.Len())
	}

	clk.Set(time.Date(2026, 12, 15, 19, 0, 0, 0, time.UTC))
	if err := worker.Scan(ctx, jobs.BriefScan{}, jobs.Meta{}); err != nil {
		t.Fatalf("scan next day early: %v", err)
	}
	if enqueuer.Len() != 1 {
		t.Fatalf("jobs next day early = %d, want 1", enqueuer.Len())
	}

	clk.Set(time.Date(2026, 12, 15, 20, 0, 0, 0, time.UTC))
	if err := worker.Scan(ctx, jobs.BriefScan{}, jobs.Meta{}); err != nil {
		t.Fatalf("scan next day at brief time: %v", err)
	}
	if enqueuer.Len() != 2 {
		t.Fatalf("jobs next day = %d, want 2", enqueuer.Len())
	}
}

func TestScanTimezoneKarachiVsNewYork(t *testing.T) {
	db := newTestDB(t)
	karachi := createClient(t, db, "Karachi Co", "Asia/Karachi", "20:00")
	newYork := createClient(t, db, "NY Co", "America/New_York", "20:00")

	enqueuer := &jobs.FakeEnqueuer{}
	clk := fakeClock(time.Date(2026, 6, 15, 15, 0, 0, 0, time.UTC))
	worker := &Worker{DB: db, Enqueuer: enqueuer, Clock: clk}
	ctx := context.Background()

	if err := worker.Scan(ctx, jobs.BriefScan{}, jobs.Meta{}); err != nil {
		t.Fatalf("first scan: %v", err)
	}
	if got := jobClientIDs(t, enqueuer); len(got) != 1 || got[0] != karachi.ID {
		t.Fatalf("jobs after first scan = %v, want only Karachi %s", got, karachi.ID)
	}

	clk.Set(time.Date(2026, 6, 16, 0, 0, 0, 0, time.UTC))
	if err := worker.Scan(ctx, jobs.BriefScan{}, jobs.Meta{}); err != nil {
		t.Fatalf("second scan: %v", err)
	}
	got := jobClientIDs(t, enqueuer)
	if len(got) != 2 || got[0] != karachi.ID || got[1] != newYork.ID {
		t.Fatalf("jobs after second scan = %v, want Karachi then New York", got)
	}
}

func TestScanConcurrentRunsEnqueueOnce(t *testing.T) {
	db := newTestDB(t)
	client := createClient(t, db, "Acme", "UTC", "20:00")
	at := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)

	first := &jobs.FakeEnqueuer{}
	second := &jobs.FakeEnqueuer{}
	workers := []*Worker{
		{DB: db, Enqueuer: first, Clock: fakeClock(at)},
		{DB: db, Enqueuer: second, Clock: fakeClock(at)},
	}

	var wg sync.WaitGroup
	errs := make(chan error, len(workers))
	for _, worker := range workers {
		wg.Add(1)
		go func(w *Worker) {
			defer wg.Done()
			errs <- w.Scan(context.Background(), jobs.BriefScan{}, jobs.Meta{})
		}(worker)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent scan: %v", err)
		}
	}

	total := first.Len() + second.Len()
	if total != 1 {
		t.Fatalf("total jobs = %d, want 1", total)
	}
	got := append(jobClientIDs(t, first), jobClientIDs(t, second)...)
	if len(got) != 1 || got[0] != client.ID {
		t.Fatalf("job clients = %v, want %s", got, client.ID)
	}
}

func assertSendBriefJob(t *testing.T, enqueuer *jobs.FakeEnqueuer, clientID any) {
	t.Helper()
	ids := jobClientIDs(t, enqueuer)
	if len(ids) != 1 || ids[0] != clientID {
		t.Fatalf("job clients = %v, want %v", ids, clientID)
	}
}

func jobClientIDs(t *testing.T, enqueuer *jobs.FakeEnqueuer) []any {
	t.Helper()
	ids := make([]any, 0, enqueuer.Len())
	for _, job := range enqueuer.Jobs {
		send, ok := job.(jobs.SendBrief)
		if !ok {
			t.Fatalf("unexpected job type %T", job)
		}
		ids = append(ids, send.ClientID)
	}
	return ids
}

func TestScanReportsInvalidClientConfig(t *testing.T) {
	db := newTestDB(t)
	createClient(t, db, "Bad Timezone", "Not/AZone", "20:00")
	createClient(t, db, "Bad Brief Time", "UTC", "not-a-time")

	enqueuer := &jobs.FakeEnqueuer{}
	worker := &Worker{
		DB:       db,
		Enqueuer: enqueuer,
		Clock:    fakeClock(time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)),
	}

	if err := worker.Scan(context.Background(), jobs.BriefScan{}, jobs.Meta{}); err == nil {
		t.Fatal("expected invalid client config error")
	}
	if enqueuer.Len() != 0 {
		t.Fatalf("jobs = %d, want 0", enqueuer.Len())
	}
}

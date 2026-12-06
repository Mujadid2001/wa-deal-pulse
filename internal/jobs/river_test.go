package jobs

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

type fakeRiverInserter struct {
	args river.JobArgs
	opts *river.InsertOpts
	err  error
}

func (f *fakeRiverInserter) InsertTx(
	_ context.Context, _ pgx.Tx, args river.JobArgs, opts *river.InsertOpts,
) (*rivertype.JobInsertResult, error) {
	f.args = args
	f.opts = opts
	if f.err != nil {
		return nil, f.err
	}
	return &rivertype.JobInsertResult{}, nil
}

func TestNewRiverEnqueuer(t *testing.T) {
	enqueuer := NewRiverEnqueuer(nil)
	if enqueuer == nil {
		t.Fatal("NewRiverEnqueuer returned nil")
	}
}

func TestMigrateRiver(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	if err := MigrateRiver(ctx, pool); err != nil {
		t.Fatalf("migrate river: %v", err)
	}
	if err := MigrateRiver(ctx, pool); err != nil {
		t.Fatalf("migrate river again: %v", err)
	}
}

func TestRiverEnqueuerImmediateJob(t *testing.T) {
	inserter := &fakeRiverInserter{}
	enqueuer := &RiverEnqueuer{client: inserter}
	job := HandleInbound{ConversationID: uuid.New(), MessageID: uuid.New()}

	if err := enqueuer.EnqueueTx(context.Background(), nil, job); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if inserter.args != job {
		t.Fatalf("args = %+v, want %+v", inserter.args, job)
	}
	if inserter.opts != nil {
		t.Fatalf("opts = %+v, want nil", inserter.opts)
	}
}

func TestRiverEnqueuerScheduledJob(t *testing.T) {
	inserter := &fakeRiverInserter{}
	enqueuer := &RiverEnqueuer{client: inserter}
	anchor := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	scheduled := anchor.Add(22 * time.Hour)
	job := FollowUp{
		LeadID:       uuid.New(),
		FollowUpKind: "first",
		Anchor:       anchor,
		ScheduledAt:  scheduled,
	}

	if err := enqueuer.EnqueueTx(context.Background(), nil, job); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if inserter.opts == nil || !inserter.opts.ScheduledAt.Equal(scheduled) {
		t.Fatalf("opts = %+v, want scheduled at %s", inserter.opts, scheduled)
	}
}

func TestRiverEnqueuerWrapsInsertError(t *testing.T) {
	sentinel := errors.New("boom")
	enqueuer := &RiverEnqueuer{client: &fakeRiverInserter{err: sentinel}}

	err := enqueuer.EnqueueTx(context.Background(), nil, SyncLead{LeadID: uuid.New()})
	if !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want wrapped sentinel", err)
	}
	if !strings.Contains(err.Error(), "sync_lead") {
		t.Fatalf("err = %v, want job kind", err)
	}
}

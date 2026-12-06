package jobs

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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
	if inserter.opts == nil {
		t.Fatal("opts = nil")
	}
	if inserter.opts.MaxAttempts != defaultMaxAttempts {
		t.Fatalf("MaxAttempts = %d, want %d", inserter.opts.MaxAttempts, defaultMaxAttempts)
	}
	if !inserter.opts.ScheduledAt.IsZero() {
		t.Fatalf("ScheduledAt = %s, want zero", inserter.opts.ScheduledAt)
	}
}

func TestRiverEnqueuerFollowUp(t *testing.T) {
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
	if inserter.opts == nil {
		t.Fatal("opts = nil")
	}
	if inserter.opts.MaxAttempts != followUpMaxAttempts {
		t.Fatalf("MaxAttempts = %d, want %d", inserter.opts.MaxAttempts, followUpMaxAttempts)
	}
	if !inserter.opts.ScheduledAt.Equal(scheduled) {
		t.Fatalf("ScheduledAt = %s, want %s", inserter.opts.ScheduledAt, scheduled)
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

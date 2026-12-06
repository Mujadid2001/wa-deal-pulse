package jobs

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

const testDBLockKey int64 = 0x77615f74657374

type riverTestEnv struct {
	db       *store.DB
	client   *river.Client[pgx.Tx]
	enqueuer *RiverEnqueuer
}

func newRiverTestEnv(t *testing.T, reg *Registry) *riverTestEnv {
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

	lockTestDB(t, db)

	if err := store.Migrate(ctx, url); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	if _, err := db.Pool.Exec(ctx,
		`TRUNCATE river_job, river_queue, river_leader, river_notification
			RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate river: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	client, err := NewClient(db.Pool, reg, logger)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}

	riverCtx, riverCancel := context.WithCancel(context.Background())
	t.Cleanup(riverCancel)

	if err := client.Start(riverCtx); err != nil {
		t.Fatalf("start river: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := client.Stop(stopCtx); err != nil {
			t.Errorf("stop river: %v", err)
		}
	})

	return &riverTestEnv{
		db:       db,
		client:   client,
		enqueuer: NewRiverEnqueuer(client),
	}
}

func lockTestDB(t *testing.T, db *store.DB) {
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

func enqueueInTx(t *testing.T, env *riverTestEnv, job Job) {
	t.Helper()

	ctx := context.Background()
	tx, err := env.db.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() {
		if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Errorf("rollback: %v", err)
		}
	}()

	if err := env.enqueuer.EnqueueTx(ctx, tx, job); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
}

func waitFor[T any](t *testing.T, ch <-chan T) T {
	t.Helper()

	select {
	case value := <-ch:
		return value
	case <-time.After(8 * time.Second):
		t.Fatal("timed out waiting for job")
	}
	var zero T
	return zero
}

func TestRiverHandlesInboundInTransaction(t *testing.T) {
	calls := make(chan HandleInbound, 4)
	reg := &Registry{
		HandleInbound: func(_ context.Context, job HandleInbound, _ Meta) error {
			calls <- job
			return nil
		},
	}
	env := newRiverTestEnv(t, reg)

	conversationID := uuid.New()
	messageID := uuid.New()
	enqueueInTx(t, env, HandleInbound{ConversationID: conversationID, MessageID: messageID})

	got := waitFor(t, calls)
	if got.ConversationID != conversationID || got.MessageID != messageID {
		t.Fatalf("job = %+v, want conversation %s message %s", got, conversationID, messageID)
	}

	select {
	case job := <-calls:
		t.Fatalf("job ran more than once: %+v", job)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestRiverScheduledJobRunsLater(t *testing.T) {
	runs := make(chan time.Time, 4)
	reg := &Registry{
		FollowUp: func(_ context.Context, _ FollowUp, _ Meta) error {
			runs <- time.Now()
			return nil
		},
	}
	env := newRiverTestEnv(t, reg)

	scheduled := time.Now().Add(time.Second)
	enqueueInTx(t, env, FollowUp{
		LeadID:       uuid.New(),
		FollowUpKind: "first",
		Anchor:       time.Now(),
		ScheduledAt:  scheduled,
	})

	select {
	case at := <-runs:
		t.Fatalf("scheduled job ran early at %s", at)
	case <-time.After(400 * time.Millisecond):
	}

	select {
	case at := <-runs:
		if at.Before(scheduled.Add(-100 * time.Millisecond)) {
			t.Fatalf("job ran at %s, before scheduled %s", at, scheduled)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("scheduled job did not run")
	}
}

func TestRiverRolledBackEnqueueIsNotPersisted(t *testing.T) {
	calls := make(chan SyncLead, 4)
	reg := &Registry{
		SyncLead: func(_ context.Context, job SyncLead, _ Meta) error {
			calls <- job
			return nil
		},
	}
	env := newRiverTestEnv(t, reg)

	ctx := context.Background()
	tx, err := env.db.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := env.enqueuer.EnqueueTx(ctx, tx, SyncLead{LeadID: uuid.New()}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatalf("rollback: %v", err)
	}

	select {
	case job := <-calls:
		t.Fatalf("rolled back job ran: %+v", job)
	case <-time.After(time.Second):
	}

	var count int
	if err := env.db.Pool.QueryRow(ctx,
		`SELECT count(*) FROM river_job WHERE kind = $1`, (SyncLead{}).Kind()).Scan(&count); err != nil {
		t.Fatalf("count river jobs: %v", err)
	}
	if count != 0 {
		t.Fatalf("river_job count = %d, want 0", count)
	}
}

func TestRiverSnoozeRetriesLater(t *testing.T) {
	var calls atomic.Int32
	first := make(chan time.Time, 1)
	second := make(chan time.Time, 1)

	reg := &Registry{
		SyncLead: func(_ context.Context, _ SyncLead, _ Meta) error {
			if calls.Add(1) == 1 {
				first <- time.Now()
				return Snooze(200 * time.Millisecond)
			}
			second <- time.Now()
			return nil
		},
	}
	env := newRiverTestEnv(t, reg)

	enqueueInTx(t, env, SyncLead{LeadID: uuid.New()})

	firstAt := waitFor(t, first)
	secondAt := waitFor(t, second)
	if gap := secondAt.Sub(firstAt); gap < 100*time.Millisecond {
		t.Fatalf("retry after %s, want at least 100ms", gap)
	}
	if got := calls.Load(); got < 2 {
		t.Fatalf("calls = %d, want at least 2", got)
	}
}

package followup

import (
	"context"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/jackc/pgx/v5"
)

func TestSchedulerInsertsBothAndIsIdempotent(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	f := newFixture(t, db, keyring)
	enqueuer := &jobs.FakeEnqueuer{}
	scheduler := &Scheduler{
		DB: db, Locker: &fakeLocker{}, Enqueuer: enqueuer, FirstFollowupHours: 22,
	}

	schedule := func() {
		t.Helper()
		err := db.WithTx(context.Background(), func(tx pgx.Tx) error {
			return scheduler.ScheduleFollowUps(context.Background(), tx, f.lead, f.conversation)
		})
		if err != nil {
			t.Fatalf("schedule: %v", err)
		}
	}
	schedule()
	schedule()

	pending, err := store.ListPendingFollowUps(context.Background(), db.Pool, f.lead.ClientID, f.lead.ID)
	if err != nil {
		t.Fatalf("list pending: %v", err)
	}
	if len(pending) != 2 {
		t.Fatalf("pending = %d, want 2", len(pending))
	}
	if pending[0].Kind != FollowUpFirst || !pending[0].ScheduledAt.Equal(f.anchor.Add(22*time.Hour)) {
		t.Errorf("first = %+v", pending[0])
	}
	if pending[1].Kind != FollowUpFinal || !pending[1].ScheduledAt.Equal(f.anchor.Add(72*time.Hour)) {
		t.Errorf("final = %+v", pending[1])
	}
	if enqueuer.Len() != 2 {
		t.Fatalf("enqueued = %d, want 2", enqueuer.Len())
	}
	for i, wantKind := range []string{FollowUpFirst, FollowUpFinal} {
		job, ok := enqueuer.Jobs[i].(jobs.FollowUp)
		if !ok {
			t.Fatalf("job %d = %T, want jobs.FollowUp", i, enqueuer.Jobs[i])
		}
		if job.FollowUpKind != wantKind || !job.Anchor.Equal(f.anchor) ||
			!job.ScheduledAt.Equal(pending[i].ScheduledAt) {
			t.Errorf("job %d = %+v", i, job)
		}
	}
}

func TestSchedulerSkipsIneligibleStatuses(t *testing.T) {
	tests := []struct {
		name   string
		status string
	}{
		{"opted out lead", store.LeadOptedOut},
		{"human active", store.LeadHumanActive},
		{"booked", store.LeadBooked},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assertSchedulerSkips(t, func(_ *testing.T, _ *store.DB, f fixture) (store.Lead, store.Conversation, Locker) {
				f.lead.Status = test.status
				return f.lead, f.conversation, &fakeLocker{}
			})
		})
	}
}

func TestSchedulerSkipsIneligibleState(t *testing.T) {
	t.Run("conversation opted out", func(t *testing.T) {
		assertSchedulerSkips(t, func(_ *testing.T, _ *store.DB, f fixture) (store.Lead, store.Conversation, Locker) {
			f.conversation.OptedOut = true
			return f.lead, f.conversation, &fakeLocker{}
		})
	})
	t.Run("locked", func(t *testing.T) {
		assertSchedulerSkips(t, func(_ *testing.T, _ *store.DB, f fixture) (store.Lead, store.Conversation, Locker) {
			return f.lead, f.conversation, &fakeLocker{results: []bool{true}}
		})
	})
	t.Run("already two sent", func(t *testing.T) {
		assertSchedulerSkips(t, func(t *testing.T, db *store.DB, f fixture) (store.Lead, store.Conversation, Locker) {
			for _, kind := range []string{FollowUpFirst, FollowUpFinal} {
				row := insertRow(t, db, f, kind, f.anchor.Add(-time.Hour), f.anchor)
				if err := store.MarkFollowUpSent(context.Background(), db.Pool, f.lead.ClientID, row.ID); err != nil {
					t.Fatalf("mark sent: %v", err)
				}
			}
			return f.lead, f.conversation, &fakeLocker{}
		})
	})
}

func assertSchedulerSkips(t *testing.T, setup func(t *testing.T, db *store.DB, f fixture) (store.Lead, store.Conversation, Locker)) {
	t.Helper()
	db := newTestDB(t)
	f := newFixture(t, db, testKeyring(t))
	lead, conv, locker := setup(t, db, f)
	enqueuer := &jobs.FakeEnqueuer{}
	scheduler := &Scheduler{
		DB: db, Locker: locker, Enqueuer: enqueuer, FirstFollowupHours: 22,
	}
	err := db.WithTx(context.Background(), func(tx pgx.Tx) error {
		return scheduler.ScheduleFollowUps(context.Background(), tx, lead, conv)
	})
	if err != nil {
		t.Fatalf("schedule: %v", err)
	}
	pending, err := store.ListPendingFollowUps(context.Background(), db.Pool, f.lead.ClientID, f.lead.ID)
	if err != nil {
		t.Fatalf("list pending: %v", err)
	}
	if len(pending) != 0 || enqueuer.Len() != 0 {
		t.Fatalf("pending=%d enqueued=%d, want 0", len(pending), enqueuer.Len())
	}
}

func TestSchedulerReplyCancelsAndNewTurnReschedules(t *testing.T) {
	db := newTestDB(t)
	f := newFixture(t, db, testKeyring(t))
	enqueuer := &jobs.FakeEnqueuer{}
	scheduler := &Scheduler{DB: db, Locker: &fakeLocker{}, Enqueuer: enqueuer, FirstFollowupHours: 22}
	ctx := context.Background()

	if err := db.WithTx(ctx, func(tx pgx.Tx) error {
		return scheduler.ScheduleFollowUps(ctx, tx, f.lead, f.conversation)
	}); err != nil {
		t.Fatalf("schedule first: %v", err)
	}
	if err := store.SkipPendingFollowUps(ctx, db.Pool, f.lead.ClientID, f.lead.ID, "lead_replied"); err != nil {
		t.Fatalf("skip pending: %v", err)
	}

	newAnchor := f.anchor.Add(48 * time.Hour)
	if err := store.UpdateConversationInbound(ctx, db.Pool, f.lead.ClientID, f.conversation.ID, newAnchor); err != nil {
		t.Fatalf("update inbound: %v", err)
	}
	conv, err := store.GetConversation(ctx, db.Pool, f.lead.ClientID, f.conversation.ID)
	if err != nil {
		t.Fatalf("load conversation: %v", err)
	}
	if err := db.WithTx(ctx, func(tx pgx.Tx) error {
		return scheduler.ScheduleFollowUps(ctx, tx, f.lead, *conv)
	}); err != nil {
		t.Fatalf("schedule second: %v", err)
	}

	for _, kind := range []string{FollowUpFirst, FollowUpFinal} {
		old := loadRow(t, db, f, kind, f.anchor)
		if old.Status != "skipped" {
			t.Errorf("old %s status = %q, want skipped", kind, old.Status)
		}
	}
	pending, err := store.ListPendingFollowUps(ctx, db.Pool, f.lead.ClientID, f.lead.ID)
	if err != nil {
		t.Fatalf("list pending: %v", err)
	}
	if len(pending) != 2 {
		t.Fatalf("pending = %d, want 2", len(pending))
	}
	if !pending[0].Anchor.Equal(newAnchor) || !pending[1].Anchor.Equal(newAnchor) {
		t.Fatalf("new anchors = %s, %s", pending[0].Anchor, pending[1].Anchor)
	}
	if enqueuer.Len() != 4 {
		t.Fatalf("enqueued = %d, want 4", enqueuer.Len())
	}
}

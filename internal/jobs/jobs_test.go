package jobs

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestJobKinds(t *testing.T) {
	cases := []struct {
		job  Job
		want string
	}{
		{HandleInbound{}, "handle_inbound"},
		{ClassifyEcho{}, "classify_echo"},
		{OwnerCommand{}, "owner_command"},
		{FollowUp{}, "follow_up"},
		{SyncLead{}, "sync_lead"},
		{SendBrief{}, "send_brief"},
		{BriefScan{}, "brief_scan"},
	}

	for _, tc := range cases {
		if got := tc.job.Kind(); got != tc.want {
			t.Errorf("%T.Kind() = %q, want %q", tc.job, got, tc.want)
		}
	}
}

func TestFollowUpRunAt(t *testing.T) {
	anchor := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	scheduled := anchor.Add(22 * time.Hour)
	job := FollowUp{
		LeadID:       uuid.New(),
		FollowUpKind: "first",
		Anchor:       anchor,
		ScheduledAt:  scheduled,
	}

	if got := job.RunAt(); !got.Equal(scheduled) {
		t.Fatalf("RunAt() = %s, want %s", got, scheduled)
	}
}

func TestFakeEnqueuer(t *testing.T) {
	enqueuer := &FakeEnqueuer{}
	ctx := context.Background()

	first := HandleInbound{ConversationID: uuid.New(), MessageID: uuid.New()}
	second := SyncLead{LeadID: uuid.New()}

	if err := enqueuer.EnqueueTx(ctx, nil, first); err != nil {
		t.Fatalf("enqueue first: %v", err)
	}
	if err := enqueuer.EnqueueTx(ctx, nil, second); err != nil {
		t.Fatalf("enqueue second: %v", err)
	}
	if enqueuer.Len() != 2 {
		t.Fatalf("Len() = %d, want 2", enqueuer.Len())
	}
	if enqueuer.Jobs[0] != first || enqueuer.Jobs[1] != second {
		t.Fatalf("jobs = %+v", enqueuer.Jobs)
	}

	enqueuer.Reset()
	if enqueuer.Len() != 0 {
		t.Fatalf("Len() after reset = %d, want 0", enqueuer.Len())
	}
}

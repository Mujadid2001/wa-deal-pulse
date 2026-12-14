package followup

import (
	"context"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

func TestWorkerSkipsEveryInvalidState(t *testing.T) {
	tests := []struct {
		name           string
		setup          func(*testing.T, *store.DB, fixture, *store.FollowUp) Locker
		expectedStatus string
		expectedReason string
	}{
		{
			name: "row no longer scheduled",
			setup: func(t *testing.T, db *store.DB, f fixture, row *store.FollowUp) Locker {
				if err := store.MarkFollowUpSent(context.Background(), db.Pool, f.lead.ClientID, row.ID); err != nil {
					t.Fatalf("mark sent: %v", err)
				}
				return &fakeLocker{}
			},
			expectedStatus: "sent",
		},
		{
			name: "lead replied",
			setup: func(t *testing.T, db *store.DB, f fixture, _ *store.FollowUp) Locker {
				if err := store.UpdateConversationInbound(context.Background(), db.Pool, f.lead.ClientID, f.conversation.ID, f.anchor.Add(time.Hour)); err != nil {
					t.Fatalf("update inbound: %v", err)
				}
				return &fakeLocker{}
			},
			expectedStatus: "skipped",
			expectedReason: leadRepliedReason,
		},
		{
			name: "locked",
			setup: func(_ *testing.T, _ *store.DB, _ fixture, _ *store.FollowUp) Locker {
				return &fakeLocker{results: []bool{true}}
			},
			expectedStatus: "skipped",
			expectedReason: "locked",
		},
		{
			name: "opted out lead",
			setup: func(t *testing.T, db *store.DB, f fixture, _ *store.FollowUp) Locker {
				setLeadStatus(t, db, f, store.LeadOptedOut)
				return &fakeLocker{}
			},
			expectedStatus: "skipped",
			expectedReason: "opted_out",
		},
		{
			name: "opted out conversation",
			setup: func(t *testing.T, db *store.DB, f fixture, _ *store.FollowUp) Locker {
				if err := store.SetOptedOut(context.Background(), db.Pool, f.lead.ClientID, f.conversation.ID); err != nil {
					t.Fatalf("set opted out: %v", err)
				}
				return &fakeLocker{}
			},
			expectedStatus: "skipped",
			expectedReason: "opted_out",
		},
		{
			name: "booked",
			setup: func(t *testing.T, db *store.DB, f fixture, _ *store.FollowUp) Locker {
				setLeadStatus(t, db, f, store.LeadBooked)
				return &fakeLocker{}
			},
			expectedStatus: "skipped",
			expectedReason: store.LeadBooked,
		},
		{
			name: "human active",
			setup: func(t *testing.T, db *store.DB, f fixture, _ *store.FollowUp) Locker {
				setLeadStatus(t, db, f, store.LeadHumanActive)
				return &fakeLocker{}
			},
			expectedStatus: "skipped",
			expectedReason: store.LeadHumanActive,
		},
		{
			name: "needs review",
			setup: func(t *testing.T, db *store.DB, f fixture, _ *store.FollowUp) Locker {
				setLeadStatus(t, db, f, store.LeadNeedsReview)
				return &fakeLocker{}
			},
			expectedStatus: "skipped",
			expectedReason: store.LeadNeedsReview,
		},
		{
			name: "kill switch",
			setup: func(t *testing.T, db *store.DB, f fixture, _ *store.FollowUp) Locker {
				if err := store.SetKillSwitch(context.Background(), db.Pool, f.client.ID, f.number.ID, true); err != nil {
					t.Fatalf("set kill switch: %v", err)
				}
				return &fakeLocker{}
			},
			expectedStatus: "skipped",
			expectedReason: "kill_switch",
		},
		{
			name: "first follow-up not qualified",
			setup: func(t *testing.T, db *store.DB, f fixture, _ *store.FollowUp) Locker {
				setLeadStatus(t, db, f, store.LeadQualifying)
				return &fakeLocker{}
			},
			expectedStatus: "skipped",
			expectedReason: "not_qualified",
		},
		{
			name: "two already sent",
			setup: func(t *testing.T, db *store.DB, f fixture, _ *store.FollowUp) Locker {
				for _, kind := range []string{FollowUpFirst, FollowUpFinal} {
					row := insertRow(t, db, f, kind, f.anchor.Add(-time.Hour), f.anchor)
					if err := store.MarkFollowUpSent(context.Background(), db.Pool, f.lead.ClientID, row.ID); err != nil {
						t.Fatalf("mark sent: %v", err)
					}
				}
				return &fakeLocker{}
			},
			expectedStatus: "skipped",
			expectedReason: "max_follow_ups",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db := newTestDB(t)
			keyring := testKeyring(t)
			f := newFixture(t, db, keyring)
			scheduled := f.anchor.Add(22 * time.Hour)
			row := insertRow(t, db, f, FollowUpFirst, f.anchor, scheduled)
			locker := test.setup(t, db, f, row)
			sender := newSender(t)
			provider := &scriptedProvider{}
			worker := &Worker{
				DB: db, Keyring: keyring, Sender: sender, Provider: provider,
				Locker: locker, Enqueuer: &jobs.FakeEnqueuer{},
				Clock: fakeClock(f.anchor.Add(23*time.Hour + 30*time.Minute)), Model: "test-model",
			}

			if err := worker.Run(context.Background(), jobs.FollowUp{
				ClientID: f.client.ID, LeadID: f.lead.ID, FollowUpKind: FollowUpFirst,
				Anchor: f.anchor, ScheduledAt: scheduled,
			}, jobs.Meta{}); err != nil {
				t.Fatalf("run: %v", err)
			}
			if len(sender.Sent()) != 0 || provider.calls != 0 {
				t.Fatalf("sent=%d provider_calls=%d, want 0", len(sender.Sent()), provider.calls)
			}
			after := loadRow(t, db, f, FollowUpFirst, f.anchor)
			if after.Status != test.expectedStatus {
				t.Fatalf("status = %q, want %q", after.Status, test.expectedStatus)
			}
			if test.expectedReason != "" {
				if after.SkipReason == nil || *after.SkipReason != test.expectedReason {
					t.Fatalf("skip reason = %v, want %q", after.SkipReason, test.expectedReason)
				}
			}
		})
	}
}

func setLeadStatus(t *testing.T, db *store.DB, f fixture, status string) {
	t.Helper()
	if err := store.SetLeadStatus(context.Background(), db.Pool, f.client.ID, f.lead.ID, status); err != nil {
		t.Fatalf("set lead status: %v", err)
	}
}

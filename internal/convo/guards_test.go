package convo

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/llm"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

func TestHandleInboundEveryGuardBlocksSending(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*testing.T, *store.DB, *clock.FakeClock, *fixture, *fakeLocker, *fakeLimiter)
	}{
		{
			name: "kill switch",
			setup: func(t *testing.T, db *store.DB, _ *clock.FakeClock, f *fixture, _ *fakeLocker, _ *fakeLimiter) {
				if err := store.SetKillSwitch(context.Background(), db.Pool, f.client.ID, f.number.ID, true); err != nil {
					t.Fatalf("set kill switch: %v", err)
				}
			},
		},
		{
			name: "opted out conversation",
			setup: func(t *testing.T, db *store.DB, _ *clock.FakeClock, f *fixture, _ *fakeLocker, _ *fakeLimiter) {
				if err := store.SetOptedOut(context.Background(), db.Pool, f.client.ID, f.conversation.ID); err != nil {
					t.Fatalf("set opted out: %v", err)
				}
			},
		},
		{
			name: "opted out lead",
			setup: func(t *testing.T, db *store.DB, _ *clock.FakeClock, f *fixture, _ *fakeLocker, _ *fakeLimiter) {
				if err := store.SetLeadStatus(context.Background(), db.Pool, f.client.ID, f.lead.ID, store.LeadOptedOut); err != nil {
					t.Fatalf("set lead opted out: %v", err)
				}
			},
		},
		{
			name: "outbound already after inbound",
			setup: func(t *testing.T, db *store.DB, _ *clock.FakeClock, f *fixture, _ *fakeLocker, _ *fakeLimiter) {
				waID := "wamid-out-before"
				createdAt := f.message.CreatedAt.Add(500 * time.Millisecond)
				if _, _, err := store.InsertMessage(context.Background(), db.Pool, f.client.ID, store.Message{
					ConversationID: f.conversation.ID,
					Direction:      "out",
					SenderType:     "ai",
					MsgType:        "text",
					Body:           "already sent",
					WAMessageID:    &waID,
					CreatedAt:      createdAt,
				}); err != nil {
					t.Fatalf("insert outbound: %v", err)
				}
			},
		},
		{
			name: "newer inbound exists",
			setup: func(t *testing.T, db *store.DB, clk *clock.FakeClock, f *fixture, _ *fakeLocker, _ *fakeLimiter) {
				addInbound(t, db, clk, f.client.ID, f.conversation.ID, "wamid-newer", "text", "newer message")
			},
		},
		{
			name: "takeover lock",
			setup: func(_ *testing.T, _ *store.DB, _ *clock.FakeClock, _ *fixture, locker *fakeLocker, _ *fakeLimiter) {
				locker.results = []bool{true}
			},
		},
		{
			name: "number rate limit",
			setup: func(_ *testing.T, _ *store.DB, _ *clock.FakeClock, _ *fixture, _ *fakeLocker, limiter *fakeLimiter) {
				limiter.denyNumber = true
			},
		},
		{
			name: "lead rate limit",
			setup: func(_ *testing.T, _ *store.DB, _ *clock.FakeClock, _ *fixture, _ *fakeLocker, limiter *fakeLimiter) {
				limiter.denyLead = true
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db := newTestDB(t)
			keyring := testKeyring(t)
			clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
			f := newFixture(t, db, keyring, clk, "text", "Hello")
			locker := &fakeLocker{}
			limiter := &fakeLimiter{}
			test.setup(t, db, clk, &f, locker, limiter)

			provider := &scriptedProvider{responses: []llm.Response{
				{Reply: "Should not send", NextAction: "answer", Confidence: 0.8},
			}}
			sender := newFakeSender(t)
			handler := newHandler(db, keyring, sender, provider, locker, limiter,
				&jobs.FakeEnqueuer{}, &fakeFollowUps{}, clk)

			if err := handler.HandleInbound(context.Background(), fakeJob(f), jobs.Meta{}); err != nil {
				t.Fatalf("handle: %v", err)
			}
			if len(sender.Sent()) != 0 {
				t.Fatalf("sent = %d, want 0", len(sender.Sent()))
			}
			if provider.calls != 0 {
				t.Fatalf("provider calls = %d, want 0", provider.calls)
			}
		})
	}
}

func TestHandleInboundLockerFlipBeforeSendBlocksMessage(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "text", "Hello")

	locker := &fakeLocker{results: []bool{false, true}}
	provider := &scriptedProvider{responses: []llm.Response{
		{Reply: "This should not be sent", NextAction: "ask_question", Confidence: 0.8},
	}}
	sender := newFakeSender(t)
	handler := newHandler(db, keyring, sender, provider, locker,
		&fakeLimiter{}, &jobs.FakeEnqueuer{}, &fakeFollowUps{}, clk)

	if err := handler.HandleInbound(context.Background(), fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", provider.calls)
	}
	if len(sender.Sent()) != 0 {
		t.Fatalf("sent = %d, want 0", len(sender.Sent()))
	}
	messages, err := store.ListMessages(context.Background(), db.Pool, f.client.ID, f.conversation.ID)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	for _, message := range messages {
		if message.Direction == "out" {
			t.Fatalf("unexpected outbound message: %+v", message)
		}
	}
}

func TestHandleInboundMediaLockFlipBlocksAcknowledgement(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "image", "")

	locker := &fakeLocker{results: []bool{false, true}}
	sender := newFakeSender(t)
	handler := newHandler(db, keyring, sender, &scriptedProvider{}, locker,
		&fakeLimiter{}, &jobs.FakeEnqueuer{}, &fakeFollowUps{}, clk)

	if err := handler.HandleInbound(context.Background(), fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if len(sender.Sent()) != 0 {
		t.Fatalf("sent = %d, want 0", len(sender.Sent()))
	}
	if _, err := store.LatestAuditEvent(context.Background(), db.Pool, f.client.ID, "needs_human_review", "", ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("needs_human_review audit = %v, want not found", err)
	}
}

func TestHandleInboundLimiterErrorAllowsMessage(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "text", "Hello")

	provider := &scriptedProvider{responses: []llm.Response{
		{Reply: "Allowed reply", NextAction: "ask_question", Confidence: 0.8},
	}}
	sender := newFakeSender(t)
	handler := newHandler(db, keyring, sender, provider,
		&fakeLocker{}, &fakeLimiter{err: errors.New("redis down")},
		&jobs.FakeEnqueuer{}, &fakeFollowUps{}, clk)

	if err := handler.HandleInbound(context.Background(), fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if len(sender.Sent()) != 1 || sender.Sent()[0].Body != "Allowed reply" {
		t.Fatalf("sent = %+v", sender.Sent())
	}
}

func TestHandleInboundOptOutWinsOverTakeoverLock(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "text", "STOP")

	locker := &fakeLocker{results: []bool{true}}
	provider := &scriptedProvider{}
	sender := newFakeSender(t)
	handler := newHandler(db, keyring, sender, provider, locker,
		&fakeLimiter{}, &jobs.FakeEnqueuer{}, &fakeFollowUps{}, clk)

	if err := handler.HandleInbound(context.Background(), fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if len(sender.Sent()) != 0 {
		t.Fatalf("sent = %d, want 0", len(sender.Sent()))
	}
	if provider.calls != 0 {
		t.Fatalf("provider calls = %d, want 0", provider.calls)
	}
	if got := loadFixtureLead(t, db, f); got.Status != store.LeadOptedOut {
		t.Fatalf("lead status = %q, want opted_out", got.Status)
	}
	conversation, err := store.GetConversation(context.Background(), db.Pool, f.client.ID, f.conversation.ID)
	if err != nil {
		t.Fatalf("load conversation: %v", err)
	}
	if !conversation.OptedOut {
		t.Fatal("conversation is not opted out")
	}
}

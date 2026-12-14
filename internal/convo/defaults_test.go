package convo

import (
	"context"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

func TestPGLocker(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "text", "Hello")
	locker := &PGLocker{DB: db}
	ctx := context.Background()

	locked, err := locker.IsLocked(ctx, f.client.ID, f.conversation.ID)
	if err != nil {
		t.Fatalf("check lock: %v", err)
	}
	if locked {
		t.Fatal("conversation should not be locked")
	}

	until := time.Now().Add(time.Hour)
	if err := store.SetTakeoverUntil(ctx, db.Pool, f.client.ID, f.conversation.ID, &until); err != nil {
		t.Fatalf("set takeover: %v", err)
	}
	locked, err = locker.IsLocked(ctx, f.client.ID, f.conversation.ID)
	if err != nil {
		t.Fatalf("check lock: %v", err)
	}
	if !locked {
		t.Fatal("conversation should be locked")
	}

	past := time.Now().Add(-time.Hour)
	if err := store.SetTakeoverUntil(ctx, db.Pool, f.client.ID, f.conversation.ID, &past); err != nil {
		t.Fatalf("set past takeover: %v", err)
	}
	locked, err = locker.IsLocked(ctx, f.client.ID, f.conversation.ID)
	if err != nil {
		t.Fatalf("check expired lock: %v", err)
	}
	if locked {
		t.Fatal("expired takeover should not lock")
	}
}

func TestNoopDefaults(t *testing.T) {
	allowed, err := (NoopLimiter{}).Allow(context.Background(), "key", 1, time.Minute)
	if err != nil || !allowed {
		t.Fatalf("NoopLimiter = %v, %v", allowed, err)
	}
	if err := (NoopFollowUps{}).ScheduleFollowUps(context.Background(), nil, store.Lead{}, store.Conversation{}); err != nil {
		t.Fatalf("NoopFollowUps: %v", err)
	}
}

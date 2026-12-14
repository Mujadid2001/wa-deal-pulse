package convo

import (
	"context"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/llm"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

func TestHandleInboundRestoresExpiredTakeoverStatus(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "text", "Any update?")

	ctx := context.Background()
	if err := store.SetLeadStatus(ctx, db.Pool, f.client.ID, f.lead.ID, store.LeadHumanActive); err != nil {
		t.Fatalf("set human active: %v", err)
	}
	expired := clk.Now().Add(-time.Hour)
	if err := store.SetTakeoverUntil(ctx, db.Pool, f.client.ID, f.conversation.ID, &expired); err != nil {
		t.Fatalf("set expired takeover: %v", err)
	}
	if err := store.InsertAuditEvent(ctx, db.Pool, f.client.ID, "takeover_set",
		map[string]string{"previous_status": store.LeadQualified}); err != nil {
		t.Fatalf("insert takeover audit: %v", err)
	}

	provider := &scriptedProvider{responses: []llm.Response{
		{Reply: "We can help.", NextAction: "answer", Confidence: 0.8},
	}}
	sender := newFakeSender(t)
	handler := newHandler(db, keyring, sender, provider,
		&fakeLocker{}, &fakeLimiter{}, &jobs.FakeEnqueuer{}, &fakeFollowUps{}, clk)

	if err := handler.HandleInbound(ctx, fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("handle: %v", err)
	}

	lead := loadFixtureLead(t, db, f)
	if lead.Status != store.LeadQualified {
		t.Fatalf("status = %q, want qualified restored from audit", lead.Status)
	}
	if provider.calls != 1 || len(sender.Sent()) != 1 {
		t.Fatalf("provider calls = %d, sent = %d", provider.calls, len(sender.Sent()))
	}
}

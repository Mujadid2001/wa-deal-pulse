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

func TestHandleInboundLLMErrorSendsFallbackAndMarksNeedsReview(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "text", "Hello")

	provider := &scriptedProvider{errs: []error{errors.New("llm down")}}
	sender := newFakeSender(t)
	enqueuer := &jobs.FakeEnqueuer{}
	handler := newHandler(db, keyring, sender, provider,
		&fakeLocker{}, &fakeLimiter{}, enqueuer, &fakeFollowUps{}, clk)

	if err := handler.HandleInbound(context.Background(), fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("handle: %v", err)
	}

	sent := sender.Sent()
	if len(sent) != 1 || sent[0].Body != "fallback text" {
		t.Fatalf("sent = %+v", sent)
	}
	lead := loadFixtureLead(t, db, f)
	if lead.Status != store.LeadNeedsReview {
		t.Fatalf("status = %q, want needs_review", lead.Status)
	}
	if _, err := store.LatestAuditEvent(context.Background(), db.Pool, f.client.ID, "llm_failed", "", ""); err != nil {
		t.Fatalf("llm_failed audit missing: %v", err)
	}
	if enqueuer.Len() != 1 {
		t.Fatalf("enqueued = %d, want 1", enqueuer.Len())
	}
}

func TestHandleInboundLLMErrorLockFlipBlocksFallback(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "text", "Hello")

	locker := &fakeLocker{results: []bool{false, true}}
	provider := &scriptedProvider{errs: []error{errors.New("llm down")}}
	sender := newFakeSender(t)
	enqueuer := &jobs.FakeEnqueuer{}
	handler := newHandler(db, keyring, sender, provider,
		locker, &fakeLimiter{}, enqueuer, &fakeFollowUps{}, clk)

	if err := handler.HandleInbound(context.Background(), fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if len(sender.Sent()) != 0 {
		t.Fatalf("sent = %d, want 0", len(sender.Sent()))
	}
	if enqueuer.Len() != 0 {
		t.Fatalf("enqueued = %d, want 0", enqueuer.Len())
	}
	if _, err := store.LatestAuditEvent(context.Background(), db.Pool, f.client.ID, "llm_failed", "", ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("llm_failed audit = %v, want not found", err)
	}
}

func TestHandleInboundMissingLLMKeyUsesFallback(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "text", "Hello")
	if _, err := db.Pool.Exec(context.Background(),
		`DELETE FROM client_secrets WHERE client_id = $1 AND kind = $2`,
		f.client.ID, store.SecretLLMKey); err != nil {
		t.Fatalf("delete llm key: %v", err)
	}

	provider := &scriptedProvider{}
	sender := newFakeSender(t)
	handler := newHandler(db, keyring, sender, provider,
		&fakeLocker{}, &fakeLimiter{}, &jobs.FakeEnqueuer{}, &fakeFollowUps{}, clk)

	if err := handler.HandleInbound(context.Background(), fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if len(sender.Sent()) != 1 || sender.Sent()[0].Body != "fallback text" {
		t.Fatalf("sent = %+v", sender.Sent())
	}
	if provider.calls != 0 {
		t.Fatalf("provider calls = %d, want 0", provider.calls)
	}
}

func TestHandleInboundRetriesBadValidationOnce(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "text", "Hello")

	provider := &scriptedProvider{responses: []llm.Response{
		{Reply: "", NextAction: "answer"},
		{Reply: "Valid reply", NextAction: "answer", Confidence: 0.7},
	}}
	sender := newFakeSender(t)
	handler := newHandler(db, keyring, sender, provider,
		&fakeLocker{}, &fakeLimiter{}, &jobs.FakeEnqueuer{}, &fakeFollowUps{}, clk)

	if err := handler.HandleInbound(context.Background(), fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if provider.calls != 2 {
		t.Fatalf("provider calls = %d, want 2", provider.calls)
	}
	if len(sender.Sent()) != 1 || sender.Sent()[0].Body != "Valid reply" {
		t.Fatalf("sent = %+v", sender.Sent())
	}
}

func TestHandleInboundDuplicateFallbackJobSendsOnce(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "text", "Hello")

	provider := &scriptedProvider{errs: []error{errors.New("llm down"), errors.New("llm down")}}
	sender := newFakeSender(t)
	enqueuer := &jobs.FakeEnqueuer{}
	handler := newHandler(db, keyring, sender, provider,
		&fakeLocker{}, &fakeLimiter{}, enqueuer, &fakeFollowUps{}, clk)
	ctx := context.Background()

	if err := handler.HandleInbound(ctx, fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("first handle: %v", err)
	}
	if err := handler.HandleInbound(ctx, fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("duplicate handle: %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", provider.calls)
	}
	if len(sender.Sent()) != 1 {
		t.Fatalf("sent = %d, want 1", len(sender.Sent()))
	}
}

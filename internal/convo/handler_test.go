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

func TestHandleInboundThreeTurnsReachesQualified(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "text", "Hi")

	provider := &scriptedProvider{responses: []llm.Response{
		{Reply: "What service do you need?", NextAction: "ask_question", Confidence: 0.8},
		{
			Reply:      "What budget are you working with?",
			Extraction: llm.Extraction{ServiceNeeded: "website"},
			NextAction: "ask_question",
			Confidence: 0.8,
		},
		{
			Reply:      "Perfect, let's book a call.",
			Extraction: llm.Extraction{ServiceNeeded: "website", Budget: "500", Urgency: "high"},
			NextAction: "offer_slot",
			Confidence: 0.9,
		},
	}}
	sender := newFakeSender(t)
	enqueuer := &jobs.FakeEnqueuer{}
	followUps := &fakeFollowUps{}
	handler := newHandler(db, keyring, sender, provider, &fakeLocker{}, &fakeLimiter{}, enqueuer, followUps, clk)
	ctx := context.Background()

	if err := handler.HandleInbound(ctx, fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("turn 1: %v", err)
	}
	lead := loadFixtureLead(t, db, f)
	if lead.Status != store.LeadQualifying {
		t.Fatalf("turn 1 status = %q, want qualifying", lead.Status)
	}

	second := addInbound(t, db, clk, f.client.ID, f.conversation.ID, "wamid-in-2", "text", "I need a website")
	if err := handler.HandleInbound(ctx, jobs.HandleInbound{
		ClientID: f.client.ID, ConversationID: f.conversation.ID, MessageID: second.ID,
	}, jobs.Meta{}); err != nil {
		t.Fatalf("turn 2: %v", err)
	}
	lead = loadFixtureLead(t, db, f)
	if lead.ServiceNeeded == nil || *lead.ServiceNeeded != "website" {
		t.Fatalf("turn 2 service = %v", lead.ServiceNeeded)
	}
	if lead.Status != store.LeadQualifying {
		t.Fatalf("turn 2 status = %q, want qualifying", lead.Status)
	}

	third := addInbound(t, db, clk, f.client.ID, f.conversation.ID, "wamid-in-3", "text", "Budget 500 and it is urgent")
	if err := handler.HandleInbound(ctx, jobs.HandleInbound{
		ClientID: f.client.ID, ConversationID: f.conversation.ID, MessageID: third.ID,
	}, jobs.Meta{}); err != nil {
		t.Fatalf("turn 3: %v", err)
	}

	lead = loadFixtureLead(t, db, f)
	if lead.Status != store.LeadQualified {
		t.Fatalf("turn 3 status = %q, want qualified", lead.Status)
	}
	if lead.Score != "hot" {
		t.Fatalf("turn 3 score = %q, want hot", lead.Score)
	}
	if lead.Budget == nil || *lead.Budget != "500" {
		t.Fatalf("turn 3 budget = %v", lead.Budget)
	}
	if provider.lastRequest.Lead.ServiceNeeded != "website" {
		t.Fatalf("turn 3 request service = %q", provider.lastRequest.Lead.ServiceNeeded)
	}
	if len(sender.Sent()) != 3 {
		t.Fatalf("sent = %d, want 3", len(sender.Sent()))
	}
	if followUps.calls != 1 {
		t.Fatalf("follow-up scheduling calls = %d, want 1", followUps.calls)
	}
	if enqueuer.Len() != 3 {
		t.Fatalf("enqueued = %d, want 3 SyncLead jobs", enqueuer.Len())
	}
}

func TestHandleInboundDuplicateJobRepliesOnce(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "text", "Hello")

	provider := &scriptedProvider{responses: []llm.Response{
		{Reply: "Hi there!", NextAction: "ask_question", Confidence: 0.8},
	}}
	sender := newFakeSender(t)
	handler := newHandler(db, keyring, sender, provider,
		&fakeLocker{}, &fakeLimiter{}, &jobs.FakeEnqueuer{}, &fakeFollowUps{}, clk)
	ctx := context.Background()

	if err := handler.HandleInbound(ctx, fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("first handle: %v", err)
	}
	if err := handler.HandleInbound(ctx, fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("duplicate handle: %v", err)
	}
	if len(sender.Sent()) != 1 {
		t.Fatalf("sent = %d, want 1", len(sender.Sent()))
	}
	if provider.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", provider.calls)
	}
}

func TestHandleInboundOptOut(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "text", "  STOP ")

	followUp := &store.FollowUp{
		LeadID:      f.lead.ID,
		Kind:        "first",
		Anchor:      time.Now(),
		ScheduledAt: time.Now().Add(time.Hour),
	}
	if err := store.InsertFollowUp(context.Background(), db.Pool, f.client.ID, followUp); err != nil {
		t.Fatalf("insert follow up: %v", err)
	}

	sender := newFakeSender(t)
	provider := &scriptedProvider{}
	handler := newHandler(db, keyring, sender, provider,
		&fakeLocker{}, &fakeLimiter{}, &jobs.FakeEnqueuer{}, &fakeFollowUps{}, clk)

	if err := handler.HandleInbound(context.Background(), fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if len(sender.Sent()) != 0 {
		t.Fatalf("sent = %d, want 0", len(sender.Sent()))
	}
	if provider.calls != 0 {
		t.Fatalf("provider calls = %d, want 0", provider.calls)
	}
	lead := loadFixtureLead(t, db, f)
	if lead.Status != store.LeadOptedOut {
		t.Fatalf("status = %q, want opted_out", lead.Status)
	}
	conversation, err := store.GetConversation(context.Background(), db.Pool, f.client.ID, f.conversation.ID)
	if err != nil {
		t.Fatalf("load conversation: %v", err)
	}
	if !conversation.OptedOut {
		t.Fatal("conversation is not opted out")
	}
	pending, err := store.ListPendingFollowUps(context.Background(), db.Pool, f.client.ID, f.lead.ID)
	if err != nil {
		t.Fatalf("list pending follow ups: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending follow ups = %d, want 0", len(pending))
	}
	if _, err := store.LatestAuditEvent(context.Background(), db.Pool, f.client.ID, "opted_out", "", ""); err != nil {
		t.Fatalf("opted_out audit missing: %v", err)
	}
}

func TestHandleInboundMediaRequestsHuman(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "image", "")

	sender := newFakeSender(t)
	provider := &scriptedProvider{}
	handler := newHandler(db, keyring, sender, provider,
		&fakeLocker{}, &fakeLimiter{}, &jobs.FakeEnqueuer{}, &fakeFollowUps{}, clk)

	if err := handler.HandleInbound(context.Background(), fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("handle: %v", err)
	}
	sent := sender.Sent()
	if len(sent) != 1 || sent[0].Body != mediaAcknowledgement {
		t.Fatalf("sent = %+v", sent)
	}
	if provider.calls != 0 {
		t.Fatalf("provider calls = %d, want 0", provider.calls)
	}
	if _, err := store.LatestAuditEvent(context.Background(), db.Pool, f.client.ID, "needs_human_review", "", ""); err != nil {
		t.Fatalf("needs_human_review audit missing: %v", err)
	}
}

func TestHandleInboundExtractionNeverErasesKnownValues(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "text", "Hello")

	name, service, budget, urgency := "Ali", "website", "500", "high"
	if err := store.UpdateLeadExtraction(context.Background(), db.Pool, f.client.ID, f.lead.ID, store.LeadUpdate{
		Name: &name, ServiceNeeded: &service, Budget: &budget, Urgency: &urgency,
		Status: store.LeadQualified, Score: "hot",
	}); err != nil {
		t.Fatalf("seed lead: %v", err)
	}

	provider := &scriptedProvider{responses: []llm.Response{
		{Reply: "Thanks!", NextAction: "answer", Confidence: 0.8},
	}}
	sender := newFakeSender(t)
	handler := newHandler(db, keyring, sender, provider,
		&fakeLocker{}, &fakeLimiter{}, &jobs.FakeEnqueuer{}, &fakeFollowUps{}, clk)

	if err := handler.HandleInbound(context.Background(), fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("handle: %v", err)
	}
	lead := loadFixtureLead(t, db, f)
	if deref(lead.Name) != name || deref(lead.ServiceNeeded) != service ||
		deref(lead.Budget) != budget || deref(lead.Urgency) != urgency {
		t.Fatalf("lead fields were erased: %+v", lead)
	}
}

func TestHandleInboundDuplicateMediaJobAcknowledgesOnce(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "image", "")

	sender := newFakeSender(t)
	handler := newHandler(db, keyring, sender, &scriptedProvider{},
		&fakeLocker{}, &fakeLimiter{}, &jobs.FakeEnqueuer{}, &fakeFollowUps{}, clk)
	ctx := context.Background()

	if err := handler.HandleInbound(ctx, fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("first handle: %v", err)
	}
	if err := handler.HandleInbound(ctx, fakeJob(f), jobs.Meta{}); err != nil {
		t.Fatalf("duplicate handle: %v", err)
	}
	if len(sender.Sent()) != 1 {
		t.Fatalf("sent = %d, want 1", len(sender.Sent()))
	}
	messages, err := store.ListMessages(ctx, db.Pool, f.client.ID, f.conversation.ID)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	outbound := 0
	for _, message := range messages {
		if message.Direction == "out" {
			outbound++
		}
	}
	if outbound != 1 {
		t.Fatalf("outbound messages = %d, want 1", outbound)
	}
}

func TestHandleInboundRejectsWrongClientJob(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	clk := clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	f := newFixture(t, db, keyring, clk, "text", "Hello")

	other := &store.Client{Name: "Other"}
	if err := store.CreateClient(context.Background(), db.Pool, other); err != nil {
		t.Fatalf("create other client: %v", err)
	}
	sender := newFakeSender(t)
	handler := newHandler(db, keyring, sender, &scriptedProvider{},
		&fakeLocker{}, &fakeLimiter{}, &jobs.FakeEnqueuer{}, &fakeFollowUps{}, clk)
	job := fakeJob(f)
	job.ClientID = other.ID

	if err := handler.HandleInbound(context.Background(), job, jobs.Meta{}); err == nil {
		t.Fatal("expected wrong-client job to fail")
	}
	if len(sender.Sent()) != 0 {
		t.Fatalf("sent = %d, want 0", len(sender.Sent()))
	}
}

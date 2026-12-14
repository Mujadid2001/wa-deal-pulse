package followup

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

func TestWorkerSendsFirstText(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	f := newFixture(t, db, keyring)
	ctx := context.Background()
	setLeadService(t, db, f, "website")

	firstAt := f.anchor.Add(22 * time.Hour)
	insertRow(t, db, f, FollowUpFirst, f.anchor, firstAt)
	clk := fakeClock(f.anchor.Add(23*time.Hour + 30*time.Minute))
	provider := &scriptedProvider{}
	sender := newSender(t)
	worker := &Worker{
		DB: db, Keyring: keyring, Sender: sender, Provider: provider,
		Locker: &fakeLocker{}, Enqueuer: &jobs.FakeEnqueuer{}, Clock: clk,
		Model: "test-model", WATemplateFollowup: "followup_nudge",
	}

	if err := worker.Run(ctx, jobs.FollowUp{
		ClientID: f.client.ID, LeadID: f.lead.ID, FollowUpKind: FollowUpFirst,
		Anchor: f.anchor, ScheduledAt: firstAt,
	}, jobs.Meta{}); err != nil {
		t.Fatalf("run first: %v", err)
	}
	if provider.calls != 1 || provider.lastRequest.Purpose != "followup" {
		t.Fatalf("provider calls=%d purpose=%q", provider.calls, provider.lastRequest.Purpose)
	}
	if got := loadLead(t, db, f).Status; got != store.LeadFollowUpSent {
		t.Fatalf("lead status = %q, want follow_up_sent", got)
	}
	sent := sender.Sent()
	if len(sent) != 1 || sent[0].Type != "text" || !strings.Contains(sent[0].Body, "website") {
		t.Fatalf("sent = %+v", sent)
	}
	if row := loadRow(t, db, f, FollowUpFirst, f.anchor); row.Status != "sent" {
		t.Fatalf("first row status = %q, want sent", row.Status)
	}
}

func TestWorkerSendsFinalTemplateAndStopsAtMax(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	f := newFixture(t, db, keyring)
	ctx := context.Background()
	setLeadService(t, db, f, "website")

	firstRow := insertRow(t, db, f, FollowUpFirst, f.anchor, f.anchor.Add(22*time.Hour))
	if err := store.MarkFollowUpSent(ctx, db.Pool, f.lead.ClientID, firstRow.ID); err != nil {
		t.Fatalf("mark first sent: %v", err)
	}

	finalAt := f.anchor.Add(72 * time.Hour)
	insertRow(t, db, f, FollowUpFinal, f.anchor, finalAt)
	sender := newSender(t)
	worker := &Worker{
		DB: db, Keyring: keyring, Sender: sender, Provider: &scriptedProvider{},
		Locker: &fakeLocker{}, Enqueuer: &jobs.FakeEnqueuer{}, Clock: fakeClock(finalAt),
		Model: "test-model", WATemplateFollowup: "followup_nudge",
	}

	if err := worker.Run(ctx, jobs.FollowUp{
		ClientID: f.client.ID, LeadID: f.lead.ID, FollowUpKind: FollowUpFinal,
		Anchor: f.anchor, ScheduledAt: finalAt,
	}, jobs.Meta{}); err != nil {
		t.Fatalf("run final: %v", err)
	}
	if got := loadLead(t, db, f).Status; got != store.LeadCold {
		t.Fatalf("lead status = %q, want cold", got)
	}
	sent := sender.Sent()
	if len(sent) != 1 || sent[0].Type != "template" || sent[0].Template != "followup_nudge" ||
		sent[0].Language != "en" || len(sent[0].Params) != 2 ||
		sent[0].Params[0] != "Ali" || sent[0].Params[1] != "website" {
		t.Fatalf("final send = %+v", sent)
	}

	thirdAnchor := f.anchor.Add(100 * time.Hour)
	thirdAt := thirdAnchor.Add(72 * time.Hour)
	insertRow(t, db, f, FollowUpFinal, thirdAnchor, thirdAt)
	worker.Clock = fakeClock(thirdAt)
	if err := worker.Run(ctx, jobs.FollowUp{
		ClientID: f.client.ID, LeadID: f.lead.ID, FollowUpKind: FollowUpFinal,
		Anchor: thirdAnchor, ScheduledAt: thirdAt,
	}, jobs.Meta{}); err != nil {
		t.Fatalf("run third: %v", err)
	}
	if len(sender.Sent()) != 1 {
		t.Fatalf("sent after third = %d, want 1", len(sender.Sent()))
	}
	thirdRow := loadRow(t, db, f, FollowUpFinal, thirdAnchor)
	if thirdRow.Status != "skipped" || thirdRow.SkipReason == nil || *thirdRow.SkipReason != "max_follow_ups" {
		t.Fatalf("third row = %+v, want skipped max_follow_ups", thirdRow)
	}
}
func TestWorkerUsesFixedFallbackWhenLLMFails(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	f := newFixture(t, db, keyring)
	ctx := context.Background()
	setLeadService(t, db, f, "website")
	scheduled := f.anchor.Add(22 * time.Hour)
	insertRow(t, db, f, FollowUpFirst, f.anchor, scheduled)

	sender := newSender(t)
	provider := &scriptedProvider{errs: []error{errors.New("llm down")}}
	worker := &Worker{
		DB: db, Keyring: keyring, Sender: sender, Provider: provider,
		Locker: &fakeLocker{}, Enqueuer: &jobs.FakeEnqueuer{},
		Clock: fakeClock(f.anchor.Add(23*time.Hour + 30*time.Minute)), Model: "test-model",
	}

	if err := worker.Run(ctx, jobs.FollowUp{
		ClientID: f.client.ID, LeadID: f.lead.ID, FollowUpKind: FollowUpFirst,
		Anchor: f.anchor, ScheduledAt: scheduled,
	}, jobs.Meta{}); err != nil {
		t.Fatalf("run: %v", err)
	}
	sent := sender.Sent()
	want := "Hi Ali, just checking in about website. Happy to help whenever you are ready."
	if len(sent) != 1 || sent[0].Body != want {
		t.Fatalf("sent = %+v, want body %q", sent, want)
	}
}

func TestWorkerSnoozesOutsideBusinessHours(t *testing.T) {
	db := newTestDB(t)
	f := newFixture(t, db, testKeyring(t))
	ctx := context.Background()
	scheduled := f.anchor.Add(22 * time.Hour)
	insertRow(t, db, f, FollowUpFirst, f.anchor, scheduled)

	sender := newSender(t)
	provider := &scriptedProvider{}
	worker := &Worker{
		DB: db, Keyring: testKeyring(t), Sender: sender, Provider: provider,
		Locker: &fakeLocker{}, Enqueuer: &jobs.FakeEnqueuer{},
		Clock: fakeClock(scheduled), Model: "test-model",
	}
	err := worker.Run(ctx, jobs.FollowUp{
		ClientID: f.client.ID, LeadID: f.lead.ID, FollowUpKind: FollowUpFirst,
		Anchor: f.anchor, ScheduledAt: scheduled,
	}, jobs.Meta{})
	if err == nil || !strings.Contains(err.Error(), "snooze") {
		t.Fatalf("error = %v, want snooze", err)
	}
	if len(sender.Sent()) != 0 || provider.calls != 0 {
		t.Fatalf("sent=%d provider_calls=%d, want 0", len(sender.Sent()), provider.calls)
	}
	if row := loadRow(t, db, f, FollowUpFirst, f.anchor); row.Status != "scheduled" {
		t.Fatalf("row status = %q, want scheduled", row.Status)
	}
}

func TestWorkerRechecksLockImmediatelyBeforeSending(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	f := newFixture(t, db, keyring)
	ctx := context.Background()
	setLeadService(t, db, f, "website")
	scheduled := f.anchor.Add(22 * time.Hour)
	insertRow(t, db, f, FollowUpFirst, f.anchor, scheduled)

	sender := newSender(t)
	provider := &scriptedProvider{}
	worker := &Worker{
		DB: db, Keyring: keyring, Sender: sender, Provider: provider,
		Locker:   &fakeLocker{results: []bool{false, true}},
		Enqueuer: &jobs.FakeEnqueuer{},
		Clock:    fakeClock(f.anchor.Add(23*time.Hour + 30*time.Minute)), Model: "test-model",
	}
	if err := worker.Run(ctx, jobs.FollowUp{
		ClientID: f.client.ID, LeadID: f.lead.ID, FollowUpKind: FollowUpFirst,
		Anchor: f.anchor, ScheduledAt: scheduled,
	}, jobs.Meta{}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if provider.calls != 1 || len(sender.Sent()) != 0 {
		t.Fatalf("provider_calls=%d sent=%d, want 1/0", provider.calls, len(sender.Sent()))
	}
	row := loadRow(t, db, f, FollowUpFirst, f.anchor)
	if row.Status != "skipped" || row.SkipReason == nil || *row.SkipReason != "locked" {
		t.Fatalf("row = %+v, want skipped locked", row)
	}
}

func setLeadService(t *testing.T, db *store.DB, f fixture, service string) {
	t.Helper()
	if err := store.UpdateLeadExtraction(context.Background(), db.Pool, f.client.ID, f.lead.ID, store.LeadUpdate{
		ServiceNeeded: &service,
	}); err != nil {
		t.Fatalf("set lead service: %v", err)
	}
}

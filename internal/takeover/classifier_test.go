package takeover

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

func TestClassifierIgnoresOwnMessage(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	f := newFixture(t, db, keyring)
	ctx := context.Background()

	waID := "wamid-ai"
	_, inserted, err := store.InsertMessage(ctx, db.Pool, f.client.ID, store.Message{
		ConversationID: f.conversation.ID,
		Direction:      "out",
		SenderType:     "ai",
		MsgType:        "text",
		Body:           "hello",
		WAMessageID:    &waID,
		CreatedAt:      testClock().Now(),
	})
	if err != nil || !inserted {
		t.Fatalf("insert ai message: %v, inserted=%v", err, inserted)
	}

	classifier := &Classifier{DB: db, Clock: testClock(), Logger: testLogger(), TakeoverHours: 24}
	job := jobs.ClassifyEcho{NumberID: f.number.ID, WAMessageID: waID, CustomerPhone: f.lead.Phone}
	if err := classifier.ClassifyEcho(ctx, job, jobs.Meta{Attempt: 2}); err != nil {
		t.Fatalf("classify ai echo: %v", err)
	}

	if got := loadLead(t, db, f); got.Status != store.LeadNew {
		t.Fatalf("lead status = %q, want new", got.Status)
	}
	if got := loadConversation(t, db, f.client.ID, f.conversation.ID); got.TakeoverUntil != nil {
		t.Fatal("ai echo set a takeover lock")
	}
}

func TestClassifierSnoozesUnknownEchoThenLocks(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	f := newFixture(t, db, keyring)
	ctx := context.Background()
	clk := testClock()

	followUp := &store.FollowUp{
		LeadID:      f.lead.ID,
		Kind:        "first",
		Anchor:      clk.Now(),
		ScheduledAt: clk.Now().Add(time.Hour),
	}
	if err := store.InsertFollowUp(ctx, db.Pool, f.client.ID, followUp); err != nil {
		t.Fatalf("insert follow up: %v", err)
	}

	classifier := &Classifier{DB: db, Clock: clk, Logger: testLogger(), TakeoverHours: 24}
	job := jobs.ClassifyEcho{
		NumberID:      f.number.ID,
		WAMessageID:   "wamid-echo",
		CustomerPhone: f.lead.Phone,
		Body:          "I can help",
		At:            clk.Now(),
	}

	err := classifier.ClassifyEcho(ctx, job, jobs.Meta{Attempt: 1})
	if err == nil || !strings.Contains(err.Error(), "snooze for 5s") {
		t.Fatalf("first attempt error = %v, want snooze", err)
	}
	if _, err := store.GetMessageByWAID(ctx, db.Pool, f.client.ID, job.WAMessageID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("message after snooze lookup = %v, want not found", err)
	}

	if err := classifier.ClassifyEcho(ctx, job, jobs.Meta{Attempt: 2}); err != nil {
		t.Fatalf("second attempt: %v", err)
	}

	if got := loadLead(t, db, f); got.Status != store.LeadHumanActive {
		t.Fatalf("lead status = %q, want human_active", got.Status)
	}
	if got := loadConversation(t, db, f.client.ID, f.conversation.ID); got.TakeoverUntil == nil {
		t.Fatal("human echo did not lock the conversation")
	}
	message, err := store.GetMessageByWAID(ctx, db.Pool, f.client.ID, job.WAMessageID)
	if err != nil {
		t.Fatalf("load human message: %v", err)
	}
	if message.SenderType != "human" || message.Direction != "out" {
		t.Fatalf("message = %+v, want outgoing human", message)
	}
	pending, err := store.ListPendingFollowUps(ctx, db.Pool, f.client.ID, f.lead.ID)
	if err != nil {
		t.Fatalf("list pending follow ups: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending follow ups = %d, want 0", len(pending))
	}
	event, err := store.LatestAuditEvent(ctx, db.Pool, f.client.ID, "takeover_set", "", "")
	if err != nil {
		t.Fatalf("takeover audit: %v", err)
	}
	if !strings.Contains(string(event.Payload), store.LeadNew) {
		t.Fatalf("audit payload = %s, want previous status new", event.Payload)
	}
}

func TestOwnerPauseAndResume(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	f := newFixture(t, db, keyring)
	ctx := context.Background()
	if err := store.SetLeadStatus(ctx, db.Pool, f.client.ID, f.lead.ID, store.LeadQualified); err != nil {
		t.Fatalf("seed lead status: %v", err)
	}

	sender := newSender(t)
	classifier := &Classifier{
		DB: db, Keyring: keyring, Sender: sender,
		Clock: testClock(), Logger: testLogger(), TakeoverHours: 24,
	}

	pause := jobs.OwnerCommand{NumberID: f.number.ID, Text: "/pause +92 300-123-4567"}
	if err := classifier.OwnerCommand(ctx, pause, jobs.Meta{}); err != nil {
		t.Fatalf("pause: %v", err)
	}
	sent := sender.Sent()
	if len(sent) != 1 || sent[0].Body != "Paused 923001234567" || sent[0].To != "923009999999" {
		t.Fatalf("pause replies = %+v", sent)
	}
	if got := loadLead(t, db, f); got.Status != store.LeadHumanActive {
		t.Fatalf("lead status = %q, want human_active", got.Status)
	}
	if got := loadConversation(t, db, f.client.ID, f.conversation.ID); got.TakeoverUntil == nil {
		t.Fatal("pause did not lock conversation")
	}
	event, err := store.LatestAuditEvent(ctx, db.Pool, f.client.ID, "takeover_set", "", "")
	if err != nil {
		t.Fatalf("takeover audit: %v", err)
	}
	if !strings.Contains(string(event.Payload), store.LeadQualified) {
		t.Fatalf("audit payload = %s, want previous status qualified", event.Payload)
	}

	resume := jobs.OwnerCommand{NumberID: f.number.ID, Text: "/resume 92 300 123 4567"}
	if err := classifier.OwnerCommand(ctx, resume, jobs.Meta{}); err != nil {
		t.Fatalf("resume: %v", err)
	}
	sent = sender.Sent()
	if len(sent) != 2 || sent[1].Body != "Resumed 923001234567" {
		t.Fatalf("resume replies = %+v", sent)
	}
	if got := loadLead(t, db, f); got.Status != store.LeadQualified {
		t.Fatalf("restored status = %q, want qualified", got.Status)
	}
	if got := loadConversation(t, db, f.client.ID, f.conversation.ID); got.TakeoverUntil != nil {
		t.Fatal("resume did not clear conversation lock")
	}

	unknown := jobs.OwnerCommand{NumberID: f.number.ID, Text: "/nope 923001234567"}
	if err := classifier.OwnerCommand(ctx, unknown, jobs.Meta{}); err != nil {
		t.Fatalf("unknown command: %v", err)
	}
	sent = sender.Sent()
	if len(sent) != 3 || sent[2].Body != unknownCommandReply {
		t.Fatalf("unknown reply = %+v", sent)
	}
}

func TestOwnerPauseTwicePreservesPreviousStatus(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	f := newFixture(t, db, keyring)
	ctx := context.Background()
	if err := store.SetLeadStatus(ctx, db.Pool, f.client.ID, f.lead.ID, store.LeadQualified); err != nil {
		t.Fatalf("seed lead status: %v", err)
	}

	classifier := &Classifier{
		DB: db, Keyring: keyring, Sender: newSender(t),
		Clock: testClock(), Logger: testLogger(), TakeoverHours: 24,
	}
	pause := jobs.OwnerCommand{NumberID: f.number.ID, Text: "/pause 923001234567"}
	for i := 0; i < 2; i++ {
		if err := classifier.OwnerCommand(ctx, pause, jobs.Meta{}); err != nil {
			t.Fatalf("pause %d: %v", i+1, err)
		}
	}

	resume := jobs.OwnerCommand{NumberID: f.number.ID, Text: "/resume 923001234567"}
	if err := classifier.OwnerCommand(ctx, resume, jobs.Meta{}); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if got := loadLead(t, db, f); got.Status != store.LeadQualified {
		t.Fatalf("restored status = %q, want qualified", got.Status)
	}
}

func TestHandlerAliasesDelegateToClassifier(t *testing.T) {
	classifier := &Classifier{}
	if err := classifier.HandleClassifyEcho(context.Background(), jobs.ClassifyEcho{}, jobs.Meta{}); err == nil {
		t.Fatal("HandleClassifyEcho = nil, want configuration error")
	}
	if err := classifier.HandleOwnerCommand(context.Background(), jobs.OwnerCommand{}, jobs.Meta{}); err == nil {
		t.Fatal("HandleOwnerCommand = nil, want configuration error")
	}
}

func TestOwnerResumeDoesNotOverrideOptOut(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	f := newFixture(t, db, keyring)
	ctx := context.Background()
	if err := store.SetLeadStatus(ctx, db.Pool, f.client.ID, f.lead.ID, store.LeadQualified); err != nil {
		t.Fatalf("seed lead status: %v", err)
	}

	classifier := &Classifier{
		DB: db, Keyring: keyring, Sender: newSender(t),
		Clock: testClock(), Logger: testLogger(), TakeoverHours: 24,
	}
	pause := jobs.OwnerCommand{NumberID: f.number.ID, Text: "/pause 923001234567"}
	if err := classifier.OwnerCommand(ctx, pause, jobs.Meta{}); err != nil {
		t.Fatalf("pause: %v", err)
	}
	if err := store.SetLeadStatus(ctx, db.Pool, f.client.ID, f.lead.ID, store.LeadOptedOut); err != nil {
		t.Fatalf("set opted out: %v", err)
	}

	resume := jobs.OwnerCommand{NumberID: f.number.ID, Text: "/resume 923001234567"}
	if err := classifier.OwnerCommand(ctx, resume, jobs.Meta{}); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if got := loadLead(t, db, f); got.Status != store.LeadOptedOut {
		t.Fatalf("resumed status = %q, want opted_out", got.Status)
	}
}

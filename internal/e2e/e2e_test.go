package e2e

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

func TestDemoEndToEnd(t *testing.T) {
	e := newEnv(t)
	e.assertReplyWithinFiveSeconds(t)
	e.assertQualifiedAndSynced(t)
	e.assertHumanTakeoverPausesBot(t)
	e.assertOwnerResumeRestoresBot(t)
	e.assertOneFollowUpSent(t)
	e.assertStopOptsOut(t)
}

func (e *testEnv) assertReplyWithinFiveSeconds(t *testing.T) {
	t.Helper()
	e.tick()
	start := time.Now()
	e.sendInbound(t, customerPhone, "Ayesha", "Hi, I need to buy a 2-bed apartment")
	e.waitForOutboundCount(t, 1, 5*time.Second)
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("reply took %s, want under 5s", elapsed)
	}
	e.waitForInboundQueueIdle(t, 5*time.Second)
	if got := e.countOutbound(t); got != 1 {
		t.Fatalf("outbound count = %d, want 1", got)
	}
	e.waitForLeadStatus(t, store.LeadQualifying, 5*time.Second)
}

func (e *testEnv) assertQualifiedAndSynced(t *testing.T) {
	t.Helper()
	e.tick()
	e.sendInbound(t, customerPhone, "", "My budget is around $120,000")
	e.waitForOutboundCount(t, 2, 5*time.Second)
	e.waitForInboundQueueIdle(t, 5*time.Second)

	e.tick()
	e.sendInbound(t, customerPhone, "", "I need it as soon as possible")
	e.waitForOutboundCount(t, 3, 5*time.Second)
	e.waitForInboundQueueIdle(t, 5*time.Second)
	e.waitForLeadStatus(t, store.LeadQualified, 5*time.Second)

	lead, err := e.leadRaw()
	if err != nil {
		t.Fatalf("load lead: %v", err)
	}
	if lead.ServiceNeeded == nil || *lead.ServiceNeeded == "" ||
		lead.Budget == nil || *lead.Budget == "" ||
		lead.Urgency == nil || *lead.Urgency == "" {
		t.Fatalf("lead not fully qualified: %+v", lead)
	}
	waitFor(t, 6*time.Second, "qualified CSV row", e.csvHasQualifiedRow)
}

func (e *testEnv) assertHumanTakeoverPausesBot(t *testing.T) {
	t.Helper()
	e.tick()
	e.sendEcho(t, "I will handle this lead personally.")
	e.waitForLeadStatus(t, store.LeadHumanActive, 12*time.Second)

	beforeOut := e.countOutbound(t)
	beforeSender := len(e.sender.Sent())
	e.tick()
	e.sendInbound(t, customerPhone, "", "Hello? Are you there?")
	e.waitForInboundQueueIdle(t, 5*time.Second)
	time.Sleep(100 * time.Millisecond)

	if got := e.countOutbound(t); got != beforeOut {
		t.Fatalf("outbound count = %d, want unchanged %d", got, beforeOut)
	}
	if got := len(e.sender.Sent()); got != beforeSender {
		t.Fatalf("sent messages = %d, want unchanged %d", got, beforeSender)
	}
	e.waitForLeadStatus(t, store.LeadHumanActive, 2*time.Second)
}

func (e *testEnv) assertOwnerResumeRestoresBot(t *testing.T) {
	t.Helper()
	e.tick()
	e.sendInbound(t, ownerPhone, "", "/resume "+customerPhone)
	e.waitForLeadStatus(t, store.LeadQualified, 5*time.Second)
	conv, err := e.conversationRaw()
	if err != nil {
		t.Fatalf("load conversation: %v", err)
	}
	if conv.TakeoverUntil != nil {
		t.Fatalf("takeover_until = %v, want nil", conv.TakeoverUntil)
	}

	beforeOut := e.countOutbound(t)
	e.tick()
	e.sendInbound(t, customerPhone, "", "What is the price?")
	e.waitForOutboundCount(t, beforeOut+1, 5*time.Second)
	e.waitForInboundQueueIdle(t, 5*time.Second)
	e.waitForLeadStatus(t, store.LeadQualified, 5*time.Second)

	messages, err := e.messagesRaw()
	if err != nil {
		t.Fatalf("load messages: %v", err)
	}
	latest := latestOutboundBody(messages)
	if !strings.Contains(strings.ToLower(latest), "pricing") {
		t.Fatalf("latest outbound = %q, want pricing answer", latest)
	}
}

func (e *testEnv) assertOneFollowUpSent(t *testing.T) {
	t.Helper()
	lead, err := e.leadRaw()
	if err != nil {
		t.Fatalf("load lead: %v", err)
	}
	conv, err := e.conversationRaw()
	if err != nil || conv.LastInboundAt == nil {
		t.Fatalf("load conversation: %v", err)
	}
	at, ok := allowedFollowUpTime(*conv.LastInboundAt)
	if !ok {
		t.Fatal("could not find an allowed follow-up time inside the 24h window")
	}
	e.clock.Set(at)
	e.triggerFirstFollowUp(t)

	beforeSender := len(e.sender.Sent())
	beforeOut := e.countOutbound(t)
	waitFor(t, 8*time.Second, "first follow-up sent", func() (bool, error) {
		sent, err := store.CountSentFollowUps(context.Background(), e.db.Pool, e.client.ID, lead.ID)
		if err != nil {
			return false, err
		}
		count, err := e.countOutboundRaw()
		if err != nil {
			return false, err
		}
		return sent >= 1 && count >= beforeOut+1, nil
	})
	time.Sleep(500 * time.Millisecond)

	sent, err := store.CountSentFollowUps(context.Background(), e.db.Pool, e.client.ID, lead.ID)
	if err != nil {
		t.Fatalf("count sent follow-ups: %v", err)
	}
	if sent != 1 {
		t.Fatalf("sent follow-ups = %d, want 1", sent)
	}
	if got := len(e.sender.Sent()); got != beforeSender+1 {
		t.Fatalf("sent messages = %d, want %d", got, beforeSender+1)
	}
	if got := e.countOutbound(t); got != beforeOut+1 {
		t.Fatalf("outbound count = %d, want %d", got, beforeOut+1)
	}
	e.waitForLeadStatus(t, store.LeadFollowUpSent, 2*time.Second)
}

func (e *testEnv) assertStopOptsOut(t *testing.T) {
	t.Helper()
	e.tick()
	beforeOut := e.countOutbound(t)
	beforeSender := len(e.sender.Sent())
	e.sendInbound(t, customerPhone, "", "STOP")
	e.waitForLeadStatus(t, store.LeadOptedOut, 5*time.Second)
	e.waitForInboundQueueIdle(t, 5*time.Second)

	lead, err := e.leadRaw()
	if err != nil {
		t.Fatalf("load lead: %v", err)
	}
	conv, err := e.conversationRaw()
	if err != nil {
		t.Fatalf("load conversation: %v", err)
	}
	if !conv.OptedOut {
		t.Fatal("conversation not marked opted out")
	}
	pending, err := store.ListPendingFollowUps(context.Background(), e.db.Pool, e.client.ID, lead.ID)
	if err != nil {
		t.Fatalf("list pending follow-ups: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending follow-ups = %d, want 0", len(pending))
	}

	e.tick()
	e.sendInbound(t, customerPhone, "", "Hello again?")
	e.waitForInboundQueueIdle(t, 5*time.Second)
	time.Sleep(100 * time.Millisecond)
	if got := e.countOutbound(t); got != beforeOut {
		t.Fatalf("outbound count = %d, want unchanged %d", got, beforeOut)
	}
	if got := len(e.sender.Sent()); got != beforeSender {
		t.Fatalf("sent messages = %d, want unchanged %d", got, beforeSender)
	}
	e.waitForLeadStatus(t, store.LeadOptedOut, 2*time.Second)
}

func allowedFollowUpTime(anchor time.Time) (time.Time, bool) {
	loc, err := time.LoadLocation("Asia/Karachi")
	if err != nil {
		loc = time.FixedZone("PKT", 5*3600)
	}
	deadline := anchor.Add(24 * time.Hour)
	candidate := anchor.Add(22*time.Hour + 30*time.Minute)
	for candidate.Before(deadline) {
		local := candidate.In(loc)
		if local.Weekday() != time.Sunday && local.Hour() >= 9 && local.Hour() < 18 {
			return candidate.UTC(), true
		}
		candidate = candidate.Add(15 * time.Minute)
	}
	return time.Time{}, false
}

func latestOutboundBody(messages []store.Message) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Direction == "out" {
			return messages[i].Body
		}
	}
	return ""
}

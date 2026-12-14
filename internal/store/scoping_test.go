package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

type scopeFixture struct {
	client       *Client
	lead         Lead
	conversation Conversation
	message      Message
	followUp     FollowUp
}

func newScopeFixture(t *testing.T, db *DB, suffix string) scopeFixture {
	t.Helper()
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-scope-"+suffix)
	lead := createTestLead(t, db, client.ID, number.ID, "+6"+suffix+"000000")
	conv := createTestConversation(t, db, client.ID, lead.ID)

	waID := "wa-scope-" + suffix
	messageID, inserted, err := InsertMessage(ctx, db.Pool, client.ID, Message{
		ConversationID: conv.ID,
		Direction:      "in",
		SenderType:     "lead",
		Body:           "hello",
		WAMessageID:    &waID,
		CreatedAt:      time.Now().UTC(),
	})
	if err != nil || !inserted {
		t.Fatalf("insert scope message: inserted=%v err=%v", inserted, err)
	}
	anchor := time.Now().UTC().Truncate(time.Microsecond)
	followUp := FollowUp{LeadID: lead.ID, Kind: "first", Anchor: anchor, ScheduledAt: anchor.Add(time.Hour)}
	if err := InsertFollowUp(ctx, db.Pool, client.ID, &followUp); err != nil {
		t.Fatalf("insert scope follow-up: %v", err)
	}
	return scopeFixture{client: client, lead: lead, conversation: conv,
		message: Message{ID: messageID}, followUp: followUp}
}

func TestConversationAndMessageQueriesAreClientScoped(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	a := newScopeFixture(t, db, "1")
	b := newScopeFixture(t, db, "2")

	if _, err := GetOrCreateConversation(ctx, db.Pool, b.client.ID, a.lead.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-client get or create error = %v, want ErrNotFound", err)
	}
	if _, err := GetConversation(ctx, db.Pool, b.client.ID, a.conversation.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-client get conversation error = %v, want ErrNotFound", err)
	}

	now := time.Now().UTC()
	if err := UpdateConversationInbound(ctx, db.Pool, b.client.ID, a.conversation.ID, now); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-client update inbound error = %v, want ErrNotFound", err)
	}
	if err := UpdateConversationOutbound(ctx, db.Pool, b.client.ID, a.conversation.ID, now); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-client update outbound error = %v, want ErrNotFound", err)
	}
	if err := SetTakeoverUntil(ctx, db.Pool, b.client.ID, a.conversation.ID, &now); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-client set takeover error = %v, want ErrNotFound", err)
	}
	if err := SetOptedOut(ctx, db.Pool, b.client.ID, a.conversation.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-client set opted out error = %v, want ErrNotFound", err)
	}

	if _, inserted, err := InsertMessage(ctx, db.Pool, b.client.ID, Message{
		ConversationID: a.conversation.ID, Direction: "out", SenderType: "ai", Body: "nope",
	}); err != nil || inserted {
		t.Errorf("cross-client insert message: inserted=%v err=%v, want false nil", inserted, err)
	}
	messages, err := ListMessages(ctx, db.Pool, b.client.ID, a.conversation.ID)
	if err != nil {
		t.Fatalf("cross-client list messages: %v", err)
	}
	if len(messages) != 0 {
		t.Errorf("cross-client messages = %d, want 0", len(messages))
	}
	recent, err := ListRecentMessages(ctx, db.Pool, b.client.ID, a.conversation.ID, 10)
	if err != nil {
		t.Fatalf("cross-client list recent messages: %v", err)
	}
	if len(recent) != 0 {
		t.Errorf("cross-client recent messages = %d, want 0", len(recent))
	}
	newer, err := HasNewerInbound(ctx, db.Pool, b.client.ID, a.conversation.ID, now.Add(-time.Hour))
	if err != nil || newer {
		t.Errorf("cross-client newer inbound = %v, %v; want false nil", newer, err)
	}
	outbound, err := HasOutboundAfter(ctx, db.Pool, b.client.ID, a.conversation.ID, now.Add(-time.Hour))
	if err != nil || outbound {
		t.Errorf("cross-client outbound after = %v, %v; want false nil", outbound, err)
	}
}

func TestFollowUpAndSyncLogQueriesAreClientScoped(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	a := newScopeFixture(t, db, "11")
	b := newScopeFixture(t, db, "12")

	row := FollowUp{LeadID: a.lead.ID, Kind: "final", Anchor: time.Now().UTC(), ScheduledAt: time.Now().UTC()}
	if err := InsertFollowUp(ctx, db.Pool, b.client.ID, &row); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-client insert follow-up error = %v, want ErrNotFound", err)
	}
	if pending, err := ListPendingFollowUps(ctx, db.Pool, b.client.ID, a.lead.ID); err != nil || len(pending) != 0 {
		t.Errorf("cross-client pending follow-ups = %d, %v; want 0 nil", len(pending), err)
	}
	if _, err := GetFollowUpByLeadKindAnchor(ctx, db.Pool, b.client.ID, a.lead.ID,
		a.followUp.Kind, a.followUp.Anchor); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-client get follow-up error = %v, want ErrNotFound", err)
	}
	if err := MarkFollowUpSent(ctx, db.Pool, b.client.ID, a.followUp.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-client mark sent error = %v, want ErrNotFound", err)
	}
	if err := SkipFollowUp(ctx, db.Pool, b.client.ID, a.followUp.ID, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-client skip error = %v, want ErrNotFound", err)
	}
	if err := SkipPendingFollowUps(ctx, db.Pool, b.client.ID, a.lead.ID, "nope"); err != nil {
		t.Errorf("cross-client skip pending error = %v, want nil", err)
	}
	if count, err := CountSentFollowUps(ctx, db.Pool, b.client.ID, a.lead.ID); err != nil || count != 0 {
		t.Errorf("cross-client sent count = %d, %v; want 0 nil", count, err)
	}
	pending, err := ListPendingFollowUps(ctx, db.Pool, a.client.ID, a.lead.ID)
	if err != nil {
		t.Fatalf("owner list pending: %v", err)
	}
	if len(pending) != 1 || pending[0].Status != "scheduled" {
		t.Errorf("owner pending = %+v, want scheduled follow-up untouched", pending)
	}
	if err := InsertSyncLog(ctx, db.Pool, b.client.ID, a.lead.ID, "sheets", "ok", 1, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-client insert sync log error = %v, want ErrNotFound", err)
	}
}

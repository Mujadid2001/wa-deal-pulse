package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestInsertMessageAndGetByWAID(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-msg-1")
	lead := createTestLead(t, db, client.ID, number.ID, "+8000001")
	conv := createTestConversation(t, db, client.ID, lead.ID)

	waID := "wa-message-1"
	id, inserted, err := InsertMessage(ctx, db.Pool, client.ID, Message{
		ConversationID: conv.ID,
		Direction:      "in",
		SenderType:     "lead",
		Body:           "hello",
		WAMessageID:    &waID,
	})
	if err != nil {
		t.Fatalf("insert message: %v", err)
	}
	if !inserted {
		t.Fatal("inserted = false, want true")
	}
	if id == uuid.Nil {
		t.Fatal("expected generated message id")
	}

	got, err := GetMessageByWAID(ctx, db.Pool, client.ID, waID)
	if err != nil {
		t.Fatalf("get message by wa id: %v", err)
	}
	if got.ID != id || got.Body != "hello" {
		t.Errorf("message = %+v, want id %v and body hello", got, id)
	}
	if got.MsgType != "text" {
		t.Errorf("msg_type = %q, want text", got.MsgType)
	}

	if _, err := GetMessageByWAID(ctx, db.Pool, client.ID, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestInsertMessageDuplicateWAID(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-msg-2")
	lead := createTestLead(t, db, client.ID, number.ID, "+8000002")
	conv := createTestConversation(t, db, client.ID, lead.ID)

	waID := "wa-duplicate"
	firstID, inserted, err := InsertMessage(ctx, db.Pool, client.ID, Message{
		ConversationID: conv.ID,
		Direction:      "in",
		SenderType:     "lead",
		Body:           "first",
		WAMessageID:    &waID,
	})
	if err != nil || !inserted {
		t.Fatalf("first insert: inserted=%v err=%v", inserted, err)
	}

	secondID, inserted, err := InsertMessage(ctx, db.Pool, client.ID, Message{
		ConversationID: conv.ID,
		Direction:      "in",
		SenderType:     "lead",
		Body:           "second",
		WAMessageID:    &waID,
	})
	if err != nil {
		t.Fatalf("second insert: %v", err)
	}
	if inserted {
		t.Fatal("inserted = true for duplicate wa_message_id, want false")
	}
	if secondID != uuid.Nil {
		t.Errorf("id = %v, want zero for duplicate", secondID)
	}

	messages, err := ListMessages(ctx, db.Pool, client.ID, conv.ID)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 1 || messages[0].ID != firstID {
		t.Fatalf("messages = %+v, want only the first insert", messages)
	}
}

func TestInsertMessageWithoutWAID(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-msg-3")
	lead := createTestLead(t, db, client.ID, number.ID, "+8000003")
	conv := createTestConversation(t, db, client.ID, lead.ID)

	for i := 0; i < 2; i++ {
		_, inserted, err := InsertMessage(ctx, db.Pool, client.ID, Message{
			ConversationID: conv.ID,
			Direction:      "out",
			SenderType:     "ai",
			Body:           "reply",
		})
		if err != nil {
			t.Fatalf("insert message without wa id: %v", err)
		}
		if !inserted {
			t.Fatal("inserted = false for message without wa_message_id")
		}
	}
}

func TestListRecentMessagesOldestFirst(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-msg-4")
	lead := createTestLead(t, db, client.ID, number.ID, "+8000004")
	conv := createTestConversation(t, db, client.ID, lead.ID)

	base := time.Now().UTC().Truncate(time.Microsecond)
	for i, body := range []string{"one", "two", "three"} {
		waID := "wa-recent-" + body
		_, _, err := InsertMessage(ctx, db.Pool, client.ID, Message{
			ConversationID: conv.ID,
			Direction:      "in",
			SenderType:     "lead",
			Body:           body,
			WAMessageID:    &waID,
			CreatedAt:      base.Add(time.Duration(i) * time.Minute),
		})
		if err != nil {
			t.Fatalf("insert %s: %v", body, err)
		}
	}

	recent, err := ListRecentMessages(ctx, db.Pool, client.ID, conv.ID, 2)
	if err != nil {
		t.Fatalf("list recent messages: %v", err)
	}
	if len(recent) != 2 {
		t.Fatalf("len(recent) = %d, want 2", len(recent))
	}
	if recent[0].Body != "two" || recent[1].Body != "three" {
		t.Errorf("recent bodies = %q, %q; want two, three", recent[0].Body, recent[1].Body)
	}

	all, err := ListMessages(ctx, db.Pool, client.ID, conv.ID)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(all) != 3 || all[0].Body != "one" || all[2].Body != "three" {
		t.Errorf("messages not oldest first: %+v", all)
	}
}

func TestHasNewerInboundAndOutboundAfter(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-msg-5")
	lead := createTestLead(t, db, client.ID, number.ID, "+8000005")
	conv := createTestConversation(t, db, client.ID, lead.ID)

	base := time.Now().UTC().Truncate(time.Microsecond)
	insert := func(direction, body string, at time.Time) {
		t.Helper()
		waID := "wa-" + body
		if _, _, err := InsertMessage(ctx, db.Pool, client.ID, Message{
			ConversationID: conv.ID,
			Direction:      direction,
			SenderType:     "lead",
			Body:           body,
			WAMessageID:    &waID,
			CreatedAt:      at,
		}); err != nil {
			t.Fatalf("insert %s: %v", body, err)
		}
	}

	insert("in", "inbound-1", base)
	insert("out", "outbound-1", base.Add(time.Minute))
	insert("in", "inbound-2", base.Add(2*time.Minute))

	newer, err := HasNewerInbound(ctx, db.Pool, client.ID, conv.ID, base)
	if err != nil {
		t.Fatalf("has newer inbound: %v", err)
	}
	if !newer {
		t.Error("has newer inbound = false, want true")
	}

	newer, err = HasNewerInbound(ctx, db.Pool, client.ID, conv.ID, base.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("has newer inbound: %v", err)
	}
	if newer {
		t.Error("has newer inbound = true, want false")
	}

	outAfter, err := HasOutboundAfter(ctx, db.Pool, client.ID, conv.ID, base)
	if err != nil {
		t.Fatalf("has outbound after: %v", err)
	}
	if !outAfter {
		t.Error("has outbound after = false, want true")
	}

	outAfter, err = HasOutboundAfter(ctx, db.Pool, client.ID, conv.ID, base.Add(time.Minute))
	if err != nil {
		t.Fatalf("has outbound after: %v", err)
	}
	if outAfter {
		t.Error("has outbound after = true, want false")
	}
}

func TestUpdateDeliveryStatus(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-msg-6")
	lead := createTestLead(t, db, client.ID, number.ID, "+8000006")
	conv := createTestConversation(t, db, client.ID, lead.ID)

	waID := "wa-status"
	if _, _, err := InsertMessage(ctx, db.Pool, client.ID, Message{
		ConversationID: conv.ID,
		Direction:      "out",
		SenderType:     "ai",
		Body:           "status test",
		WAMessageID:    &waID,
	}); err != nil {
		t.Fatalf("insert message: %v", err)
	}

	if err := UpdateDeliveryStatus(ctx, db.Pool, client.ID, waID, "delivered"); err != nil {
		t.Fatalf("update delivery status: %v", err)
	}

	got, err := GetMessageByWAID(ctx, db.Pool, client.ID, waID)
	if err != nil {
		t.Fatalf("get message: %v", err)
	}
	if got.DeliveryStatus == nil || *got.DeliveryStatus != "delivered" {
		t.Errorf("delivery_status = %v, want delivered", got.DeliveryStatus)
	}

	if err := UpdateDeliveryStatus(ctx, db.Pool, client.ID, "missing", "delivered"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}

	other := createTestClient(t, db)
	if _, err := GetMessageByWAID(ctx, db.Pool, other.ID, waID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get message wrong client error = %v, want ErrNotFound", err)
	}
	if err := UpdateDeliveryStatus(ctx, db.Pool, other.ID, waID, "read"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update status wrong client error = %v, want ErrNotFound", err)
	}
}

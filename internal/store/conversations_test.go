package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestGetOrCreateConversation(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-conv-1")
	lead := createTestLead(t, db, client.ID, number.ID, "+7000001")

	conv, err := GetOrCreateConversation(ctx, db.Pool, client.ID, lead.ID)
	if err != nil {
		t.Fatalf("get or create conversation: %v", err)
	}
	if conv.ID == uuid.Nil {
		t.Fatal("expected generated conversation id")
	}

	again, err := GetOrCreateConversation(ctx, db.Pool, client.ID, lead.ID)
	if err != nil {
		t.Fatalf("get or create conversation again: %v", err)
	}
	if again.ID != conv.ID {
		t.Errorf("id = %v, want %v", again.ID, conv.ID)
	}

	got, err := GetConversation(ctx, db.Pool, client.ID, conv.ID)
	if err != nil {
		t.Fatalf("get conversation: %v", err)
	}
	if got.LeadID != lead.ID {
		t.Errorf("lead_id = %v, want %v", got.LeadID, lead.ID)
	}

	if _, err := GetConversation(ctx, db.Pool, client.ID, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestUpdateConversationInboundAndOutbound(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-conv-2")
	lead := createTestLead(t, db, client.ID, number.ID, "+7000002")
	conv := createTestConversation(t, db, client.ID, lead.ID)

	inboundAt := time.Now().UTC().Truncate(time.Microsecond)
	if err := UpdateConversationInbound(ctx, db.Pool, client.ID, conv.ID, inboundAt); err != nil {
		t.Fatalf("update inbound: %v", err)
	}

	outboundAt := inboundAt.Add(time.Minute)
	if err := UpdateConversationOutbound(ctx, db.Pool, client.ID, conv.ID, outboundAt); err != nil {
		t.Fatalf("update outbound: %v", err)
	}

	got, err := GetConversation(ctx, db.Pool, client.ID, conv.ID)
	if err != nil {
		t.Fatalf("get conversation: %v", err)
	}
	if got.LastInboundAt == nil || !got.LastInboundAt.Equal(inboundAt) {
		t.Errorf("last_inbound_at = %v, want %v", got.LastInboundAt, inboundAt)
	}
	if got.WindowExpiresAt == nil || !got.WindowExpiresAt.Equal(inboundAt.Add(24*time.Hour)) {
		t.Errorf("window_expires_at = %v, want %v", got.WindowExpiresAt, inboundAt.Add(24*time.Hour))
	}
	if got.LastOutboundAt == nil || !got.LastOutboundAt.Equal(outboundAt) {
		t.Errorf("last_outbound_at = %v, want %v", got.LastOutboundAt, outboundAt)
	}

	if err := UpdateConversationInbound(ctx, db.Pool, client.ID, uuid.New(), inboundAt); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
	if err := UpdateConversationOutbound(ctx, db.Pool, client.ID, uuid.New(), outboundAt); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestSetTakeoverUntil(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-conv-3")
	lead := createTestLead(t, db, client.ID, number.ID, "+7000003")
	conv := createTestConversation(t, db, client.ID, lead.ID)

	until := time.Now().UTC().Add(12 * time.Hour).Truncate(time.Microsecond)
	if err := SetTakeoverUntil(ctx, db.Pool, client.ID, conv.ID, &until); err != nil {
		t.Fatalf("set takeover: %v", err)
	}

	got, err := GetConversation(ctx, db.Pool, client.ID, conv.ID)
	if err != nil {
		t.Fatalf("get conversation: %v", err)
	}
	if got.TakeoverUntil == nil || !got.TakeoverUntil.Equal(until) {
		t.Errorf("takeover_until = %v, want %v", got.TakeoverUntil, until)
	}

	if err := SetTakeoverUntil(ctx, db.Pool, client.ID, conv.ID, nil); err != nil {
		t.Fatalf("clear takeover: %v", err)
	}
	got, err = GetConversation(ctx, db.Pool, client.ID, conv.ID)
	if err != nil {
		t.Fatalf("get conversation: %v", err)
	}
	if got.TakeoverUntil != nil {
		t.Errorf("takeover_until = %v, want nil", got.TakeoverUntil)
	}

	if err := SetTakeoverUntil(ctx, db.Pool, client.ID, uuid.New(), &until); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestSetOptedOut(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-conv-4")
	lead := createTestLead(t, db, client.ID, number.ID, "+7000004")
	conv := createTestConversation(t, db, client.ID, lead.ID)

	if err := SetOptedOut(ctx, db.Pool, client.ID, conv.ID); err != nil {
		t.Fatalf("set opted out: %v", err)
	}

	got, err := GetConversation(ctx, db.Pool, client.ID, conv.ID)
	if err != nil {
		t.Fatalf("get conversation: %v", err)
	}
	if !got.OptedOut {
		t.Error("opted_out = false, want true")
	}

	if err := SetOptedOut(ctx, db.Pool, client.ID, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

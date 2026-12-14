package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCreateAndGetNumber(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)

	n := &Number{
		ClientID:      client.ID,
		PhoneNumberID: "phone-1",
		DisplayPhone:  strPtr("+10000000000"),
		OwnerPhone:    strPtr("+20000000000"),
	}
	if err := CreateNumber(ctx, db.Pool, n); err != nil {
		t.Fatalf("create number: %v", err)
	}
	if n.ID.String() == "" || n.ID == [16]byte{} {
		t.Fatal("expected generated number id")
	}
	if n.WebhookToken == "" || n.VerifyToken == "" {
		t.Fatal("expected generated webhook and verify tokens")
	}
	if n.WebhookToken == n.VerifyToken {
		t.Fatal("webhook and verify tokens must differ")
	}

	byID, err := GetNumber(ctx, db.Pool, client.ID, n.ID)
	if err != nil {
		t.Fatalf("get number: %v", err)
	}
	if byID.PhoneNumberID != "phone-1" {
		t.Errorf("phone_number_id = %q, want phone-1", byID.PhoneNumberID)
	}

	byIDOnly, err := GetNumberByID(ctx, db.Pool, n.ID)
	if err != nil {
		t.Fatalf("get number by id: %v", err)
	}
	if byIDOnly.ClientID != client.ID {
		t.Errorf("client_id = %v, want %v", byIDOnly.ClientID, client.ID)
	}

	byToken, err := GetNumberByWebhookToken(ctx, db.Pool, n.WebhookToken)
	if err != nil {
		t.Fatalf("get number by webhook token: %v", err)
	}
	if byToken.ID != n.ID {
		t.Errorf("id = %v, want %v", byToken.ID, n.ID)
	}

	byPhone, err := GetNumberByPhoneNumberID(ctx, db.Pool, "phone-1")
	if err != nil {
		t.Fatalf("get number by phone number id: %v", err)
	}
	if byPhone.ID != n.ID {
		t.Errorf("id = %v, want %v", byPhone.ID, n.ID)
	}
}

func TestListNumbersByClient(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)

	for _, phoneID := range []string{"phone-a", "phone-b"} {
		n := &Number{ClientID: client.ID, PhoneNumberID: phoneID}
		if err := CreateNumber(ctx, db.Pool, n); err != nil {
			t.Fatalf("create number %s: %v", phoneID, err)
		}
	}

	numbers, err := ListNumbersByClient(ctx, db.Pool, client.ID)
	if err != nil {
		t.Fatalf("list numbers: %v", err)
	}
	if len(numbers) != 2 {
		t.Fatalf("len(numbers) = %d, want 2", len(numbers))
	}
}

func TestSetKillSwitchAndTouchOwnerInbound(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)

	n := &Number{ClientID: client.ID, PhoneNumberID: "phone-kill"}
	if err := CreateNumber(ctx, db.Pool, n); err != nil {
		t.Fatalf("create number: %v", err)
	}

	if err := SetKillSwitch(ctx, db.Pool, client.ID, n.ID, true); err != nil {
		t.Fatalf("set kill switch: %v", err)
	}
	at := time.Now().UTC().Truncate(time.Microsecond)
	if err := TouchOwnerInbound(ctx, db.Pool, client.ID, n.ID, at); err != nil {
		t.Fatalf("touch owner inbound: %v", err)
	}

	got, err := GetNumber(ctx, db.Pool, client.ID, n.ID)
	if err != nil {
		t.Fatalf("get number: %v", err)
	}
	if !got.KillSwitch {
		t.Error("kill switch = false, want true")
	}
	if got.OwnerLastInboundAt == nil || !got.OwnerLastInboundAt.Equal(at) {
		t.Errorf("owner_last_inbound_at = %v, want %v", got.OwnerLastInboundAt, at)
	}

	other := createTestClient(t, db)
	if _, err := GetNumber(ctx, db.Pool, other.ID, n.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get number wrong client error = %v, want ErrNotFound", err)
	}
	if err := SetKillSwitch(ctx, db.Pool, other.ID, n.ID, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("set kill switch wrong client error = %v, want ErrNotFound", err)
	}
	if err := TouchOwnerInbound(ctx, db.Pool, other.ID, n.ID, at.Add(time.Minute)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("touch owner inbound wrong client error = %v, want ErrNotFound", err)
	}
}

func TestWebhookTokensUnique(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)

	seen := make(map[string]bool, 20)
	for i := 0; i < 20; i++ {
		n := &Number{ClientID: client.ID, PhoneNumberID: "phone-unique-" + string(rune('a'+i))}
		if err := CreateNumber(ctx, db.Pool, n); err != nil {
			t.Fatalf("create number %d: %v", i, err)
		}
		if seen[n.WebhookToken] {
			t.Fatalf("duplicate webhook token generated: %q", n.WebhookToken)
		}
		seen[n.WebhookToken] = true
	}
}

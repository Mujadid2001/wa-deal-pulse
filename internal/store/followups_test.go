package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func newFollowUpTestLead(t *testing.T, db *DB) Lead {
	t.Helper()

	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-followup-"+uuid.NewString())
	return createTestLead(t, db, client.ID, number.ID, "+9"+uuid.NewString()[:10])
}

func TestInsertAndListPendingFollowUps(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	lead := newFollowUpTestLead(t, db)
	anchor := time.Now().UTC().Truncate(time.Microsecond)

	first := &FollowUp{LeadID: lead.ID, Kind: "first", Anchor: anchor, ScheduledAt: anchor.Add(22 * time.Hour)}
	second := &FollowUp{LeadID: lead.ID, Kind: "final", Anchor: anchor, ScheduledAt: anchor.Add(72 * time.Hour)}
	if err := InsertFollowUp(ctx, db.Pool, lead.ClientID, first); err != nil {
		t.Fatalf("insert first follow up: %v", err)
	}
	if err := InsertFollowUp(ctx, db.Pool, lead.ClientID, second); err != nil {
		t.Fatalf("insert final follow up: %v", err)
	}
	if first.ID == uuid.Nil || second.ID == uuid.Nil {
		t.Fatal("expected generated follow up ids")
	}
	if first.Status != "scheduled" {
		t.Errorf("status = %q, want scheduled", first.Status)
	}

	pending, err := ListPendingFollowUps(ctx, db.Pool, lead.ClientID, lead.ID)
	if err != nil {
		t.Fatalf("list pending follow ups: %v", err)
	}
	if len(pending) != 2 || pending[0].ID != first.ID || pending[1].ID != second.ID {
		t.Fatalf("pending = %+v, want first then final", pending)
	}
}

func TestMarkFollowUpSentAndCount(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	lead := newFollowUpTestLead(t, db)
	anchor := time.Now().UTC().Truncate(time.Microsecond)

	f := &FollowUp{LeadID: lead.ID, Kind: "first", Anchor: anchor, ScheduledAt: anchor.Add(22 * time.Hour)}
	if err := InsertFollowUp(ctx, db.Pool, lead.ClientID, f); err != nil {
		t.Fatalf("insert follow up: %v", err)
	}

	if err := MarkFollowUpSent(ctx, db.Pool, lead.ClientID, f.ID); err != nil {
		t.Fatalf("mark follow up sent: %v", err)
	}

	got, err := GetFollowUpByLeadKindAnchor(ctx, db.Pool, lead.ClientID, lead.ID, "first", anchor)
	if err != nil {
		t.Fatalf("get follow up: %v", err)
	}
	if got.Status != "sent" {
		t.Errorf("status = %q, want sent", got.Status)
	}
	if got.SentAt == nil {
		t.Error("sent_at = nil, want a timestamp")
	}

	count, err := CountSentFollowUps(ctx, db.Pool, lead.ClientID, lead.ID)
	if err != nil {
		t.Fatalf("count sent follow ups: %v", err)
	}
	if count != 1 {
		t.Errorf("count = %d, want 1", count)
	}

	pending, err := ListPendingFollowUps(ctx, db.Pool, lead.ClientID, lead.ID)
	if err != nil {
		t.Fatalf("list pending follow ups: %v", err)
	}
	if len(pending) != 0 {
		t.Errorf("len(pending) = %d, want 0", len(pending))
	}

	if err := MarkFollowUpSent(ctx, db.Pool, lead.ClientID, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestSkipFollowUp(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	lead := newFollowUpTestLead(t, db)
	anchor := time.Now().UTC().Truncate(time.Microsecond)

	f := &FollowUp{LeadID: lead.ID, Kind: "first", Anchor: anchor, ScheduledAt: anchor.Add(22 * time.Hour)}
	if err := InsertFollowUp(ctx, db.Pool, lead.ClientID, f); err != nil {
		t.Fatalf("insert follow up: %v", err)
	}

	if err := SkipFollowUp(ctx, db.Pool, lead.ClientID, f.ID, "lead replied"); err != nil {
		t.Fatalf("skip follow up: %v", err)
	}

	got, err := GetFollowUpByLeadKindAnchor(ctx, db.Pool, lead.ClientID, lead.ID, "first", anchor)
	if err != nil {
		t.Fatalf("get follow up: %v", err)
	}
	if got.Status != "skipped" {
		t.Errorf("status = %q, want skipped", got.Status)
	}
	if got.SkipReason == nil || *got.SkipReason != "lead replied" {
		t.Errorf("skip_reason = %v, want lead replied", got.SkipReason)
	}

	if err := SkipFollowUp(ctx, db.Pool, lead.ClientID, uuid.New(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestSkipPendingFollowUps(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	lead := newFollowUpTestLead(t, db)
	anchor := time.Now().UTC().Truncate(time.Microsecond)

	first := &FollowUp{LeadID: lead.ID, Kind: "first", Anchor: anchor, ScheduledAt: anchor.Add(22 * time.Hour)}
	final := &FollowUp{LeadID: lead.ID, Kind: "final", Anchor: anchor, ScheduledAt: anchor.Add(72 * time.Hour)}
	for _, f := range []*FollowUp{first, final} {
		if err := InsertFollowUp(ctx, db.Pool, lead.ClientID, f); err != nil {
			t.Fatalf("insert follow up: %v", err)
		}
	}

	if err := SkipPendingFollowUps(ctx, db.Pool, lead.ClientID, lead.ID, "opted out"); err != nil {
		t.Fatalf("skip pending follow ups: %v", err)
	}

	pending, err := ListPendingFollowUps(ctx, db.Pool, lead.ClientID, lead.ID)
	if err != nil {
		t.Fatalf("list pending follow ups: %v", err)
	}
	if len(pending) != 0 {
		t.Errorf("len(pending) = %d, want 0", len(pending))
	}

	for _, kind := range []string{"first", "final"} {
		got, err := GetFollowUpByLeadKindAnchor(ctx, db.Pool, lead.ClientID, lead.ID, kind, anchor)
		if err != nil {
			t.Fatalf("get %s follow up: %v", kind, err)
		}
		if got.Status != "skipped" || got.SkipReason == nil || *got.SkipReason != "opted out" {
			t.Errorf("%s follow up = %+v, want skipped with reason", kind, got)
		}
	}
}

func TestGetFollowUpByLeadKindAnchorNotFound(t *testing.T) {
	db := newTestDB(t)
	lead := newFollowUpTestLead(t, db)

	_, err := GetFollowUpByLeadKindAnchor(context.Background(), db.Pool, lead.ClientID, lead.ID, "first", time.Now().UTC())
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

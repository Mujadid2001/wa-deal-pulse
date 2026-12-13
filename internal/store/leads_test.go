package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestUpsertLeadByPhoneCreatesThenUpdates(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-lead-1")

	lead, created, err := UpsertLeadByPhone(ctx, db.Pool, client.ID, number.ID, "+1111111", "Alice")
	if err != nil {
		t.Fatalf("upsert lead: %v", err)
	}
	if !created {
		t.Fatal("created = false, want true")
	}
	if lead.ID == uuid.Nil {
		t.Fatal("expected generated lead id")
	}
	if lead.Status != LeadNew {
		t.Errorf("status = %q, want %q", lead.Status, LeadNew)
	}
	if lead.Name == nil || *lead.Name != "Alice" {
		t.Errorf("name = %v, want Alice", lead.Name)
	}

	again, created, err := UpsertLeadByPhone(ctx, db.Pool, client.ID, number.ID, "+1111111", "Alice Updated")
	if err != nil {
		t.Fatalf("upsert lead again: %v", err)
	}
	if created {
		t.Fatal("created = true on second upsert, want false")
	}
	if again.ID != lead.ID {
		t.Errorf("id = %v, want %v", again.ID, lead.ID)
	}
	if again.Name == nil || *again.Name != "Alice" {
		t.Errorf("name = %v, want existing Alice to be preserved", again.Name)
	}

	leads, err := ListLeads(ctx, db.Pool, client.ID, "", 10, 0)
	if err != nil {
		t.Fatalf("list leads: %v", err)
	}
	if len(leads) != 1 {
		t.Fatalf("len(leads) = %d, want 1 after two upserts", len(leads))
	}
}

func TestUpsertLeadByPhoneFillsMissingName(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-lead-2")

	lead, _, err := UpsertLeadByPhone(ctx, db.Pool, client.ID, number.ID, "+2222222", "")
	if err != nil {
		t.Fatalf("upsert lead: %v", err)
	}
	if lead.Name != nil {
		t.Fatalf("name = %v, want nil", lead.Name)
	}

	again, _, err := UpsertLeadByPhone(ctx, db.Pool, client.ID, number.ID, "+2222222", "Bob")
	if err != nil {
		t.Fatalf("upsert lead again: %v", err)
	}
	if again.Name == nil || *again.Name != "Bob" {
		t.Errorf("name = %v, want Bob", again.Name)
	}
}

func TestGetLeadAndGetLeadByPhone(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-lead-3")
	lead := createTestLead(t, db, client.ID, number.ID, "+3333333")

	byID, err := GetLead(ctx, db.Pool, client.ID, lead.ID)
	if err != nil {
		t.Fatalf("get lead: %v", err)
	}
	if byID.Phone != "+3333333" {
		t.Errorf("phone = %q, want +3333333", byID.Phone)
	}

	byPhone, err := GetLeadByPhone(ctx, db.Pool, client.ID, "+3333333")
	if err != nil {
		t.Fatalf("get lead by phone: %v", err)
	}
	if byPhone.ID != lead.ID {
		t.Errorf("id = %v, want %v", byPhone.ID, lead.ID)
	}

	foundByID, err := GetLeadByID(ctx, db.Pool, lead.ID)
	if err != nil {
		t.Fatalf("get lead by id: %v", err)
	}
	if foundByID.ID != lead.ID {
		t.Errorf("id = %v, want %v", foundByID.ID, lead.ID)
	}
	if _, err := GetLeadByID(ctx, db.Pool, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing lead error = %v, want ErrNotFound", err)
	}

	if _, err := GetLead(ctx, db.Pool, client.ID, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
	other := createTestClient(t, db)
	if _, err := GetLead(ctx, db.Pool, other.ID, lead.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("wrong client error = %v, want ErrNotFound", err)
	}
	if _, err := GetLeadByPhone(ctx, db.Pool, client.ID, "+missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestUpdateLeadExtractionNeverErasesKnownValues(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-lead-4")
	lead := createTestLead(t, db, client.ID, number.ID, "+4444444")

	name := "Carol"
	service := "plumbing"
	err := UpdateLeadExtraction(ctx, db.Pool, client.ID, lead.ID, LeadUpdate{
		Name:          &name,
		ServiceNeeded: &service,
		Status:        LeadQualifying,
		Score:         "warm",
	})
	if err != nil {
		t.Fatalf("update extraction: %v", err)
	}

	budget := "high"
	err = UpdateLeadExtraction(ctx, db.Pool, client.ID, lead.ID, LeadUpdate{Budget: &budget})
	if err != nil {
		t.Fatalf("update extraction again: %v", err)
	}

	got, err := GetLead(ctx, db.Pool, client.ID, lead.ID)
	if err != nil {
		t.Fatalf("get lead: %v", err)
	}
	if got.Name == nil || *got.Name != "Carol" {
		t.Errorf("name = %v, want Carol", got.Name)
	}
	if got.ServiceNeeded == nil || *got.ServiceNeeded != "plumbing" {
		t.Errorf("service_needed = %v, want plumbing", got.ServiceNeeded)
	}
	if got.Budget == nil || *got.Budget != "high" {
		t.Errorf("budget = %v, want high", got.Budget)
	}
	if got.Status != LeadQualifying {
		t.Errorf("status = %q, want %q", got.Status, LeadQualifying)
	}
	if got.Score != "warm" {
		t.Errorf("score = %q, want warm", got.Score)
	}

	if err := UpdateLeadExtraction(ctx, db.Pool, client.ID, uuid.New(), LeadUpdate{Status: LeadCold}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestSetLeadStatusAndSheetRow(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-lead-5")
	lead := createTestLead(t, db, client.ID, number.ID, "+5555555")

	if err := SetLeadStatus(ctx, db.Pool, client.ID, lead.ID, LeadQualified); err != nil {
		t.Fatalf("set lead status: %v", err)
	}
	if err := SetSheetRow(ctx, db.Pool, client.ID, lead.ID, 42); err != nil {
		t.Fatalf("set sheet row: %v", err)
	}

	got, err := GetLead(ctx, db.Pool, client.ID, lead.ID)
	if err != nil {
		t.Fatalf("get lead: %v", err)
	}
	if got.Status != LeadQualified {
		t.Errorf("status = %q, want %q", got.Status, LeadQualified)
	}
	if got.SheetRow != 42 {
		t.Errorf("sheet_row = %d, want 42", got.SheetRow)
	}

	if err := SetLeadStatus(ctx, db.Pool, client.ID, uuid.New(), LeadCold); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
	if err := SetSheetRow(ctx, db.Pool, client.ID, uuid.New(), 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestListLeadsFilterAndPaging(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-lead-6")

	first := createTestLead(t, db, client.ID, number.ID, "+6000001")
	second := createTestLead(t, db, client.ID, number.ID, "+6000002")
	third := createTestLead(t, db, client.ID, number.ID, "+6000003")

	base := time.Now().UTC().Truncate(time.Microsecond)
	for i, lead := range []Lead{first, second, third} {
		if _, err := db.Pool.Exec(ctx,
			`UPDATE leads SET created_at = $2 WHERE id = $1`,
			lead.ID, base.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatalf("set created_at: %v", err)
		}
	}

	if err := SetLeadStatus(ctx, db.Pool, client.ID, second.ID, LeadQualified); err != nil {
		t.Fatalf("set status: %v", err)
	}

	all, err := ListLeads(ctx, db.Pool, client.ID, "", 10, 0)
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("len(all) = %d, want 3", len(all))
	}

	qualified, err := ListLeads(ctx, db.Pool, client.ID, LeadQualified, 10, 0)
	if err != nil {
		t.Fatalf("list qualified: %v", err)
	}
	if len(qualified) != 1 || qualified[0].ID != second.ID {
		t.Fatalf("qualified leads = %+v, want only second", qualified)
	}

	page, err := ListLeads(ctx, db.Pool, client.ID, "", 1, 0)
	if err != nil {
		t.Fatalf("list page: %v", err)
	}
	if len(page) != 1 || page[0].ID != first.ID {
		t.Fatalf("first page = %+v, want first lead", page)
	}

	counts, err := CountLeadsByStatus(ctx, db.Pool, client.ID)
	if err != nil {
		t.Fatalf("count leads: %v", err)
	}
	if counts[LeadNew] != 2 || counts[LeadQualified] != 1 {
		t.Errorf("counts = %v, want new=2 qualified=1", counts)
	}
}

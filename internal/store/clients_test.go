package store

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestCreateAndGetClient(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	c := &Client{Name: "Acme"}
	if err := CreateClient(ctx, db.Pool, c); err != nil {
		t.Fatalf("create client: %v", err)
	}
	if c.ID == uuid.Nil {
		t.Fatal("expected generated client id")
	}
	if c.CreatedAt.IsZero() {
		t.Fatal("expected created_at to be set")
	}
	if c.Plan != defaultClientPlan {
		t.Errorf("plan = %q, want %q", c.Plan, defaultClientPlan)
	}
	if c.Status != defaultClientStatus {
		t.Errorf("status = %q, want %q", c.Status, defaultClientStatus)
	}

	got, err := GetClient(ctx, db.Pool, c.ID)
	if err != nil {
		t.Fatalf("get client: %v", err)
	}
	if got.Name != "Acme" {
		t.Errorf("name = %q, want Acme", got.Name)
	}
}

func TestGetClientNotFound(t *testing.T) {
	db := newTestDB(t)

	if _, err := GetClient(context.Background(), db.Pool, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestUpdateClient(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	c := createTestClient(t, db)

	c.Name = "Renamed"
	c.Plan = "growth"
	c.Timezone = "Asia/Karachi"
	c.BusinessHours = json.RawMessage(`{"start":"10:00","end":"19:00","days":[1,2,3]}`)
	c.BriefTime = "21:30"
	c.SheetID = strPtr("sheet-123")
	c.SheetTab = "Leads 2026"
	c.CRMWebhookURL = strPtr("https://example.com/hook")
	c.CRMWebhookSecret = strPtr("hook-secret")
	c.Status = "paused"

	if err := UpdateClient(ctx, db.Pool, c); err != nil {
		t.Fatalf("update client: %v", err)
	}

	got, err := GetClient(ctx, db.Pool, c.ID)
	if err != nil {
		t.Fatalf("get client: %v", err)
	}
	if got.Name != "Renamed" || got.Plan != "growth" || got.Timezone != "Asia/Karachi" {
		t.Errorf("client not updated: %+v", got)
	}
	if got.BriefTime != "21:30" || got.SheetTab != "Leads 2026" || got.Status != "paused" {
		t.Errorf("client fields not updated: %+v", got)
	}
	if got.SheetID == nil || *got.SheetID != "sheet-123" {
		t.Errorf("sheet id = %v, want sheet-123", got.SheetID)
	}
	if got.CRMWebhookURL == nil || *got.CRMWebhookURL != "https://example.com/hook" {
		t.Errorf("crm webhook url = %v", got.CRMWebhookURL)
	}
	if got.CRMWebhookSecret == nil || *got.CRMWebhookSecret != "hook-secret" {
		t.Errorf("crm webhook secret = %v", got.CRMWebhookSecret)
	}
}

func TestListClientSummaries(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	withData := createTestClient(t, db)
	empty := createTestClient(t, db)

	number := createTestNumber(t, db, withData.ID, "summary-phone")
	createTestLead(t, db, withData.ID, number.ID, "10000000001")
	createTestLead(t, db, withData.ID, number.ID, "10000000002")

	summaries, err := ListClientSummaries(ctx, db.Pool)
	if err != nil {
		t.Fatalf("list client summaries: %v", err)
	}
	if len(summaries) != 2 {
		t.Fatalf("len(summaries) = %d, want 2", len(summaries))
	}

	byID := make(map[uuid.UUID]ClientSummary, len(summaries))
	for _, summary := range summaries {
		byID[summary.ID] = summary
	}
	if got := byID[withData.ID]; got.NumberCount != 1 || got.LeadCount != 2 {
		t.Errorf("withData counts = numbers %d leads %d, want 1 and 2", got.NumberCount, got.LeadCount)
	}
	if got := byID[empty.ID]; got.NumberCount != 0 || got.LeadCount != 0 {
		t.Errorf("empty counts = numbers %d leads %d, want 0 and 0", got.NumberCount, got.LeadCount)
	}
}

func TestListClients(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	createTestClient(t, db)
	createTestClient(t, db)

	clients, err := ListClients(ctx, db.Pool)
	if err != nil {
		t.Fatalf("list clients: %v", err)
	}
	if len(clients) != 2 {
		t.Fatalf("len(clients) = %d, want 2", len(clients))
	}
}

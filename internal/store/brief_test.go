package store

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestListActiveClients(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	active := createTestClient(t, db)
	paused := &Client{Name: "Paused", Status: "paused"}
	if err := CreateClient(ctx, db.Pool, paused); err != nil {
		t.Fatalf("create paused client: %v", err)
	}

	clients, err := ListActiveClients(ctx, db.Pool)
	if err != nil {
		t.Fatalf("list active clients: %v", err)
	}
	if len(clients) != 1 || clients[0].ID != active.ID {
		t.Fatalf("clients = %+v, want only %s", clients, active.ID)
	}
}

func TestClaimBriefDay(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)

	claimed, err := ClaimBriefDay(ctx, db.Pool, client.ID, "2026-12-14")
	if err != nil {
		t.Fatalf("claim first day: %v", err)
	}
	if !claimed {
		t.Fatal("first claim = false, want true")
	}

	claimed, err = ClaimBriefDay(ctx, db.Pool, client.ID, "2026-12-14")
	if err != nil {
		t.Fatalf("claim same day again: %v", err)
	}
	if claimed {
		t.Fatal("second claim = true, want false")
	}

	claimed, err = ClaimBriefDay(ctx, db.Pool, client.ID, "2026-12-15")
	if err != nil {
		t.Fatalf("claim next day: %v", err)
	}
	if !claimed {
		t.Fatal("next day claim = false, want true")
	}

	paused := &Client{Name: "Paused", Status: "paused"}
	if err := CreateClient(ctx, db.Pool, paused); err != nil {
		t.Fatalf("create paused client: %v", err)
	}
	claimed, err = ClaimBriefDay(ctx, db.Pool, paused.ID, "2026-12-14")
	if err != nil {
		t.Fatalf("claim paused client: %v", err)
	}
	if claimed {
		t.Fatal("paused client claim = true, want false")
	}
}

func TestGetBriefStats(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)
	number := createTestNumber(t, db, client.ID, "pn-brief-1")
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

	hot := createTestLead(t, db, client.ID, number.ID, "+923001234567")
	setBriefLeadFields(t, db, hot.ID, "Ali", "website", "1000 USD",
		LeadQualified, "hot", now.Add(-time.Hour), now.Add(-time.Hour))

	unnamedHot := createTestLead(t, db, client.ID, number.ID, "+923009876543")
	setBriefLeadFields(t, db, unnamedHot.ID, "", "logo", "500 USD",
		LeadQualified, "hot", now.Add(-2*time.Hour), now.Add(-2*time.Hour))

	silent := createTestLead(t, db, client.ID, number.ID, "+923005555555")
	setBriefLeadFields(t, db, silent.ID, "Sara", "seo", "200 USD",
		LeadFollowUpSent, "warm", now.Add(-48*time.Hour), now.Add(-48*time.Hour))

	stats, err := GetBriefStats(ctx, db.Pool, client.ID, now.Add(-24*time.Hour))
	if err != nil {
		t.Fatalf("get brief stats: %v", err)
	}
	if stats.New != 2 {
		t.Errorf("new = %d, want 2", stats.New)
	}
	if stats.Hot != 2 {
		t.Errorf("hot = %d, want 2", stats.Hot)
	}
	if stats.Qualified != 2 {
		t.Errorf("qualified = %d, want 2", stats.Qualified)
	}
	if stats.Booked != 0 {
		t.Errorf("booked = %d, want 0", stats.Booked)
	}
	if stats.Silent != 1 {
		t.Errorf("silent = %d, want 1", stats.Silent)
	}
	if len(stats.TopHot) != 2 {
		t.Fatalf("top hot = %+v, want 2 leads", stats.TopHot)
	}
	if stats.TopHot[0].Name != "Ali" || stats.TopHot[1].Name != "6543" {
		t.Errorf("top hot = %+v, want Ali then 6543", stats.TopHot)
	}
}

func setBriefLeadFields(
	t *testing.T,
	db *DB,
	leadID uuid.UUID,
	name, service, budget, status, score string,
	createdAt, updatedAt time.Time,
) {
	t.Helper()

	var nameValue *string
	if name != "" {
		nameValue = &name
	}
	if _, err := db.Pool.Exec(context.Background(),
		`UPDATE leads SET name = $2, service_needed = $3, budget = $4,
			status = $5, score = $6, created_at = $7, updated_at = $8
		 WHERE id = $1`,
		leadID, nameValue, service, budget, status, score, createdAt, updatedAt); err != nil {
		t.Fatalf("set brief lead fields: %v", err)
	}
}

package brief

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/Mujadid2001/wa-deal-pulse/internal/wa"
	"github.com/google/uuid"
)

func TestSendBriefTextWithinWindow(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	fixedNow := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	client := createClient(t, db, "Acme", "UTC", "20:00")
	lastInbound := fixedNow.Add(-time.Hour)
	createNumber(t, db, client.ID, ptr("+923001112222"), &lastInbound)
	saveWAToken(t, db, keyring, client.ID)

	sender := wa.NewFakeSender()
	worker := &Worker{
		DB: db, Keyring: keyring, Sender: sender,
		Clock: fakeClock(fixedNow), WATemplateBrief: "daily_brief",
	}
	if err := worker.SendBrief(context.Background(), jobs.SendBrief{ClientID: client.ID}, jobs.Meta{}); err != nil {
		t.Fatalf("send brief: %v", err)
	}

	sent := sender.Sent()
	if len(sent) != 1 {
		t.Fatalf("sent = %d, want 1", len(sent))
	}
	if sent[0].Type != "text" {
		t.Fatalf("message type = %q, want text", sent[0].Type)
	}
	if sent[0].To != "923001112222" {
		t.Errorf("to = %q, want 923001112222", sent[0].To)
	}
	if !strings.Contains(sent[0].Body, "Daily recap for Acme") {
		t.Errorf("body = %q, want daily recap", sent[0].Body)
	}
}

func TestSendBriefTemplateOutsideWindow(t *testing.T) {
	cases := []struct {
		name          string
		lastInboundAt func(now time.Time) *time.Time
	}{
		{name: "never messaged", lastInboundAt: func(time.Time) *time.Time { return nil }},
		{name: "older than 24h", lastInboundAt: func(now time.Time) *time.Time {
			at := now.Add(-25 * time.Hour)
			return &at
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := newTestDB(t)
			keyring := testKeyring(t)
			fixedNow := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
			client := createClient(t, db, "Acme", "UTC", "20:00")
			createNumber(t, db, client.ID, ptr("+923001112222"), tc.lastInboundAt(fixedNow))
			saveWAToken(t, db, keyring, client.ID)

			sender := wa.NewFakeSender()
			worker := &Worker{
				DB: db, Keyring: keyring, Sender: sender,
				Clock: fakeClock(fixedNow), WATemplateBrief: "daily_brief",
			}
			if err := worker.SendBrief(
				context.Background(), jobs.SendBrief{ClientID: client.ID}, jobs.Meta{},
			); err != nil {
				t.Fatalf("send brief: %v", err)
			}

			sent := sender.Sent()
			if len(sent) != 1 {
				t.Fatalf("sent = %d, want 1", len(sent))
			}
			if sent[0].Type != "template" {
				t.Fatalf("message type = %q, want template", sent[0].Type)
			}
			if sent[0].Template != "daily_brief" || sent[0].Language != "en" {
				t.Errorf("template = %q/%q, want daily_brief/en", sent[0].Template, sent[0].Language)
			}
			if len(sent[0].Params) != 2 {
				t.Fatalf("template params = %d, want 2", len(sent[0].Params))
			}
		})
	}
}

func TestSendBriefSkipsNumberWithoutOwnerPhone(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	client := createClient(t, db, "Acme", "UTC", "20:00")
	createNumber(t, db, client.ID, nil, nil)

	sender := wa.NewFakeSender()
	worker := &Worker{
		DB: db, Keyring: keyring, Sender: sender,
		Clock: fakeClock(time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)),
	}
	if err := worker.SendBrief(context.Background(), jobs.SendBrief{ClientID: client.ID}, jobs.Meta{}); err != nil {
		t.Fatalf("send brief: %v", err)
	}
	if len(sender.Sent()) != 0 {
		t.Fatalf("sent = %d, want 0", len(sender.Sent()))
	}
}

func TestSendBriefStatsContent(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	fixedNow := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	client := createClient(t, db, "Acme", "UTC", "20:00")
	lastInbound := fixedNow.Add(-time.Hour)
	number := createNumber(t, db, client.ID, ptr("+923001112222"), &lastInbound)
	saveWAToken(t, db, keyring, client.ID)

	createLeadAt(t, db, client.ID, number.ID, "+923001234567", "Ali", "website", "1000 USD",
		store.LeadQualified, "hot", fixedNow.Add(-time.Hour), fixedNow.Add(-time.Hour))
	createLeadAt(t, db, client.ID, number.ID, "+923009876543", "", "logo", "500 USD",
		store.LeadQualified, "hot", fixedNow.Add(-2*time.Hour), fixedNow.Add(-2*time.Hour))
	createLeadAt(t, db, client.ID, number.ID, "+923005555555", "Sara", "seo", "200 USD",
		store.LeadQualified, "warm", fixedNow.Add(-48*time.Hour), fixedNow.Add(-48*time.Hour))

	sender := wa.NewFakeSender()
	worker := &Worker{
		DB: db, Keyring: keyring, Sender: sender,
		Clock: fakeClock(fixedNow), WATemplateBrief: "daily_brief",
	}
	if err := worker.SendBrief(context.Background(), jobs.SendBrief{ClientID: client.ID}, jobs.Meta{}); err != nil {
		t.Fatalf("send brief: %v", err)
	}

	sent := sender.Sent()
	if len(sent) != 1 {
		t.Fatalf("sent = %d, want 1", len(sent))
	}
	body := sent[0].Body
	for _, want := range []string{
		"New leads: 2",
		"Hot: 2",
		"Booked: 0",
		"Silent: 1",
		"1. Ali - website - 1000 USD",
		"2. 6543 - logo - 500 USD",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q:\n%s", want, body)
		}
	}
}

func saveWAToken(t *testing.T, db *store.DB, keyring *crypto.Keyring, clientID uuid.UUID) {
	t.Helper()
	if err := store.SaveSecret(
		context.Background(), db.Pool, keyring, clientID, store.SecretWAToken, "wa-token",
	); err != nil {
		t.Fatalf("save whatsapp token: %v", err)
	}
}

func createLeadAt(
	t *testing.T,
	db *store.DB,
	clientID, numberID uuid.UUID,
	phone, name, service, budget, status, score string,
	createdAt, updatedAt time.Time,
) {
	t.Helper()

	ctx := context.Background()
	lead, _, err := store.UpsertLeadByPhone(ctx, db.Pool, clientID, numberID, phone, "")
	if err != nil {
		t.Fatalf("create lead: %v", err)
	}

	var nameValue *string
	if name != "" {
		nameValue = &name
	}
	if _, err := db.Pool.Exec(ctx,
		`UPDATE leads SET name = $2, service_needed = $3, budget = $4, status = $5,
			score = $6, created_at = $7, updated_at = $8
		 WHERE id = $1`,
		lead.ID, nameValue, service, budget, status, score, createdAt, updatedAt); err != nil {
		t.Fatalf("set lead fields: %v", err)
	}
}

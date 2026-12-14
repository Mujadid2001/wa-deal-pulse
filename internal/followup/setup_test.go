package followup

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/llm"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/Mujadid2001/wa-deal-pulse/internal/wa"
	"github.com/google/uuid"
)

const testDBLockKey int64 = 0x77615f74657374

type fixture struct {
	client       store.Client
	number       store.Number
	lead         store.Lead
	conversation store.Conversation
	anchor       time.Time
}

type fakeLocker struct {
	results []bool
	errs    []error
	calls   int
}

func (l *fakeLocker) IsLocked(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	index := l.calls
	l.calls++
	if index < len(l.errs) && l.errs[index] != nil {
		return false, l.errs[index]
	}
	if index < len(l.results) {
		return l.results[index], nil
	}
	if len(l.results) > 0 {
		return l.results[len(l.results)-1], nil
	}
	return false, nil
}

type scriptedProvider struct {
	responses   []llm.Response
	errs        []error
	calls       int
	lastRequest llm.Request
}

func (p *scriptedProvider) Converse(_ context.Context, _ string, request llm.Request) (llm.Response, error) {
	p.calls++
	p.lastRequest = request
	index := p.calls - 1
	if index < len(p.errs) && p.errs[index] != nil {
		return llm.Response{}, p.errs[index]
	}
	if index < len(p.responses) {
		return p.responses[index], nil
	}
	return llm.Response{Reply: "Following up about your website.", NextAction: "ask_question"}, nil
}

func newTestDB(t *testing.T) *store.DB {
	t.Helper()

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	db, err := store.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(db.Close)

	conn, err := db.Pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire test lock: %v", err)
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, testDBLockKey); err != nil {
		conn.Release()
		t.Fatalf("lock test database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, testDBLockKey); err != nil {
			t.Errorf("unlock test database: %v", err)
		}
		conn.Release()
	})

	if err := store.Migrate(ctx, url); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := db.Pool.Exec(ctx,
		`TRUNCATE clients, whatsapp_numbers, client_secrets, knowledge_bases,
		 leads, conversations, messages, follow_ups, sync_logs, audit_events
		 RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	return db
}

func testKeyring(t *testing.T) *crypto.Keyring {
	t.Helper()
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
	keyring, err := crypto.NewKeyring(key)
	if err != nil {
		t.Fatalf("new keyring: %v", err)
	}
	return keyring
}

func newFixture(t *testing.T, db *store.DB, keyring *crypto.Keyring) fixture {
	t.Helper()

	ctx := context.Background()
	hours := json.RawMessage(`{"start":"09:00","end":"18:00","days":[1,2,3,4,5,6,7]}`)
	client := &store.Client{
		Name:          "Acme",
		Timezone:      "Asia/Karachi",
		BusinessHours: hours,
	}
	if err := store.CreateClient(ctx, db.Pool, client); err != nil {
		t.Fatalf("create client: %v", err)
	}

	number := &store.Number{ClientID: client.ID, PhoneNumberID: "pn-followup"}
	if err := store.CreateNumber(ctx, db.Pool, number); err != nil {
		t.Fatalf("create number: %v", err)
	}
	lead, _, err := store.UpsertLeadByPhone(ctx, db.Pool, client.ID, number.ID, "923001234567", "Ali")
	if err != nil {
		t.Fatalf("create lead: %v", err)
	}
	if err := store.SetLeadStatus(ctx, db.Pool, client.ID, lead.ID, store.LeadQualified); err != nil {
		t.Fatalf("set lead status: %v", err)
	}
	lead.Status = store.LeadQualified

	loc, err := time.LoadLocation(client.Timezone)
	if err != nil {
		t.Fatalf("load timezone: %v", err)
	}
	anchor := time.Date(2026, 12, 14, 10, 0, 0, 0, loc)
	if err := store.UpdateConversationInbound(ctx, db.Pool, client.ID, mustConversation(t, db, client.ID, lead.ID).ID, anchor); err != nil {
		t.Fatalf("set conversation inbound: %v", err)
	}
	conversation, err := store.GetOrCreateConversation(ctx, db.Pool, client.ID, lead.ID)
	if err != nil {
		t.Fatalf("load conversation: %v", err)
	}

	if err := store.SaveSecret(ctx, db.Pool, keyring, client.ID, store.SecretWAToken, "wa-token"); err != nil {
		t.Fatalf("save whatsapp token: %v", err)
	}
	if err := store.SaveSecret(ctx, db.Pool, keyring, client.ID, store.SecretLLMKey, "llm-key"); err != nil {
		t.Fatalf("save llm key: %v", err)
	}

	return fixture{
		client: *client, number: *number, lead: lead,
		conversation: conversation, anchor: anchor,
	}
}

func mustConversation(t *testing.T, db *store.DB, clientID, leadID uuid.UUID) store.Conversation {
	t.Helper()
	conversation, err := store.GetOrCreateConversation(context.Background(), db.Pool, clientID, leadID)
	if err != nil {
		t.Fatalf("get or create conversation: %v", err)
	}
	return conversation
}

func insertRow(t *testing.T, db *store.DB, f fixture, kind string, anchor, at time.Time) *store.FollowUp {
	t.Helper()
	row := &store.FollowUp{LeadID: f.lead.ID, Kind: kind, Anchor: anchor, ScheduledAt: at}
	if err := store.InsertFollowUp(context.Background(), db.Pool, f.client.ID, row); err != nil {
		t.Fatalf("insert follow-up: %v", err)
	}
	return row
}

func loadRow(t *testing.T, db *store.DB, f fixture, kind string, anchor time.Time) *store.FollowUp {
	t.Helper()
	row, err := store.GetFollowUpByLeadKindAnchor(context.Background(), db.Pool, f.client.ID, f.lead.ID, kind, anchor)
	if err != nil {
		t.Fatalf("load follow-up: %v", err)
	}
	return row
}

func loadLead(t *testing.T, db *store.DB, f fixture) store.Lead {
	t.Helper()
	lead, err := store.GetLead(context.Background(), db.Pool, f.client.ID, f.lead.ID)
	if err != nil {
		t.Fatalf("load lead: %v", err)
	}
	return *lead
}

func newSender(t *testing.T) *wa.FakeSender {
	t.Helper()
	return wa.NewFakeSender()
}

func fakeClock(at time.Time) *clock.FakeClock {
	return clock.NewFakeClock(at)
}

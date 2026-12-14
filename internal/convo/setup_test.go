package convo

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/llm"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/Mujadid2001/wa-deal-pulse/internal/wa"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const testDBLockKey int64 = 0x77615f74657374

type fixture struct {
	client       store.Client
	number       store.Number
	lead         store.Lead
	conversation store.Conversation
	message      store.Message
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
	return llm.Response{Reply: "Okay.", NextAction: "ask_question"}, nil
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

type fakeLimiter struct {
	denyNumber bool
	denyLead   bool
	err        error
	keys       []string
}

func (l *fakeLimiter) Allow(_ context.Context, key string, _ int, _ time.Duration) (bool, error) {
	l.keys = append(l.keys, key)
	if l.err != nil {
		return true, l.err
	}
	if strings.HasPrefix(key, "rl:num:") {
		return !l.denyNumber, nil
	}
	if strings.HasPrefix(key, "rl:lead:") {
		return !l.denyLead, nil
	}
	return true, nil
}

type fakeFollowUps struct {
	calls int
	leads []store.Lead
}

func (f *fakeFollowUps) ScheduleFollowUps(_ context.Context, _ pgx.Tx, lead store.Lead, _ store.Conversation) error {
	f.calls++
	f.leads = append(f.leads, lead)
	return nil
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
		t.Fatalf("acquire test lock connection: %v", err)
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
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	keyring, err := crypto.NewKeyring(key)
	if err != nil {
		t.Fatalf("new keyring: %v", err)
	}
	return keyring
}

func newFixture(t *testing.T, db *store.DB, keyring *crypto.Keyring, clk *clock.FakeClock, msgType, body string) fixture {
	t.Helper()

	client := &store.Client{Name: "Acme"}
	if err := store.CreateClient(context.Background(), db.Pool, client); err != nil {
		t.Fatalf("create client: %v", err)
	}
	number := &store.Number{ClientID: client.ID, PhoneNumberID: "phone-number-id"}
	if err := store.CreateNumber(context.Background(), db.Pool, number); err != nil {
		t.Fatalf("create number: %v", err)
	}
	lead, _, err := store.UpsertLeadByPhone(context.Background(), db.Pool,
		client.ID, number.ID, "923001234567", "Ali")
	if err != nil {
		t.Fatalf("create lead: %v", err)
	}
	conversation, err := store.GetOrCreateConversation(context.Background(), db.Pool, client.ID, lead.ID)
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	message := addInbound(t, db, clk, client.ID, conversation.ID, "wamid-in-1", msgType, body)

	saveSecret(t, db, keyring, client.ID, store.SecretWAToken, "wa-token")
	saveSecret(t, db, keyring, client.ID, store.SecretLLMKey, "llm-key")

	return fixture{
		client:       *client,
		number:       *number,
		lead:         lead,
		conversation: conversation,
		message:      message,
	}
}

func addInbound(t *testing.T, db *store.DB, clk *clock.FakeClock, clientID, conversationID uuid.UUID, waID, msgType, body string) store.Message {
	t.Helper()

	createdAt := clk.Now()
	id, inserted, err := store.InsertMessage(context.Background(), db.Pool, clientID, store.Message{
		ConversationID: conversationID,
		Direction:      "in",
		SenderType:     "lead",
		MsgType:        msgType,
		Body:           body,
		WAMessageID:    &waID,
		CreatedAt:      createdAt,
	})
	if err != nil {
		t.Fatalf("insert inbound: %v", err)
	}
	if !inserted {
		t.Fatalf("inbound message %s was not inserted", waID)
	}
	clk.Advance(time.Second)
	return store.Message{
		ID:             id,
		ConversationID: conversationID,
		Direction:      "in",
		SenderType:     "lead",
		MsgType:        msgType,
		Body:           body,
		WAMessageID:    &waID,
		CreatedAt:      createdAt,
	}
}

func saveSecret(t *testing.T, db *store.DB, keyring *crypto.Keyring, clientID uuid.UUID, kind, value string) {
	t.Helper()
	if err := store.SaveSecret(context.Background(), db.Pool, keyring, clientID, kind, value); err != nil {
		t.Fatalf("save secret %s: %v", kind, err)
	}
}

func newHandler(
	db *store.DB,
	keyring *crypto.Keyring,
	sender *wa.FakeSender,
	provider llm.Provider,
	locker Locker,
	limiter Limiter,
	enqueuer *jobs.FakeEnqueuer,
	followUps FollowUps,
	clk clock.Clock,
) *Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &Handler{
		DB:        db,
		Keyring:   keyring,
		Sender:    sender,
		Provider:  provider,
		Locker:    locker,
		Limiter:   limiter,
		Enqueuer:  enqueuer,
		FollowUps: followUps,
		Clock:     clk,
		Config:    Config{FallbackText: "fallback text", Model: "test-model"},
		Logger:    logger,
	}
}

func newFakeSender(t *testing.T) *wa.FakeSender {
	t.Helper()
	sender := wa.NewFakeSender()
	sender.OnSend = nil
	return sender
}

func fakeJob(f fixture) jobs.HandleInbound {
	return jobs.HandleInbound{
		ClientID:       f.client.ID,
		ConversationID: f.conversation.ID,
		MessageID:      f.message.ID,
	}
}

func loadFixtureLead(t *testing.T, db *store.DB, f fixture) store.Lead {
	t.Helper()
	lead, err := store.GetLead(context.Background(), db.Pool, f.client.ID, f.lead.ID)
	if err != nil {
		t.Fatalf("load lead: %v", err)
	}
	return *lead
}

package e2e

import (
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/config"
	"github.com/Mujadid2001/wa-deal-pulse/internal/convo"
	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/followup"
	"github.com/Mujadid2001/wa-deal-pulse/internal/httpx"
	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/llm"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	syncpkg "github.com/Mujadid2001/wa-deal-pulse/internal/sync"
	"github.com/Mujadid2001/wa-deal-pulse/internal/takeover"
	"github.com/Mujadid2001/wa-deal-pulse/internal/wa"
	"github.com/Mujadid2001/wa-deal-pulse/internal/webhook"
)

const (
	testDBLockKey = int64(0x77615f74657374)
	appSecret     = "demo-secret"
	phoneNumberID = "100000000000001"
	customerPhone = "923001111111"
	ownerPhone    = "923000000001"
	businessPhone = "923000000002"
	demoSheetID   = "demo-sheet"
)

type testEnv struct {
	db         *store.DB
	keyring    *crypto.Keyring
	clock      *clock.FakeClock
	logger     *slog.Logger
	sender     *wa.FakeSender
	provider   *llm.FakeProvider
	sheetsDir  string
	client     *store.Client
	number     *store.Number
	webhookURL string
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	ctx := context.Background()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	db := openEnvDB(t, ctx, url)
	keyring, err := crypto.NewKeyring(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatalf("keyring: %v", err)
	}
	e := &testEnv{
		db:        db,
		keyring:   keyring,
		clock:     clock.NewFakeClock(initialClock(time.Now())),
		logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		sender:    wa.NewFakeSender(),
		provider:  llm.NewFakeProvider(),
		sheetsDir: t.TempDir(),
	}
	e.client, e.number = seedDemo(t, e)
	e.startApp(t)
	return e
}

func openEnvDB(t *testing.T, ctx context.Context, url string) *store.DB {
	t.Helper()
	db, err := store.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(db.Close)

	conn, err := db.Pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire lock connection: %v", err)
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
			leads, conversations, messages, follow_ups, sync_logs, audit_events,
			river_job, river_queue, river_leader, river_notification
		 RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	return db
}

func initialClock(now time.Time) time.Time {
	loc, err := time.LoadLocation("Asia/Karachi")
	if err != nil {
		loc = time.FixedZone("PKT", 5*3600)
	}
	start := now.In(loc)
	for offset := 0; offset <= 8; offset++ {
		day := start.AddDate(0, 0, offset)
		if day.Weekday() == time.Sunday {
			continue
		}
		target := time.Date(day.Year(), day.Month(), day.Day(), 10, 0, 0, 0, loc)
		if target.After(now.Add(24 * time.Hour)) {
			return target.Add(-23 * time.Hour).UTC()
		}
	}
	return now.UTC().Add(48 * time.Hour)
}

func seedDemo(t *testing.T, e *testEnv) (*store.Client, *store.Number) {
	t.Helper()
	ctx := context.Background()
	sheetID := demoSheetID
	client := &store.Client{Name: "Demo Realty", Timezone: "Asia/Karachi", SheetID: &sheetID}
	if err := store.CreateClient(ctx, e.db.Pool, client); err != nil {
		t.Fatalf("create client: %v", err)
	}
	owner := ownerPhone
	number := &store.Number{
		ClientID:      client.ID,
		PhoneNumberID: phoneNumberID,
		OwnerPhone:    &owner,
	}
	if err := store.CreateNumber(ctx, e.db.Pool, number); err != nil {
		t.Fatalf("create number: %v", err)
	}
	secrets := map[string]string{
		store.SecretWAAppSecret: appSecret,
		store.SecretWAToken:     "demo",
		store.SecretLLMKey:      "demo",
	}
	for kind, value := range secrets {
		if err := store.SaveSecret(ctx, e.db.Pool, e.keyring, client.ID, kind, value); err != nil {
			t.Fatalf("save secret %s: %v", kind, err)
		}
	}
	if err := store.UpsertKnowledgeBase(ctx, e.db.Pool, &store.KnowledgeBase{
		ClientID:    client.ID,
		FAQ:         "Viewings are available Mon to Sat, 10am to 6pm.",
		Pricing:     "2-bed apartments from $120,000. 3-bed apartments from $180,000. Villas from $350,000.",
		Services:    "buy, sell, rent, property management",
		Tone:        "warm, professional",
		BookingLink: "https://example.com/book",
	}); err != nil {
		t.Fatalf("upsert knowledge: %v", err)
	}
	return client, number
}

func (e *testEnv) startApp(t *testing.T) {
	t.Helper()
	locker := &takeover.Locker{DB: e.db, Clock: e.clock, Logger: e.logger}
	scheduler := &followup.Scheduler{DB: e.db, Locker: locker, FirstFollowupHours: 22}
	followWorker := &followup.Worker{
		DB: e.db, Keyring: e.keyring, Sender: e.sender, Provider: e.provider,
		Locker: locker, Clock: e.clock, Model: "test-model", WATemplateFollowup: "followup_nudge",
	}
	syncWorker := &syncpkg.Worker{DB: e.db, Sheets: &syncpkg.FakeSheets{Dir: e.sheetsDir}}
	inbound := &convo.Handler{
		DB: e.db, Keyring: e.keyring, Sender: e.sender, Provider: e.provider,
		Locker: locker, FollowUps: scheduler, Clock: e.clock,
		Config: convo.Config{FallbackText: "Thanks for your message!", Model: "test-model"},
		Logger: e.logger,
	}
	classifier := &takeover.Classifier{
		DB: e.db, Keyring: e.keyring, Sender: e.sender, Locker: locker,
		Clock: e.clock, Logger: e.logger, TakeoverHours: 24,
	}
	registry := &jobs.Registry{
		HandleInbound: inbound.HandleInbound,
		ClassifyEcho:  classifier.ClassifyEcho,
		OwnerCommand:  classifier.OwnerCommand,
		FollowUp:      followWorker.Run,
		SyncLead:      syncWorker.Run,
	}
	enqueuer := e.startRiver(t, registry)
	inbound.Enqueuer = enqueuer
	scheduler.Enqueuer = enqueuer
	followWorker.Enqueuer = enqueuer

	handler := &webhook.Handler{
		DB: e.db, Keyring: e.keyring, Enqueuer: enqueuer, Clock: e.clock, Logger: e.logger,
	}
	router := httpx.NewRouter(config.Config{AppEnv: "test"}, e.logger, handler)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	e.webhookURL = server.URL + "/webhooks/whatsapp/" + e.number.WebhookToken
}

func (e *testEnv) startRiver(t *testing.T, registry *jobs.Registry) *jobs.RiverEnqueuer {
	t.Helper()
	client, err := jobs.NewClient(e.db.Pool, registry, e.logger)
	if err != nil {
		t.Fatalf("new river client: %v", err)
	}
	riverCtx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := client.Start(riverCtx); err != nil {
		t.Fatalf("start river: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer stopCancel()
		if err := client.Stop(stopCtx); err != nil {
			t.Errorf("stop river: %v", err)
		}
	})
	return jobs.NewRiverEnqueuer(client)
}

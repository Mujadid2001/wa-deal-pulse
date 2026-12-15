package main

import (
	"context"
	"encoding/base64"
	"os"
	"strings"
	"testing"

	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

const seedTestDBLockKey int64 = 0x77615f74657374

func TestSeedDemoIsIdempotent(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	db := openSeedTestDB(t, ctx, url)
	keyring, err := crypto.NewKeyring(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatalf("keyring: %v", err)
	}

	for i := 0; i < 2; i++ {
		if _, _, err := seedDemo(ctx, db, keyring); err != nil {
			t.Fatalf("seed run %d: %v", i+1, err)
		}
	}

	assertSeedState(t, ctx, db, keyring)
}

func assertSeedState(t *testing.T, ctx context.Context, db *store.DB, keyring *crypto.Keyring) {
	t.Helper()
	clients, err := store.ListClients(ctx, db.Pool)
	if err != nil {
		t.Fatalf("list clients: %v", err)
	}
	if len(clients) != 1 || clients[0].Name != demoClientName || clients[0].Timezone != demoTimezone {
		t.Fatalf("clients = %+v", clients)
	}
	client := clients[0]
	if client.SheetID == nil || *client.SheetID != demoSheetID {
		t.Fatalf("sheet id = %v, want %s", client.SheetID, demoSheetID)
	}
	number, err := store.GetNumberByPhoneNumberID(ctx, db.Pool, demoPhoneNumberID)
	if err != nil {
		t.Fatalf("get number: %v", err)
	}
	if number.ClientID != client.ID || number.WebhookToken != demoWebhookToken ||
		number.VerifyToken != demoVerifyToken || number.OwnerPhone == nil ||
		*number.OwnerPhone != demoOwnerPhone {
		t.Fatalf("number = %+v", number)
	}
	secrets := map[string]string{
		store.SecretWAAppSecret: demoWAAppSecret,
		store.SecretWAToken:     demoWAToken,
		store.SecretLLMKey:      demoLLMKey,
	}
	for kind, want := range secrets {
		got, err := store.GetSecret(ctx, db.Pool, keyring, client.ID, kind)
		if err != nil {
			t.Fatalf("get secret %s: %v", kind, err)
		}
		if got != want {
			t.Fatalf("secret %s = %q, want %q", kind, got, want)
		}
	}
	knowledge, err := store.GetKnowledgeBase(ctx, db.Pool, client.ID)
	if err != nil {
		t.Fatalf("get knowledge: %v", err)
	}
	if !strings.Contains(knowledge.FAQ, "Mon to Sat, 10am to 6pm") ||
		!strings.Contains(knowledge.Pricing, "$120,000") ||
		!strings.Contains(knowledge.Services, "property management") ||
		knowledge.Tone != demoTone || knowledge.BookingLink != demoBookingLink {
		t.Fatalf("knowledge = %+v", knowledge)
	}
}

func TestWebhookURL(t *testing.T) {
	if got := webhookURL("http://example.com/"); got != "http://example.com/webhooks/whatsapp/demo-token" {
		t.Fatalf("webhook url = %q", got)
	}
}

func openSeedTestDB(t *testing.T, ctx context.Context, url string) *store.DB {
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
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, seedTestDBLockKey); err != nil {
		conn.Release()
		t.Fatalf("lock test database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, seedTestDBLockKey); err != nil {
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

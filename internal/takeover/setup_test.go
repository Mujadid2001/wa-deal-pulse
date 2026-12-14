package takeover

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/Mujadid2001/wa-deal-pulse/internal/wa"
	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const testDBLockKey int64 = 0x77615f74657374

type fixture struct {
	client       *store.Client
	number       *store.Number
	lead         *store.Lead
	conversation store.Conversation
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

func newFixture(t *testing.T, db *store.DB, keyring *crypto.Keyring) fixture {
	t.Helper()

	ctx := context.Background()
	client := &store.Client{Name: "Acme"}
	if err := store.CreateClient(ctx, db.Pool, client); err != nil {
		t.Fatalf("create client: %v", err)
	}
	ownerPhone := "923009999999"
	number := &store.Number{ClientID: client.ID, PhoneNumberID: "phone-number-id", OwnerPhone: &ownerPhone}
	if err := store.CreateNumber(ctx, db.Pool, number); err != nil {
		t.Fatalf("create number: %v", err)
	}
	lead, _, err := store.UpsertLeadByPhone(ctx, db.Pool, client.ID, number.ID, "923001234567", "Ali")
	if err != nil {
		t.Fatalf("create lead: %v", err)
	}
	conversation, err := store.GetOrCreateConversation(ctx, db.Pool, client.ID, lead.ID)
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	if err := store.SaveSecret(ctx, db.Pool, keyring, client.ID, store.SecretWAToken, "wa-token"); err != nil {
		t.Fatalf("save whatsapp token: %v", err)
	}

	return fixture{client: client, number: number, lead: &lead, conversation: conversation}
}

func newRedis(t *testing.T) (*redis.Client, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { client.Close() })
	return client, mr
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func testClock() *clock.FakeClock {
	return clock.NewFakeClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
}

func newSender(t *testing.T) *wa.FakeSender {
	t.Helper()
	return wa.NewFakeSender()
}

func loadLead(t *testing.T, db *store.DB, f fixture) store.Lead {
	t.Helper()
	lead, err := store.GetLead(context.Background(), db.Pool, f.client.ID, f.lead.ID)
	if err != nil {
		t.Fatalf("load lead: %v", err)
	}
	return *lead
}

func loadConversation(t *testing.T, db *store.DB, clientID, id uuid.UUID) store.Conversation {
	t.Helper()
	conv, err := store.GetConversation(context.Background(), db.Pool, clientID, id)
	if err != nil {
		t.Fatalf("load conversation: %v", err)
	}
	return *conv
}

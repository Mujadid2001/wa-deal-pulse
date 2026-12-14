package brief

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
)

const testDBLockKey int64 = 0x77615f74657374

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

func createClient(t *testing.T, db *store.DB, name, timezone, briefTime string) store.Client {
	t.Helper()

	client := &store.Client{Name: name, Timezone: timezone, BriefTime: briefTime}
	if err := store.CreateClient(context.Background(), db.Pool, client); err != nil {
		t.Fatalf("create client: %v", err)
	}
	return *client
}

func createNumber(
	t *testing.T,
	db *store.DB,
	clientID uuid.UUID,
	ownerPhone *string,
	ownerLastInboundAt *time.Time,
) store.Number {
	t.Helper()

	number := &store.Number{
		ClientID:           clientID,
		PhoneNumberID:      "pn-" + uuid.NewString(),
		OwnerPhone:         ownerPhone,
		OwnerLastInboundAt: ownerLastInboundAt,
	}
	if err := store.CreateNumber(context.Background(), db.Pool, number); err != nil {
		t.Fatalf("create number: %v", err)
	}
	return *number
}

func loadClient(t *testing.T, db *store.DB, clientID uuid.UUID) *store.Client {
	t.Helper()

	client, err := store.GetClient(context.Background(), db.Pool, clientID)
	if err != nil {
		t.Fatalf("load client: %v", err)
	}
	return client
}

func fakeClock(at time.Time) *clock.FakeClock {
	return clock.NewFakeClock(at)
}

func ptr(value string) *string {
	return &value
}

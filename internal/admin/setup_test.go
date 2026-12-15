package admin

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"os"
	"testing"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/Mujadid2001/wa-deal-pulse/internal/takeover"
	"golang.org/x/crypto/bcrypt"
)

const adminTestDBLockKey int64 = 0x77615f74657374

func newAdminTestDB(t *testing.T) *store.DB {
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
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, adminTestDBLockKey); err != nil {
		conn.Release()
		t.Fatalf("lock test database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, adminTestDBLockKey); err != nil {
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

func newAdminTestKeyring(t *testing.T) *crypto.Keyring {
	t.Helper()
	kr, err := crypto.NewKeyring(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x22}, 32)))
	if err != nil {
		t.Fatalf("new keyring: %v", err)
	}
	return kr
}

func newDBTestServer(t *testing.T, db *store.DB, clk clock.Clock, enqueuers ...jobs.Enqueuer) *Server {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	cfg := Config{
		AdminEmail:        testEmail,
		AdminPasswordHash: string(hash),
		SessionSecret:     testSecret,
		AppEnv:            "development",
		PublicBaseURL:     "https://deals.example",
		DB:                db,
		Keyring:           newAdminTestKeyring(t),
		Locker:            &takeover.Locker{DB: db, Clock: clk},
		TakeoverHours:     24,
	}
	if len(enqueuers) > 0 {
		cfg.Enqueuer = enqueuers[0]
	}
	server, err := New(cfg, clk)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	return server
}

func loginCookie(t *testing.T, server *Server) *http.Cookie {
	t.Helper()
	csrf := loginCSRF(t, server)
	login := submitLogin(t, server, testEmail, testPassword, csrf)
	cookie := sessionCookie(t, login)
	return cookie
}

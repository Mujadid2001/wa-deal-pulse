package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/gin-gonic/gin"
)

const (
	appSecret     = "test-app-secret"
	ownerPhone    = "15559999999"
	customerPhone = "15550001111"
	testDBLockKey = int64(0x77615f74657374)
)

type testEnv struct {
	handler  *Handler
	db       *store.DB
	enqueuer *jobs.FakeEnqueuer
	keyring  *crypto.Keyring
	client   *store.Client
	number   *store.Number
	clock    *clock.FakeClock
}

func newTestEnv(t *testing.T) *testEnv {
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

	lockTestDB(t, db)

	if err := store.Migrate(ctx, url); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	if _, err := db.Pool.Exec(ctx,
		`TRUNCATE clients, whatsapp_numbers, client_secrets, knowledge_bases,
			leads, conversations, messages, follow_ups, sync_logs, audit_events
		 RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	keyring, err := crypto.NewKeyring(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatalf("keyring: %v", err)
	}

	client := &store.Client{Name: "Test Client"}
	if err := store.CreateClient(ctx, db.Pool, client); err != nil {
		t.Fatalf("create client: %v", err)
	}

	owner := ownerPhone
	number := &store.Number{
		ClientID:      client.ID,
		PhoneNumberID: "123456789012345",
		OwnerPhone:    &owner,
	}
	if err := store.CreateNumber(ctx, db.Pool, number); err != nil {
		t.Fatalf("create number: %v", err)
	}

	if err := store.SaveSecret(ctx, db.Pool, keyring, client.ID, store.SecretWAAppSecret, appSecret); err != nil {
		t.Fatalf("save secret: %v", err)
	}

	enqueuer := &jobs.FakeEnqueuer{}
	clock := clock.NewFakeClock(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))

	return &testEnv{
		handler: &Handler{
			DB:       db,
			Keyring:  keyring,
			Enqueuer: enqueuer,
			Clock:    clock,
			Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		},
		db:       db,
		enqueuer: enqueuer,
		keyring:  keyring,
		client:   client,
		number:   number,
		clock:    clock,
	}
}

func lockTestDB(t *testing.T, db *store.DB) {
	t.Helper()

	ctx := context.Background()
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
}

func (e *testEnv) router() *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/webhooks/whatsapp/:token", e.handler.Get)
	router.POST("/webhooks/whatsapp/:token", e.handler.Post)
	return router
}

func (e *testEnv) get(t *testing.T, token string, query string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/webhooks/whatsapp/"+token+query, nil)
	rec := httptest.NewRecorder()
	e.router().ServeHTTP(rec, req)
	return rec
}

func (e *testEnv) post(t *testing.T, token string, body []byte, signature string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/webhooks/whatsapp/"+token, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if signature != "" {
		req.Header.Set("X-Hub-Signature-256", signature)
	}
	rec := httptest.NewRecorder()
	e.router().ServeHTTP(rec, req)
	return rec
}

func (e *testEnv) postSigned(t *testing.T, token string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	return e.post(t, token, body, signBody(appSecret, body))
}

func (e *testEnv) postValid(t *testing.T, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	return e.postSigned(t, e.number.WebhookToken, body)
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile("../wa/testdata/" + name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return body
}

func signBody(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func (e *testEnv) countRows(t *testing.T, table string) int {
	t.Helper()
	var count int
	if err := e.db.Pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}

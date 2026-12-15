package httpx

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/config"
)

func hardeningLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestWebhookRateLimitPerIP(t *testing.T) {
	router := NewRouter(config.Config{}, hardeningLogger(), &stubWebhook{})

	for i := 0; i < webhookRateLimit; i++ {
		req := httptest.NewRequest(http.MethodPost, "/webhooks/whatsapp/token", nil)
		req.RemoteAddr = "198.51.100.10:1234"
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d status = %d, want 200", i+1, rec.Code)
		}
	}

	blocked := httptest.NewRequest(http.MethodPost, "/webhooks/whatsapp/token", nil)
	blocked.RemoteAddr = "198.51.100.10:1234"
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, blocked)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("121st status = %d, want 429", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "too many") {
		t.Fatalf("429 body = %q", rec.Body.String())
	}

	other := httptest.NewRequest(http.MethodPost, "/webhooks/whatsapp/token", nil)
	other.RemoteAddr = "198.51.100.11:1234"
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, other)
	if rec.Code != http.StatusOK {
		t.Fatalf("other IP status = %d, want 200", rec.Code)
	}
}

func TestWebhookRateLimiterResetsAndCleansUp(t *testing.T) {
	clk := clock.NewFakeClock(time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC))
	limiter := newWebhookRateLimiter(120, time.Minute, clk)
	for i := 0; i < 120; i++ {
		if !limiter.Allow("203.0.113.1") {
			t.Fatalf("request %d unexpectedly blocked", i+1)
		}
	}
	if limiter.Allow("203.0.113.1") {
		t.Fatal("121st request allowed in same window")
	}
	clk.Advance(time.Minute)
	if !limiter.Allow("203.0.113.1") {
		t.Fatal("request blocked after window reset")
	}
	if !limiter.Allow("203.0.113.2") {
		t.Fatal("second IP blocked")
	}
	clk.Advance(2 * time.Minute)
	limiter.Allow("203.0.113.3")
	limiter.mu.Lock()
	defer limiter.mu.Unlock()
	if len(limiter.entries) != 1 {
		t.Fatalf("entries = %d, want 1 after cleanup", len(limiter.entries))
	}
}

func TestReadyz(t *testing.T) {
	ok := func(context.Context) error { return nil }
	fail := func(context.Context) error { return errors.New("down") }

	cases := []struct {
		name       string
		checks     ReadinessChecks
		wantCode   int
		wantStatus string
	}{
		{"all ready", ReadinessChecks{Postgres: ok, Redis: ok}, http.StatusOK, `"status":"ok"`},
		{"redis degraded", ReadinessChecks{Postgres: ok, Redis: fail}, http.StatusOK, `"status":"degraded"`},
		{"postgres down", ReadinessChecks{Postgres: fail, Redis: ok}, http.StatusServiceUnavailable, `"status":"unavailable"`},
		{"both down", ReadinessChecks{Postgres: fail, Redis: fail}, http.StatusServiceUnavailable, `"status":"unavailable"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := NewRouterWithReadiness(config.Config{}, hardeningLogger(), tc.checks)
			req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.wantCode, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.wantStatus) {
				t.Fatalf("body = %q, want %s", rec.Body.String(), tc.wantStatus)
			}
		})
	}
}

func TestReadyzChecksHonorTimeout(t *testing.T) {
	block := func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}
	router := NewRouterWithReadiness(config.Config{}, hardeningLogger(), ReadinessChecks{Postgres: block, Redis: block})
	start := time.Now()
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if elapsed := time.Since(start); elapsed > 2*readyCheckTimeout+500*time.Millisecond {
		t.Fatalf("readyz took %s, want bounded by timeout", elapsed)
	}
}

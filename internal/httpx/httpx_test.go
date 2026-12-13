package httpx

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Mujadid2001/wa-deal-pulse/internal/config"
	"github.com/gin-gonic/gin"
)

func TestHealthz(t *testing.T) {
	cfg := config.Config{
		HTTPAddr: ":8080",
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	router := NewRouter(cfg, logger)

	req := httptest.NewRequest("GET", "/healthz", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	expectedBody := `{"status":"ok"}`
	if strings.TrimSpace(w.Body.String()) != expectedBody {
		t.Errorf("expected body %q, got %q", expectedBody, w.Body.String())
	}
}

type stubWebhook struct {
	getCalled  bool
	postCalled bool
}

func (s *stubWebhook) Get(c *gin.Context) {
	s.getCalled = true
	c.Status(http.StatusOK)
}

func (s *stubWebhook) Post(c *gin.Context) {
	s.postCalled = true
	c.Status(http.StatusOK)
}

func TestWebhookRoutes(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := &stubWebhook{}
	router := NewRouter(config.Config{}, logger, handler)

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		req := httptest.NewRequest(method, "/webhooks/whatsapp/token", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("%s status = %d, want %d", method, w.Code, http.StatusOK)
		}
	}
	if !handler.getCalled || !handler.postCalled {
		t.Fatalf("webhook handler not called: get=%v post=%v", handler.getCalled, handler.postCalled)
	}
}

func TestAccessLogRedactsPathParameters(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	handler := &stubWebhook{}
	router := NewRouter(config.Config{}, logger, handler)

	req := httptest.NewRequest(http.MethodGet, "/webhooks/whatsapp/secret-token", nil)
	router.ServeHTTP(httptest.NewRecorder(), req)

	if strings.Contains(buf.String(), "secret-token") {
		t.Fatalf("access log leaked path parameter: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "/webhooks/whatsapp/:token") {
		t.Fatalf("access log missing route pattern: %s", buf.String())
	}
}

func TestAccessLogDoesNotLeakUnmatchedPath(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	router := NewRouter(config.Config{}, logger)

	req := httptest.NewRequest(http.MethodPut, "/webhooks/whatsapp/secret-token", nil)
	router.ServeHTTP(httptest.NewRecorder(), req)

	if strings.Contains(buf.String(), "secret-token") {
		t.Fatalf("access log leaked unmatched path: %s", buf.String())
	}
}

func TestNoWebhookRoutesWithoutHandler(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := NewRouter(config.Config{}, logger)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/whatsapp/token", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestPanicRecovery(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := NewRouter(config.Config{}, logger)
	router.GET("/panic", func(c *gin.Context) {
		panic("boom")
	})

	req := httptest.NewRequest("GET", "/panic", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "boom") {
		t.Errorf("response leaked panic value: %q", w.Body.String())
	}
}

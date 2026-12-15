package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Mujadid2001/wa-deal-pulse/internal/config"
)

func TestVersionRoute(t *testing.T) {
	old := Version
	t.Cleanup(func() { Version = old })
	Version = "abc1234"

	router := NewRouter(config.Config{}, hardeningLogger())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/version", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "abc1234") {
		t.Fatalf("body = %q, want commit", rec.Body.String())
	}
}

package admin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
)

func assertSecurityHeaders(t *testing.T, header http.Header) {
	t.Helper()
	if got := header.Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("X-Frame-Options = %q, want DENY", got)
	}
	if got := header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := header.Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("Referrer-Policy = %q, want no-referrer", got)
	}
	csp := header.Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self'", "https://cdn.jsdelivr.net", "https://unpkg.com"} {
		if !strings.Contains(csp, want) {
			t.Fatalf("CSP = %q, missing %q", csp, want)
		}
	}
	for _, disallowed := range []string{"unsafe-inline", "unsafe-eval", "*"} {
		if strings.Contains(csp, disallowed) {
			t.Fatalf("CSP = %q, must not contain %q", csp, disallowed)
		}
	}
}

func TestAdminSecurityHeaders(t *testing.T) {
	server, err := New(Config{AppEnv: "development"}, clock.NewFakeClock(time.Now()))
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	paths := []string{"/admin/login", "/admin", "/admin/static/admin.css", "/admin/static/admin.js", "/admin/static/missing"}
	for _, path := range paths {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		assertSecurityHeaders(t, rec.Header())
	}
}

func TestAdminStaticAssets(t *testing.T) {
	server, err := New(Config{AppEnv: "development"}, clock.NewFakeClock(time.Now()))
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	cases := []struct {
		path        string
		contentType string
	}{
		{"/admin/static/admin.css", "text/css"},
		{"/admin/static/admin.js", "text/javascript"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d", tc.path, rec.Code)
		}
		if !strings.HasPrefix(rec.Header().Get("Content-Type"), tc.contentType) {
			t.Fatalf("%s content-type = %q", tc.path, rec.Header().Get("Content-Type"))
		}
		if rec.Body.Len() == 0 {
			t.Fatalf("%s empty body", tc.path)
		}
	}
}

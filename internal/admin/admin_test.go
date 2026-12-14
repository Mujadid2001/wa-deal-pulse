package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"golang.org/x/crypto/bcrypt"
)

const (
	testEmail    = "admin@example.com"
	testPassword = "correct horse battery staple"
	testSecret   = "test-session-secret"
)

func newTestServer(t *testing.T, clk clock.Clock) *Server {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	server, err := New(Config{
		AdminEmail:        testEmail,
		AdminPasswordHash: string(hash),
		SessionSecret:     testSecret,
		AppEnv:            "development",
	}, clk)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	return server
}

func request(t *testing.T, server *Server, method, path string, form url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var body *strings.Reader
	if form == nil {
		body = strings.NewReader("")
	} else {
		body = strings.NewReader(form.Encode())
	}
	req := httptest.NewRequest(method, path, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	server.ServeHTTP(w, req)
	return w
}

var csrfPattern = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

func loginCSRF(t *testing.T, server *Server) string {
	t.Helper()
	w := request(t, server, http.MethodGet, loginPath, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("login form status = %d, want %d", w.Code, http.StatusOK)
	}
	match := csrfPattern.FindStringSubmatch(w.Body.String())
	if len(match) != 2 {
		t.Fatalf("login form missing csrf field: %s", w.Body.String())
	}
	return match[1]
}

func submitLogin(t *testing.T, server *Server, email, password, csrf string) *httptest.ResponseRecorder {
	t.Helper()
	return request(t, server, http.MethodPost, loginPath, url.Values{
		"email":    {email},
		"password": {password},
		"csrf":     {csrf},
	})
}

func sessionCookie(t *testing.T, w *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == sessionCookieName {
			return cookie
		}
	}
	t.Fatal("session cookie not set")
	return nil
}

func TestLoggedOutRedirectsToLogin(t *testing.T) {
	server := newTestServer(t, clock.NewFakeClock(time.Now()))
	w := request(t, server, http.MethodGet, "/admin", nil)

	if w.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusFound)
	}
	if location := w.Header().Get("Location"); location != loginPath {
		t.Fatalf("location = %q, want %q", location, loginPath)
	}
}

func TestWrongPasswordFails(t *testing.T) {
	server := newTestServer(t, clock.NewFakeClock(time.Now()))
	csrf := loginCSRF(t, server)
	w := submitLogin(t, server, testEmail, "wrong", csrf)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
	if !strings.Contains(w.Body.String(), genericLoginError) {
		t.Fatalf("body missing generic error: %s", w.Body.String())
	}
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == sessionCookieName && cookie.Value != "" {
			t.Fatal("failed login set a session cookie")
		}
	}
}

func TestCorrectPasswordSetsCookie(t *testing.T) {
	server := newTestServer(t, clock.NewFakeClock(time.Now()))
	csrf := loginCSRF(t, server)
	w := submitLogin(t, server, testEmail, testPassword, csrf)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	cookie := sessionCookie(t, w)
	if !cookie.HttpOnly {
		t.Fatal("session cookie is not HttpOnly")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("SameSite = %v, want Lax", cookie.SameSite)
	}
	if cookie.Secure {
		t.Fatal("session cookie is Secure in development")
	}
	if cookie.Value == "" {
		t.Fatal("session cookie value is empty")
	}
}

func TestProtectedPageLoadsWithCookie(t *testing.T) {
	server := newTestServer(t, clock.NewFakeClock(time.Now()))
	csrf := loginCSRF(t, server)
	login := submitLogin(t, server, testEmail, testPassword, csrf)
	cookie := sessionCookie(t, login)

	w := request(t, server, http.MethodGet, "/admin", nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if !strings.Contains(w.Body.String(), "Dashboard") {
		t.Fatalf("dashboard body missing heading: %s", w.Body.String())
	}
}

func TestTamperedCookieIsRejected(t *testing.T) {
	server := newTestServer(t, clock.NewFakeClock(time.Now()))
	csrf := loginCSRF(t, server)
	login := submitLogin(t, server, testEmail, testPassword, csrf)
	cookie := sessionCookie(t, login)

	tampered := *cookie
	if tampered.Value[0] == 'A' {
		tampered.Value = "B" + tampered.Value[1:]
	} else {
		tampered.Value = "A" + tampered.Value[1:]
	}

	w := request(t, server, http.MethodGet, "/admin", nil, &tampered)
	if w.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusFound)
	}
}

func TestExpiredCookieIsRejected(t *testing.T) {
	clk := clock.NewFakeClock(time.Now())
	server := newTestServer(t, clk)
	csrf := loginCSRF(t, server)
	login := submitLogin(t, server, testEmail, testPassword, csrf)
	cookie := sessionCookie(t, login)

	clk.Advance(sessionTTL + time.Second)

	w := request(t, server, http.MethodGet, "/admin", nil, cookie)
	if w.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusFound)
	}
}

func TestPostWithoutCSRFIsForbidden(t *testing.T) {
	server := newTestServer(t, clock.NewFakeClock(time.Now()))

	w := request(t, server, http.MethodPost, loginPath, url.Values{
		"email":    {testEmail},
		"password": {testPassword},
	})
	if w.Code != http.StatusForbidden {
		t.Fatalf("login status = %d, want %d", w.Code, http.StatusForbidden)
	}

	csrf := loginCSRF(t, server)
	login := submitLogin(t, server, testEmail, testPassword, csrf)
	cookie := sessionCookie(t, login)

	w = request(t, server, http.MethodPost, "/admin/unknown", url.Values{}, cookie)
	if w.Code != http.StatusForbidden {
		t.Fatalf("protected status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestThrottleAfterFiveFailures(t *testing.T) {
	clk := clock.NewFakeClock(time.Now())
	server := newTestServer(t, clk)
	csrf := loginCSRF(t, server)

	for attempt := 1; attempt <= maxFailedAttempts; attempt++ {
		w := submitLogin(t, server, testEmail, "wrong", csrf)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want %d", attempt, w.Code, http.StatusUnauthorized)
		}
	}

	w := submitLogin(t, server, testEmail, testPassword, csrf)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("throttled status = %d, want %d", w.Code, http.StatusTooManyRequests)
	}

	clk.Advance(attemptWindow)
	w = submitLogin(t, server, testEmail, testPassword, csrf)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("after window status = %d, want %d", w.Code, http.StatusSeeOther)
	}
}

func TestRenderFailureReturns500Page(t *testing.T) {
	server := newTestServer(t, clock.NewFakeClock(time.Now()))
	w := httptest.NewRecorder()

	server.render(context.Background(), w, http.StatusOK, "missing.html", pageData{})

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
	if !strings.Contains(w.Body.String(), "Something went wrong") {
		t.Fatalf("body missing error page: %s", w.Body.String())
	}
}

package admin

import (
	"crypto/subtle"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/Mujadid2001/wa-deal-pulse/internal/takeover"
	"golang.org/x/crypto/bcrypt"
)

const (
	sessionCookieName = "admin_session"
	sessionTTL        = 12 * time.Hour
	loginPath         = "/admin/login"
	genericLoginError = "Invalid email or password."
)

type Config struct {
	AdminEmail        string
	AdminPasswordHash string
	SessionSecret     string
	AppEnv            string
	PublicBaseURL     string
	DB                *store.DB
	Keyring           *crypto.Keyring
	Locker            *takeover.Locker
	Enqueuer          jobs.Enqueuer
	TakeoverHours     int
}

type Server struct {
	cfg        Config
	clock      clock.Clock
	templates  *pageTemplates
	throttle   *loginThrottle
	controller *takeover.Controller
	protected  http.Handler
}

func New(cfg Config, clk clock.Clock) (*Server, error) {
	if clk == nil {
		clk = clock.RealClock{}
	}
	templates, err := loadTemplates()
	if err != nil {
		return nil, err
	}
	if cfg.Locker == nil && cfg.DB != nil {
		cfg.Locker = &takeover.Locker{DB: cfg.DB, Clock: clk}
	}
	s := &Server{
		cfg:        cfg,
		clock:      clk,
		templates:  templates,
		throttle:   newLoginThrottle(clk),
		controller: &takeover.Controller{DB: cfg.DB, Locker: cfg.Locker, TakeoverHours: cfg.TakeoverHours},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /admin", s.handleDashboard)
	mux.HandleFunc("GET /admin/logout", s.handleLogout)
	mux.HandleFunc("GET /admin/clients", s.handleClients)
	mux.HandleFunc("POST /admin/clients", s.handleCreateClient)
	mux.HandleFunc("GET /admin/clients/{id}", s.handleClientDetail)
	mux.HandleFunc("POST /admin/clients/{id}", s.handleUpdateClient)
	mux.HandleFunc("POST /admin/clients/{id}/numbers", s.handleAddNumber)
	mux.HandleFunc("POST /admin/clients/{id}/secrets", s.handleSaveSecrets)
	mux.HandleFunc("POST /admin/clients/{id}/knowledge", s.handleSaveKnowledge)
	mux.HandleFunc("POST /admin/numbers/{id}/kill-switch", s.handleKillSwitch)
	mux.HandleFunc("GET /admin/leads", s.handleLeads)
	mux.HandleFunc("GET /admin/leads/{id}", s.handleLeadDetail)
	mux.HandleFunc("POST /admin/leads/{id}/pause", s.handlePauseAI)
	mux.HandleFunc("POST /admin/leads/{id}/resume", s.handleResumeAI)
	mux.HandleFunc("GET /admin/review", s.handleReview)
	mux.HandleFunc("GET /admin/sync", s.handleSyncProblems)
	mux.HandleFunc("POST /admin/sync/{id}/retry", s.handleRetrySync)
	s.protected = s.requireAuth(s.requireCSRF(mux))
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w)
	if strings.HasPrefix(r.URL.Path, "/admin/static/") {
		s.serveStatic(w, r)
		return
	}
	if r.URL.Path == loginPath {
		if isStateChanging(r.Method) && !s.validCSRF(r) {
			http.Error(w, "invalid csrf token", http.StatusForbidden)
			return
		}
		s.serveLogin(w, r)
		return
	}
	s.protected.ServeHTTP(w, r)
}

func (s *Server) serveLogin(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleLoginForm(w, r)
	case http.MethodPost:
		s.handleLogin(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.sessionValue(r); !ok {
			http.Redirect(w, r, loginPath, http.StatusFound)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isStateChanging(r.Method) && !s.validCSRF(r) {
			http.Error(w, "invalid csrf token", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleLoginForm(w http.ResponseWriter, r *http.Request) {
	s.render(r.Context(), w, http.StatusOK, "login.html", pageData{
		Title: "Login",
		CSRF:  s.csrfToken(r),
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !s.throttle.Allow(ip) {
		http.Error(w, "too many login attempts", http.StatusTooManyRequests)
		return
	}

	email := strings.TrimSpace(r.PostFormValue("email"))
	password := r.PostFormValue("password")

	emailOK := subtle.ConstantTimeCompare([]byte(email), []byte(s.cfg.AdminEmail)) == 1
	passwordErr := bcrypt.CompareHashAndPassword([]byte(s.cfg.AdminPasswordHash), []byte(password))
	if !emailOK || passwordErr != nil {
		s.throttle.Fail(ip)
		s.render(r.Context(), w, http.StatusUnauthorized, "login.html", pageData{
			Title: "Login",
			Email: email,
			Error: genericLoginError,
			CSRF:  s.csrfToken(r),
		})
		return
	}

	s.throttle.Reset(ip)
	value, expiry := s.issueSession()
	http.SetCookie(w, s.sessionCookie(value, expiry))
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	expired := s.clock.Now().Add(-time.Hour)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/admin",
		Expires:  expired,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cfg.AppEnv != "development",
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, loginPath, http.StatusFound)
}

func (s *Server) sessionCookie(value string, expiry time.Time) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    value,
		Path:     "/admin",
		Expires:  expiry,
		MaxAge:   int(sessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   s.cfg.AppEnv != "development",
		SameSite: http.SameSiteLaxMode,
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	if r.RemoteAddr != "" {
		return r.RemoteAddr
	}
	return "unknown"
}

package admin

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (s *Server) issueSession() (string, time.Time) {
	expiry := s.clock.Now().Add(sessionTTL)
	expiryText := strconv.FormatInt(expiry.Unix(), 10)
	signature := sessionSignature(s.cfg.SessionSecret, expiryText)
	payload := expiryText + "." + base64.RawURLEncoding.EncodeToString(signature)
	value := base64.RawURLEncoding.EncodeToString([]byte(payload))
	return value, expiry
}

func (s *Server) sessionValue(r *http.Request) (string, bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		return "", false
	}
	if !s.validSessionValue(cookie.Value) {
		return "", false
	}
	return cookie.Value, true
}

func (s *Server) validSessionValue(value string) bool {
	payload, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return false
	}
	parts := strings.Split(string(payload), ".")
	if len(parts) != 2 {
		return false
	}
	expiry, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return false
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	expected := sessionSignature(s.cfg.SessionSecret, parts[0])
	if !hmac.Equal(signature, expected) {
		return false
	}
	return s.clock.Now().Unix() < expiry
}

func sessionSignature(secret, expiry string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(expiry))
	return mac.Sum(nil)
}

func (s *Server) csrfToken(r *http.Request) string {
	sessionValue := ""
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		sessionValue = cookie.Value
	}
	return csrfToken(s.cfg.SessionSecret, sessionValue)
}

func csrfToken(secret, sessionValue string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(sessionValue))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Server) validCSRF(r *http.Request) bool {
	if err := r.ParseForm(); err != nil {
		return false
	}
	provided := r.PostFormValue("csrf")
	if provided == "" {
		return false
	}
	return hmac.Equal([]byte(provided), []byte(s.csrfToken(r)))
}

func isStateChanging(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

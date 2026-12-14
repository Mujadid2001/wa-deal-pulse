package admin

import (
	"sync"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
)

const (
	maxFailedAttempts = 5
	attemptWindow     = 10 * time.Minute
)

type loginAttempt struct {
	count int
	reset time.Time
}

type loginThrottle struct {
	mu       sync.Mutex
	clock    clock.Clock
	attempts map[string]loginAttempt
}

func newLoginThrottle(clk clock.Clock) *loginThrottle {
	return &loginThrottle{
		clock:    clk,
		attempts: make(map[string]loginAttempt),
	}
}

func (t *loginThrottle) Allow(ip string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	attempt, ok := t.attempts[ip]
	if !ok {
		return true
	}
	if !t.clock.Now().Before(attempt.reset) {
		delete(t.attempts, ip)
		return true
	}
	return attempt.count < maxFailedAttempts
}

func (t *loginThrottle) Fail(ip string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := t.clock.Now()
	attempt, ok := t.attempts[ip]
	if !ok || !now.Before(attempt.reset) {
		attempt = loginAttempt{reset: now.Add(attemptWindow)}
	}
	attempt.count++
	t.attempts[ip] = attempt
}

func (t *loginThrottle) Reset(ip string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.attempts, ip)
}

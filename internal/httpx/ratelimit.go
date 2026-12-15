package httpx

import (
	"net"
	"sync"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/gin-gonic/gin"
	"net/http"
)

const (
	webhookRateLimit  = 120
	webhookRateWindow = time.Minute
)

type rateEntry struct {
	start time.Time
	count int
}

type webhookRateLimiter struct {
	mu          sync.Mutex
	limit       int
	window      time.Duration
	clock       clock.Clock
	entries     map[string]*rateEntry
	lastCleanup time.Time
}

func newWebhookRateLimiter(limit int, window time.Duration, clk clock.Clock) *webhookRateLimiter {
	if clk == nil {
		clk = clock.RealClock{}
	}
	return &webhookRateLimiter{
		limit:   limit,
		window:  window,
		clock:   clk,
		entries: make(map[string]*rateEntry),
	}
}

func (l *webhookRateLimiter) Allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.clock.Now()
	l.cleanupLocked(now)
	entry, ok := l.entries[ip]
	if !ok || !now.Before(entry.start.Add(l.window)) {
		entry = &rateEntry{start: now}
		l.entries[ip] = entry
	}
	if entry.count >= l.limit {
		return false
	}
	entry.count++
	return true
}

func (l *webhookRateLimiter) cleanupLocked(now time.Time) {
	if !l.lastCleanup.IsZero() && now.Sub(l.lastCleanup) < l.window {
		return
	}
	for ip, entry := range l.entries {
		if !now.Before(entry.start.Add(l.window)) {
			delete(l.entries, ip)
		}
	}
	l.lastCleanup = now
}

func webhookRateLimitMiddleware(limiter *webhookRateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !limiter.Allow(remoteIP(c.Request.RemoteAddr)) {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many requests"})
			return
		}
		c.Next()
	}
}

func remoteIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		return host
	}
	if remoteAddr == "" {
		return "unknown"
	}
	return remoteAddr
}

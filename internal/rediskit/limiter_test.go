package rediskit

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestNewClient(t *testing.T) {
	mr := miniredis.RunT(t)

	client, err := NewClient("redis://" + mr.Addr())
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	if err := client.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("ping: %v", err)
	}

	if _, err := NewClient(""); err == nil {
		t.Fatal("expected empty url error")
	}
	if _, err := NewClient("not a redis url"); err == nil {
		t.Fatal("expected invalid url error")
	}
}

func TestRedisLimiterWindow(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { client.Close() })

	limiter := &RedisLimiter{Redis: client}
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		allowed, err := limiter.Allow(ctx, "rl:test", 2, time.Minute)
		if err != nil {
			t.Fatalf("allow %d: %v", i, err)
		}
		if !allowed {
			t.Fatalf("allow %d = false, want true", i)
		}
	}

	allowed, err := limiter.Allow(ctx, "rl:test", 2, time.Minute)
	if err != nil {
		t.Fatalf("allow over limit: %v", err)
	}
	if allowed {
		t.Fatal("allow over limit = true, want false")
	}

	mr.FastForward(time.Minute)
	allowed, err = limiter.Allow(ctx, "rl:test", 2, time.Minute)
	if err != nil {
		t.Fatalf("allow after window: %v", err)
	}
	if !allowed {
		t.Fatal("allow after window = false, want true")
	}
}

func TestRedisLimiterNilClientAllows(t *testing.T) {
	limiter := &RedisLimiter{}
	allowed, err := limiter.Allow(context.Background(), "rl:test", 1, time.Minute)
	if err != nil {
		t.Fatalf("allow: %v", err)
	}
	if !allowed {
		t.Fatal("nil client should fail open")
	}
}

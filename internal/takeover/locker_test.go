package takeover

import (
	"context"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestLockerLockIsLockedRelease(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	f := newFixture(t, db, keyring)
	redisClient, mr := newRedis(t)
	clk := testClock()
	locker := &Locker{DB: db, Redis: redisClient, Clock: clk, Logger: testLogger()}
	ctx := context.Background()

	if err := locker.Lock(ctx, f.client.ID, f.conversation.ID, time.Hour, "rep"); err != nil {
		t.Fatalf("lock: %v", err)
	}

	locked, err := locker.IsLocked(ctx, f.client.ID, f.conversation.ID)
	if err != nil {
		t.Fatalf("is locked: %v", err)
	}
	if !locked {
		t.Fatal("conversation is not locked")
	}
	if got := loadConversation(t, db, f.client.ID, f.conversation.ID); got.TakeoverUntil == nil {
		t.Fatal("postgres takeover_until is nil")
	}
	if value, err := redisClient.Get(ctx, lockKey(f.conversation.ID)).Result(); err != nil || value != "rep" {
		t.Fatalf("redis lock = %q, %v; want rep", value, err)
	}
	if ttl := mr.TTL(lockKey(f.conversation.ID)); ttl <= 0 {
		t.Fatalf("redis ttl = %s, want positive", ttl)
	}

	if err := locker.Release(ctx, f.client.ID, f.conversation.ID); err != nil {
		t.Fatalf("release: %v", err)
	}
	locked, err = locker.IsLocked(ctx, f.client.ID, f.conversation.ID)
	if err != nil {
		t.Fatalf("is locked after release: %v", err)
	}
	if locked {
		t.Fatal("conversation is still locked")
	}
	if got := loadConversation(t, db, f.client.ID, f.conversation.ID); got.TakeoverUntil != nil {
		t.Fatalf("takeover_until = %v, want nil", got.TakeoverUntil)
	}
}

func TestLockerPostgresLocksWithoutRedis(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	f := newFixture(t, db, keyring)
	clk := testClock()
	locker := &Locker{DB: db, Clock: clk, Logger: testLogger()}
	ctx := context.Background()

	if err := locker.Lock(ctx, f.client.ID, f.conversation.ID, time.Hour, "rep"); err != nil {
		t.Fatalf("lock: %v", err)
	}
	locked, err := locker.IsLocked(ctx, f.client.ID, f.conversation.ID)
	if err != nil {
		t.Fatalf("is locked: %v", err)
	}
	if !locked {
		t.Fatal("postgres lock was lost without redis")
	}

	if err := locker.Release(ctx, f.client.ID, f.conversation.ID); err != nil {
		t.Fatalf("release: %v", err)
	}
	if got := loadConversation(t, db, f.client.ID, f.conversation.ID); got.TakeoverUntil != nil {
		t.Fatal("release did not clear postgres lock")
	}
}

func TestLockerUsesPostgresWhenRedisFails(t *testing.T) {
	db := newTestDB(t)
	keyring := testKeyring(t)
	f := newFixture(t, db, keyring)
	clk := testClock()
	locker := &Locker{DB: db, Clock: clk, Logger: testLogger()}
	ctx := context.Background()

	if err := locker.Lock(ctx, f.client.ID, f.conversation.ID, time.Hour, "rep"); err != nil {
		t.Fatalf("lock: %v", err)
	}

	mr := miniredis.NewMiniRedis()
	if err := mr.StartAddr("127.0.0.1:0"); err != nil {
		t.Fatalf("start miniredis: %v", err)
	}
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { redisClient.Close() })
	mr.Close()
	locker.Redis = redisClient

	locked, err := locker.IsLocked(ctx, f.client.ID, f.conversation.ID)
	if err != nil {
		t.Fatalf("is locked: %v", err)
	}
	if !locked {
		t.Fatal("postgres lock was lost when redis was down")
	}

	if err := store.SetTakeoverUntil(ctx, db.Pool, f.client.ID, f.conversation.ID, nil); err != nil {
		t.Fatalf("clear takeover: %v", err)
	}
	locked, err = locker.IsLocked(ctx, f.client.ID, f.conversation.ID)
	if err != nil {
		t.Fatalf("is locked after clear: %v", err)
	}
	if locked {
		t.Fatal("missing redis key unlocked a conversation postgres says is open")
	}
}

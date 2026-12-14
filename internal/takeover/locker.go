package takeover

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
)

type Locker struct {
	DB     *store.DB
	Redis  *redis.Client
	Clock  clock.Clock
	Logger *slog.Logger
}

func (l *Locker) Lock(ctx context.Context, clientID, conversationID uuid.UUID, ttl time.Duration, reason string) error {
	if l == nil || l.DB == nil || l.DB.Pool == nil {
		return fmt.Errorf("takeover: locker database is not configured")
	}

	until := l.now().Add(ttl)
	if err := store.SetTakeoverUntil(ctx, l.DB.Pool, clientID, conversationID, &until); err != nil {
		return fmt.Errorf("set takeover until: %w", err)
	}

	if l.Redis == nil {
		return nil
	}
	if err := l.Redis.Set(ctx, lockKey(conversationID), reason, ttl).Err(); err != nil {
		l.log().Warn("redis takeover lock failed; postgres remains authoritative",
			slog.String("conversation_id", conversationID.String()),
			slog.String("error", err.Error()))
	}
	return nil
}

func (l *Locker) IsLocked(ctx context.Context, clientID, conversationID uuid.UUID) (bool, error) {
	if l == nil || l.DB == nil || l.DB.Pool == nil {
		return false, fmt.Errorf("takeover: locker database is not configured")
	}

	if l.Redis != nil {
		exists, err := l.Redis.Exists(ctx, lockKey(conversationID)).Result()
		if err != nil {
			l.log().Warn("redis takeover lookup failed; falling back to postgres",
				slog.String("conversation_id", conversationID.String()),
				slog.String("error", err.Error()))
		} else if exists > 0 {
			return true, nil
		}
	}

	var until *time.Time
	err := l.DB.Pool.QueryRow(ctx,
		`SELECT c.takeover_until FROM conversations c
		 JOIN leads l ON l.id = c.lead_id
		 WHERE c.id = $2 AND l.client_id = $1`, clientID, conversationID).Scan(&until)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, store.ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("read takeover until: %w", err)
	}

	return until != nil && until.After(l.now()), nil
}

func (l *Locker) Release(ctx context.Context, clientID, conversationID uuid.UUID) error {
	if l == nil || l.DB == nil || l.DB.Pool == nil {
		return fmt.Errorf("takeover: locker database is not configured")
	}

	if err := store.SetTakeoverUntil(ctx, l.DB.Pool, clientID, conversationID, nil); err != nil {
		return fmt.Errorf("clear takeover until: %w", err)
	}

	if l.Redis == nil {
		return nil
	}
	if err := l.Redis.Del(ctx, lockKey(conversationID)).Err(); err != nil {
		l.log().Warn("redis takeover release failed",
			slog.String("conversation_id", conversationID.String()),
			slog.String("error", err.Error()))
	}
	return nil
}

func (l *Locker) now() time.Time {
	if l.Clock == nil {
		return clock.RealClock{}.Now()
	}
	return l.Clock.Now()
}

func (l *Locker) log() *slog.Logger {
	if l.Logger == nil {
		return slog.Default()
	}
	return l.Logger
}

func lockKey(conversationID uuid.UUID) string {
	return "lock:convo:" + conversationID.String()
}

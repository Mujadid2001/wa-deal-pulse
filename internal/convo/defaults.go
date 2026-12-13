package convo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type PGLocker struct {
	DB *store.DB
}

func (l *PGLocker) IsLocked(ctx context.Context, conversationID uuid.UUID) (bool, error) {
	if l == nil || l.DB == nil {
		return false, fmt.Errorf("convo: locker database is not configured")
	}

	var locked bool
	err := l.DB.Pool.QueryRow(ctx,
		`SELECT COALESCE(takeover_until > now(), false)
		 FROM conversations WHERE id = $1`, conversationID).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, store.ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("check takeover lock: %w", err)
	}
	return locked, nil
}

type NoopLimiter struct{}

func (NoopLimiter) Allow(context.Context, string, int, time.Duration) (bool, error) {
	return true, nil
}

type NoopFollowUps struct{}

func (NoopFollowUps) ScheduleFollowUps(context.Context, pgx.Tx, store.Lead, store.Conversation) error {
	return nil
}

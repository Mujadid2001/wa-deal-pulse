package followup

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	FollowUpFirst = "first"
	FollowUpFinal = "final"

	defaultFirstFollowupHours = 22
	finalFollowupHours        = 72
	maxSentFollowUps          = 2
)

type Locker interface {
	IsLocked(ctx context.Context, clientID, conversationID uuid.UUID) (bool, error)
}

type Scheduler struct {
	DB                 *store.DB
	Locker             Locker
	Enqueuer           jobs.Enqueuer
	FirstFollowupHours int
}

func (s *Scheduler) ScheduleFollowUps(
	ctx context.Context,
	tx pgx.Tx,
	lead store.Lead,
	conv store.Conversation,
) error {
	if err := s.validate(); err != nil {
		return err
	}
	if conv.LastInboundAt == nil || conv.OptedOut || mustSkipStatus(lead.Status) {
		return nil
	}
	locked, err := s.isLocked(ctx, lead.ClientID, conv.ID)
	if err != nil {
		return err
	}
	if locked {
		return nil
	}
	return s.schedule(ctx, tx, lead.ClientID, lead.ID, *conv.LastInboundAt)
}

func (s *Scheduler) validate() error {
	if s == nil || s.DB == nil || s.DB.Pool == nil {
		return fmt.Errorf("followup: scheduler database is not configured")
	}
	if s.Enqueuer == nil {
		return fmt.Errorf("followup: scheduler enqueuer is not configured")
	}
	return nil
}

func (s *Scheduler) isLocked(ctx context.Context, clientID, conversationID uuid.UUID) (bool, error) {
	if s.Locker == nil {
		return false, nil
	}
	locked, err := s.Locker.IsLocked(ctx, clientID, conversationID)
	if err != nil {
		return false, fmt.Errorf("followup: check takeover lock: %w", err)
	}
	return locked, nil
}

func (s *Scheduler) schedule(ctx context.Context, tx pgx.Tx, clientID, leadID uuid.UUID, anchor time.Time) error {
	sent, err := store.CountSentFollowUps(ctx, tx, clientID, leadID)
	if err != nil {
		return fmt.Errorf("followup: count sent follow-ups: %w", err)
	}
	if sent >= maxSentFollowUps {
		return nil
	}

	existing, err := store.GetFollowUpByLeadKindAnchor(ctx, tx, clientID, leadID, FollowUpFirst, anchor)
	if err == nil && existing != nil {
		return nil
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("followup: check existing follow-up: %w", err)
	}

	hours := s.FirstFollowupHours
	if hours <= 0 {
		hours = defaultFirstFollowupHours
	}
	items := []struct {
		kind string
		at   time.Time
	}{
		{kind: FollowUpFirst, at: anchor.Add(time.Duration(hours) * time.Hour)},
		{kind: FollowUpFinal, at: anchor.Add(finalFollowupHours * time.Hour)},
	}
	for _, item := range items {
		if err := s.insertAndEnqueue(ctx, tx, clientID, leadID, anchor, item.kind, item.at); err != nil {
			return err
		}
	}
	return nil
}

func (s *Scheduler) insertAndEnqueue(
	ctx context.Context,
	tx pgx.Tx,
	clientID, leadID uuid.UUID,
	anchor time.Time,
	kind string,
	at time.Time,
) error {
	row := &store.FollowUp{LeadID: leadID, Kind: kind, Anchor: anchor, ScheduledAt: at}
	if err := store.InsertFollowUp(ctx, tx, clientID, row); err != nil {
		return fmt.Errorf("followup: insert %s follow-up: %w", kind, err)
	}
	if err := s.Enqueuer.EnqueueTx(ctx, tx, jobs.FollowUp{
		ClientID:     clientID,
		LeadID:       leadID,
		FollowUpKind: kind,
		Anchor:       anchor,
		ScheduledAt:  at,
	}); err != nil {
		return fmt.Errorf("followup: enqueue %s follow-up: %w", kind, err)
	}
	return nil
}

func mustSkipStatus(status string) bool {
	switch status {
	case store.LeadOptedOut, store.LeadHumanActive, store.LeadBooked:
		return true
	default:
		return false
	}
}

package takeover

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const DefaultTakeoverHours = 24

type Controller struct {
	DB            *store.DB
	Locker        *Locker
	TakeoverHours int
}

func (c *Controller) TTL() time.Duration {
	hours := c.TakeoverHours
	if hours <= 0 {
		hours = DefaultTakeoverHours
	}
	return time.Duration(hours) * time.Hour
}

func (c *Controller) Pause(ctx context.Context, clientID uuid.UUID, lead *store.Lead, conversationID uuid.UUID, reason string) error {
	if c == nil || c.DB == nil || c.DB.Pool == nil {
		return fmt.Errorf("takeover: controller database is not configured")
	}
	if err := c.locker().Lock(ctx, clientID, conversationID, c.TTL(), reason); err != nil {
		return fmt.Errorf("lock conversation: %w", err)
	}
	if strings.EqualFold(strings.TrimSpace(lead.Status), store.LeadHumanActive) {
		return nil
	}

	return c.DB.WithTx(ctx, func(tx pgx.Tx) error {
		if err := store.InsertAuditEvent(ctx, tx, clientID, "takeover_set", takeoverPayload(*lead, conversationID)); err != nil {
			return fmt.Errorf("audit takeover: %w", err)
		}
		if err := store.SetLeadStatus(ctx, tx, clientID, lead.ID, store.LeadHumanActive); err != nil {
			return fmt.Errorf("set lead human active: %w", err)
		}
		if err := store.SkipPendingFollowUps(ctx, tx, clientID, lead.ID, "human_takeover"); err != nil {
			return fmt.Errorf("skip follow ups: %w", err)
		}
		return nil
	})
}

func (c *Controller) Resume(ctx context.Context, clientID uuid.UUID, lead *store.Lead, conversationID uuid.UUID) error {
	if c == nil || c.DB == nil || c.DB.Pool == nil {
		return fmt.Errorf("takeover: controller database is not configured")
	}
	if err := c.locker().Release(ctx, clientID, conversationID); err != nil {
		return fmt.Errorf("release conversation: %w", err)
	}

	current, err := store.GetLead(ctx, c.DB.Pool, clientID, lead.ID)
	if err != nil {
		return fmt.Errorf("reload lead: %w", err)
	}
	if current.Status == store.LeadOptedOut {
		return nil
	}

	status, err := previousStatus(ctx, c.DB.Pool, clientID, conversationID)
	if err != nil {
		return err
	}
	if err := store.SetLeadStatus(ctx, c.DB.Pool, clientID, lead.ID, status); err != nil {
		return fmt.Errorf("restore lead status: %w", err)
	}
	return nil
}

func (c *Controller) locker() *Locker {
	if c.Locker != nil {
		return c.Locker
	}
	return &Locker{DB: c.DB}
}

package followup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/llm"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/Mujadid2001/wa-deal-pulse/internal/wa"
	"github.com/google/uuid"
)

const (
	defaultTemplateName = "followup_nudge"
	templateLanguage    = "en"
	leadRepliedReason   = "lead_replied"
	lockReleaseTimeout  = 5 * time.Second
)

type Worker struct {
	DB                 *store.DB
	Keyring            *crypto.Keyring
	Sender             wa.Sender
	Provider           llm.Provider
	Locker             Locker
	Enqueuer           jobs.Enqueuer
	Clock              clock.Clock
	Model              string
	WATemplateFollowup string
}

type workerState struct {
	row    *store.FollowUp
	lead   *store.Lead
	conv   store.Conversation
	client *store.Client
	number *store.Number
	loc    *time.Location
	hours  BusinessHours
}

func (w *Worker) Run(ctx context.Context, job jobs.FollowUp, _ jobs.Meta) error {
	if w == nil || w.DB == nil || w.DB.Pool == nil {
		return fmt.Errorf("followup: worker database is not configured")
	}
	release, err := w.lockLead(ctx, job.LeadID)
	if err != nil {
		return err
	}
	defer release()

	state, err := w.loadState(ctx, job)
	if err != nil || state == nil {
		return err
	}
	if state.row.Status != "scheduled" {
		return nil
	}

	reason, err := w.skipReason(ctx, state, job)
	if err != nil {
		return err
	}
	if reason != "" {
		return store.SkipFollowUp(ctx, w.DB.Pool, state.lead.ClientID, state.row.ID, reason)
	}

	now := w.now()
	next := NextAllowedTime(now, state.loc, state.hours)
	if next.After(now) {
		return jobs.Snooze(next.Sub(now))
	}

	return w.send(ctx, state, job, now)
}

func (w *Worker) lockLead(ctx context.Context, leadID uuid.UUID) (func(), error) {
	conn, err := w.DB.Pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("followup: acquire lead lock connection: %w", err)
	}

	key := "followup:" + leadID.String()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(hashtext($1))`, key); err != nil {
		conn.Release()
		return nil, fmt.Errorf("followup: acquire lead lock: %w", err)
	}

	return func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), lockReleaseTimeout)
		defer cancel()
		if _, err := conn.Exec(unlockCtx, `SELECT pg_advisory_unlock(hashtext($1))`, key); err != nil {
			slog.Default().Warn("release follow-up lock failed", slog.String("error", err.Error()))
		}
		conn.Release()
	}, nil
}

func (w *Worker) loadState(ctx context.Context, job jobs.FollowUp) (*workerState, error) {
	if w == nil || w.DB == nil || w.DB.Pool == nil {
		return nil, fmt.Errorf("followup: worker database is not configured")
	}

	row, err := store.GetFollowUpByLeadKindAnchor(ctx, w.DB.Pool, job.ClientID, job.LeadID, job.FollowUpKind, job.Anchor)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("followup: load row: %w", err)
	}

	lead, err := store.GetLead(ctx, w.DB.Pool, job.ClientID, job.LeadID)
	if err != nil {
		return nil, fmt.Errorf("followup: load lead: %w", err)
	}
	conv, err := store.GetOrCreateConversation(ctx, w.DB.Pool, lead.ClientID, lead.ID)
	if err != nil {
		return nil, fmt.Errorf("followup: load conversation: %w", err)
	}
	client, err := store.GetClient(ctx, w.DB.Pool, lead.ClientID)
	if err != nil {
		return nil, fmt.Errorf("followup: load client: %w", err)
	}
	number, err := store.GetNumber(ctx, w.DB.Pool, lead.ClientID, lead.NumberID)
	if err != nil {
		return nil, fmt.Errorf("followup: load number: %w", err)
	}
	loc, err := time.LoadLocation(client.Timezone)
	if err != nil {
		return nil, fmt.Errorf("followup: load timezone: %w", err)
	}
	hours, err := parseBusinessHours(client.BusinessHours)
	if err != nil {
		return nil, err
	}

	return &workerState{
		row: row, lead: lead, conv: conv, client: client,
		number: number, loc: loc, hours: hours,
	}, nil
}

func (w *Worker) skipReason(ctx context.Context, state *workerState, job jobs.FollowUp) (string, error) {
	if state.conv.LastInboundAt != nil && state.conv.LastInboundAt.After(job.Anchor) {
		return leadRepliedReason, nil
	}
	if state.conv.OptedOut || state.lead.Status == store.LeadOptedOut {
		return "opted_out", nil
	}

	if w.Locker != nil {
		locked, err := w.Locker.IsLocked(ctx, state.lead.ClientID, state.conv.ID)
		if err != nil {
			return "", fmt.Errorf("followup: check takeover lock: %w", err)
		}
		if locked {
			return "locked", nil
		}
	}

	switch state.lead.Status {
	case store.LeadBooked, store.LeadHumanActive, store.LeadNeedsReview:
		return state.lead.Status, nil
	}
	if state.number.KillSwitch {
		return "kill_switch", nil
	}
	if job.FollowUpKind == FollowUpFirst && state.lead.Status != store.LeadQualified {
		return "not_qualified", nil
	}

	sent, err := store.CountSentFollowUps(ctx, w.DB.Pool, state.lead.ClientID, state.lead.ID)
	if err != nil {
		return "", fmt.Errorf("followup: count sent follow-ups: %w", err)
	}
	if sent >= maxSentFollowUps {
		return "max_follow_ups", nil
	}
	return "", nil
}

func (w *Worker) send(ctx context.Context, state *workerState, job jobs.FollowUp, now time.Time) error {
	if w.Sender == nil {
		return fmt.Errorf("followup: sender is not configured")
	}
	if job.FollowUpKind != FollowUpFirst && job.FollowUpKind != FollowUpFinal {
		return fmt.Errorf("followup: unknown kind %q", job.FollowUpKind)
	}

	token, err := store.GetSecret(ctx, w.DB.Pool, w.Keyring, state.lead.ClientID, store.SecretWAToken)
	if err != nil {
		return fmt.Errorf("followup: get whatsapp token: %w", err)
	}

	messageID, body, msgType, locked, err := w.deliver(ctx, state, now, token)
	if err != nil {
		return err
	}
	if locked {
		return store.SkipFollowUp(ctx, w.DB.Pool, state.lead.ClientID, state.row.ID, "locked")
	}

	return w.recordSent(ctx, state, job, now, messageID, body, msgType)
}

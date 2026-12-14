package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const followUpColumns = `id, lead_id, kind, anchor, scheduled_at, status, skip_reason, sent_at, created_at`

func scanFollowUp(row pgx.Row, f *FollowUp) error {
	return row.Scan(
		&f.ID,
		&f.LeadID,
		&f.Kind,
		&f.Anchor,
		&f.ScheduledAt,
		&f.Status,
		&f.SkipReason,
		&f.SentAt,
		&f.CreatedAt,
	)
}

func InsertFollowUp(ctx context.Context, q Querier, clientID uuid.UUID, f *FollowUp) error {
	if f.Status == "" {
		f.Status = "scheduled"
	}

	err := q.QueryRow(ctx,
		`INSERT INTO follow_ups (lead_id, kind, anchor, scheduled_at, status, skip_reason, sent_at)
		 SELECT id, $3, $4, $5, $6, $7, $8
		 FROM leads WHERE id = $2 AND client_id = $1
		 RETURNING id, created_at`,
		clientID, f.LeadID, f.Kind, f.Anchor, f.ScheduledAt, f.Status, f.SkipReason, f.SentAt,
	).Scan(&f.ID, &f.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("insert follow up: %w", err)
	}

	return nil
}

func ListPendingFollowUps(ctx context.Context, q Querier, clientID, leadID uuid.UUID) ([]FollowUp, error) {
	return listFollowUps(ctx, q,
		`SELECT `+followUpColumns+` FROM follow_ups
		 WHERE lead_id = $2 AND status = 'scheduled'
		   AND EXISTS (
			SELECT 1 FROM leads l
			WHERE l.id = follow_ups.lead_id AND l.client_id = $1
		   )
		 ORDER BY scheduled_at, id`, clientID, leadID)
}

func MarkFollowUpSent(ctx context.Context, q Querier, clientID, id uuid.UUID) error {
	tag, err := q.Exec(ctx,
		`UPDATE follow_ups SET status = 'sent', sent_at = now()
		 WHERE id = $2
		   AND EXISTS (
			SELECT 1 FROM leads l
			WHERE l.id = follow_ups.lead_id AND l.client_id = $1
		   )`, clientID, id)
	if err != nil {
		return fmt.Errorf("mark follow up sent: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func SkipFollowUp(ctx context.Context, q Querier, clientID, id uuid.UUID, reason string) error {
	tag, err := q.Exec(ctx,
		`UPDATE follow_ups SET status = 'skipped', skip_reason = $3
		 WHERE id = $2
		   AND EXISTS (
			SELECT 1 FROM leads l
			WHERE l.id = follow_ups.lead_id AND l.client_id = $1
		   )`, clientID, id, reason)
	if err != nil {
		return fmt.Errorf("skip follow up: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func SkipPendingFollowUps(ctx context.Context, q Querier, clientID, leadID uuid.UUID, reason string) error {
	_, err := q.Exec(ctx,
		`UPDATE follow_ups SET status = 'skipped', skip_reason = $3
		 WHERE lead_id = $2 AND status = 'scheduled'
		   AND EXISTS (
			SELECT 1 FROM leads l
			WHERE l.id = follow_ups.lead_id AND l.client_id = $1
		   )`, clientID, leadID, reason)
	if err != nil {
		return fmt.Errorf("skip pending follow ups: %w", err)
	}
	return nil
}

func CountSentFollowUps(ctx context.Context, q Querier, clientID, leadID uuid.UUID) (int, error) {
	var count int
	err := q.QueryRow(ctx,
		`SELECT count(*) FROM follow_ups
		 WHERE lead_id = $2 AND status = 'sent'
		   AND EXISTS (
			SELECT 1 FROM leads l
			WHERE l.id = follow_ups.lead_id AND l.client_id = $1
		   )`, clientID, leadID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count sent follow ups: %w", err)
	}
	return count, nil
}

func GetFollowUpByLeadKindAnchor(ctx context.Context, q Querier, clientID, leadID uuid.UUID, kind string, anchor time.Time) (*FollowUp, error) {
	var f FollowUp
	if err := scanFollowUp(q.QueryRow(ctx,
		`SELECT `+followUpColumns+` FROM follow_ups
		 WHERE lead_id = $2 AND kind = $3 AND anchor = $4
		   AND EXISTS (
			SELECT 1 FROM leads l
			WHERE l.id = follow_ups.lead_id AND l.client_id = $1
		   )
		 ORDER BY created_at DESC, id DESC
		 LIMIT 1`, clientID, leadID, kind, anchor), &f); err != nil {
		return nil, mapNoRows(err)
	}
	return &f, nil
}

func listFollowUps(
	ctx context.Context,
	q Querier,
	sql string,
	clientID, leadID uuid.UUID,
) ([]FollowUp, error) {
	rows, err := q.Query(ctx, sql, clientID, leadID)
	if err != nil {
		return nil, fmt.Errorf("list follow ups: %w", err)
	}
	defer rows.Close()

	followUps := make([]FollowUp, 0)
	for rows.Next() {
		var f FollowUp
		if err := scanFollowUp(rows, &f); err != nil {
			return nil, fmt.Errorf("scan follow up: %w", err)
		}
		followUps = append(followUps, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list follow ups: %w", err)
	}

	return followUps, nil
}

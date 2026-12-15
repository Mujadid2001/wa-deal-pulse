package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type LeadStatusCounts struct {
	Hot         int
	Qualified   int
	Booked      int
	HumanActive int
	NeedsReview int
	Cold        int
}

type FailedSync struct {
	ID        uuid.UUID
	LeadID    uuid.UUID
	LeadName  *string
	LeadPhone string
	Target    string
	Status    string
	Attempts  int
	Error     *string
	CreatedAt time.Time
}

type SyncLog struct {
	ID        uuid.UUID
	LeadID    uuid.UUID
	Target    string
	Status    string
	Attempts  int
	Error     *string
	CreatedAt time.Time
}

func GetLeadClientID(ctx context.Context, q Querier, leadID uuid.UUID) (uuid.UUID, error) {
	var clientID uuid.UUID
	if err := q.QueryRow(ctx, `SELECT client_id FROM leads WHERE id = $1`, leadID).Scan(&clientID); err != nil {
		return uuid.Nil, mapNoRows(err)
	}
	return clientID, nil
}

func GetLeadStatusCounts(ctx context.Context, q Querier, clientID uuid.UUID) (LeadStatusCounts, error) {
	var counts LeadStatusCounts
	err := q.QueryRow(ctx,
		`SELECT
			count(*) FILTER (WHERE score = 'hot'),
			count(*) FILTER (WHERE status = 'qualified'),
			count(*) FILTER (WHERE status = 'booked'),
			count(*) FILTER (WHERE status = 'human_active'),
			count(*) FILTER (WHERE status = 'needs_review'),
			count(*) FILTER (WHERE status = 'cold')
		 FROM leads WHERE client_id = $1`, clientID,
	).Scan(&counts.Hot, &counts.Qualified, &counts.Booked,
		&counts.HumanActive, &counts.NeedsReview, &counts.Cold)
	if err != nil {
		return LeadStatusCounts{}, fmt.Errorf("get lead status counts: %w", err)
	}
	return counts, nil
}

func CountOutboundMessagesBetween(ctx context.Context, q Querier, clientID uuid.UUID, from, to time.Time) (int, error) {
	var count int
	err := q.QueryRow(ctx,
		`SELECT count(*) FROM messages m
		 JOIN conversations c ON c.id = m.conversation_id
		 JOIN leads l ON l.id = c.lead_id
		 WHERE l.client_id = $1 AND m.direction = 'out'
		   AND m.created_at >= $2 AND m.created_at < $3`,
		clientID, from, to).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count outbound messages: %w", err)
	}
	return count, nil
}

func CountFailedSyncs(ctx context.Context, q Querier, clientID uuid.UUID) (int, error) {
	var count int
	err := q.QueryRow(ctx,
		`SELECT count(*) FROM sync_logs s
		 JOIN leads l ON l.id = s.lead_id
		 WHERE l.client_id = $1 AND s.status = 'failed'`, clientID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count failed syncs: %w", err)
	}
	return count, nil
}

func ListFailedSyncs(ctx context.Context, q Querier, clientID uuid.UUID) ([]FailedSync, error) {
	rows, err := q.Query(ctx,
		`SELECT s.id, s.lead_id, l.name, l.phone, s.target, s.status, s.attempts, s.error, s.created_at
		 FROM sync_logs s
		 JOIN leads l ON l.id = s.lead_id
		 WHERE l.client_id = $1 AND s.status = 'failed'
		 ORDER BY s.created_at DESC, s.id DESC`, clientID)
	if err != nil {
		return nil, fmt.Errorf("list failed syncs: %w", err)
	}
	defer rows.Close()

	syncs := make([]FailedSync, 0)
	for rows.Next() {
		var entry FailedSync
		if err := rows.Scan(&entry.ID, &entry.LeadID, &entry.LeadName, &entry.LeadPhone,
			&entry.Target, &entry.Status, &entry.Attempts, &entry.Error, &entry.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan failed sync: %w", err)
		}
		syncs = append(syncs, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list failed syncs: %w", err)
	}
	return syncs, nil
}

func GetSyncLog(ctx context.Context, q Querier, clientID, id uuid.UUID) (*SyncLog, error) {
	var entry SyncLog
	err := q.QueryRow(ctx,
		`SELECT s.id, s.lead_id, s.target, s.status, s.attempts, s.error, s.created_at
		 FROM sync_logs s
		 JOIN leads l ON l.id = s.lead_id
		 WHERE s.id = $2 AND l.client_id = $1`, clientID, id,
	).Scan(&entry.ID, &entry.LeadID, &entry.Target, &entry.Status,
		&entry.Attempts, &entry.Error, &entry.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get sync log: %w", err)
	}
	return &entry, nil
}

func GetSyncLogClientID(ctx context.Context, q Querier, id uuid.UUID) (uuid.UUID, error) {
	var clientID uuid.UUID
	err := q.QueryRow(ctx,
		`SELECT l.client_id FROM sync_logs s JOIN leads l ON l.id = s.lead_id WHERE s.id = $1`, id,
	).Scan(&clientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("get sync log client: %w", err)
	}
	return clientID, nil
}

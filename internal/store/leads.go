package store

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	LeadNew          = "new"
	LeadQualifying   = "qualifying"
	LeadQualified    = "qualified"
	LeadBooked       = "booked"
	LeadHumanActive  = "human_active"
	LeadFollowUpSent = "follow_up_sent"
	LeadCold         = "cold"
	LeadOptedOut     = "opted_out"
	LeadNeedsReview  = "needs_review"

	leadColumns = `id, client_id, number_id, phone, name, service_needed, budget, urgency, status, score, sheet_row, last_inbound_at, updated_at, created_at`
)

type LeadUpdate struct {
	Name          *string
	ServiceNeeded *string
	Budget        *string
	Urgency       *string
	Status        string
	Score         string
}

func scanLead(row pgx.Row, l *Lead) error {
	return row.Scan(
		&l.ID,
		&l.ClientID,
		&l.NumberID,
		&l.Phone,
		&l.Name,
		&l.ServiceNeeded,
		&l.Budget,
		&l.Urgency,
		&l.Status,
		&l.Score,
		&l.SheetRow,
		&l.LastInboundAt,
		&l.UpdatedAt,
		&l.CreatedAt,
	)
}

func UpsertLeadByPhone(ctx context.Context, q Querier, clientID, numberID uuid.UUID, phone, profileName string) (Lead, bool, error) {
	var l Lead
	var inserted bool

	err := q.QueryRow(ctx,
		`INSERT INTO leads (client_id, number_id, phone, name)
		 VALUES ($1, $2, $3, NULLIF($4, ''))
		 ON CONFLICT (client_id, phone) DO UPDATE SET
			updated_at = now(),
			name = COALESCE(leads.name, EXCLUDED.name)
		 RETURNING `+leadColumns+`, (xmax = 0)`,
		clientID, numberID, phone, profileName,
	).Scan(
		&l.ID,
		&l.ClientID,
		&l.NumberID,
		&l.Phone,
		&l.Name,
		&l.ServiceNeeded,
		&l.Budget,
		&l.Urgency,
		&l.Status,
		&l.Score,
		&l.SheetRow,
		&l.LastInboundAt,
		&l.UpdatedAt,
		&l.CreatedAt,
		&inserted,
	)
	if err != nil {
		return Lead{}, false, fmt.Errorf("upsert lead by phone: %w", err)
	}

	return l, inserted, nil
}

func GetLead(ctx context.Context, q Querier, clientID, leadID uuid.UUID) (*Lead, error) {
	var l Lead
	if err := scanLead(q.QueryRow(ctx,
		`SELECT `+leadColumns+` FROM leads WHERE id = $2 AND client_id = $1`, clientID, leadID), &l); err != nil {
		return nil, mapNoRows(err)
	}
	return &l, nil
}

func GetLeadByPhone(ctx context.Context, q Querier, clientID uuid.UUID, phone string) (*Lead, error) {
	var l Lead
	if err := scanLead(q.QueryRow(ctx,
		`SELECT `+leadColumns+` FROM leads WHERE client_id = $1 AND phone = $2`, clientID, phone), &l); err != nil {
		return nil, mapNoRows(err)
	}
	return &l, nil
}

func GetLeadByID(ctx context.Context, q Querier, leadID uuid.UUID) (*Lead, error) {
	var l Lead
	if err := scanLead(q.QueryRow(ctx,
		`SELECT `+leadColumns+` FROM leads WHERE id = $1`, leadID), &l); err != nil {
		return nil, mapNoRows(err)
	}
	return &l, nil
}

func UpdateLeadExtraction(ctx context.Context, q Querier, clientID, leadID uuid.UUID, update LeadUpdate) error {
	tag, err := q.Exec(ctx,
		`UPDATE leads SET
			name = COALESCE($3, name),
			service_needed = COALESCE($4, service_needed),
			budget = COALESCE($5, budget),
			urgency = COALESCE($6, urgency),
			status = COALESCE(NULLIF($7, ''), status),
			score = COALESCE(NULLIF($8, ''), score),
			updated_at = now()
		 WHERE id = $2 AND client_id = $1`,
		clientID, leadID, update.Name, update.ServiceNeeded, update.Budget, update.Urgency,
		update.Status, update.Score,
	)
	if err != nil {
		return fmt.Errorf("update lead extraction: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func SetLeadStatus(ctx context.Context, q Querier, clientID, leadID uuid.UUID, status string) error {
	tag, err := q.Exec(ctx,
		`UPDATE leads SET status = $3, updated_at = now() WHERE id = $2 AND client_id = $1`,
		clientID, leadID, status)
	if err != nil {
		return fmt.Errorf("set lead status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func SetSheetRow(ctx context.Context, q Querier, clientID, leadID uuid.UUID, row int) error {
	tag, err := q.Exec(ctx,
		`UPDATE leads SET sheet_row = $3, updated_at = now() WHERE id = $2 AND client_id = $1`,
		clientID, leadID, row)
	if err != nil {
		return fmt.Errorf("set sheet row: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func ListLeads(ctx context.Context, q Querier, clientID uuid.UUID, status string, limit, offset int) ([]Lead, error) {
	rows, err := q.Query(ctx,
		`SELECT `+leadColumns+` FROM leads
		 WHERE client_id = $1 AND ($2 = '' OR status = $2)
		 ORDER BY created_at, id
		 LIMIT $3 OFFSET $4`,
		clientID, status, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list leads: %w", err)
	}
	defer rows.Close()

	leads := make([]Lead, 0)
	for rows.Next() {
		var l Lead
		if err := scanLead(rows, &l); err != nil {
			return nil, fmt.Errorf("scan lead: %w", err)
		}
		leads = append(leads, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list leads: %w", err)
	}

	return leads, nil
}

func CountLeadsByStatus(ctx context.Context, q Querier, clientID uuid.UUID) (map[string]int, error) {
	rows, err := q.Query(ctx,
		`SELECT status, count(*) FROM leads WHERE client_id = $1 GROUP BY status`, clientID)
	if err != nil {
		return nil, fmt.Errorf("count leads by status: %w", err)
	}
	defer rows.Close()

	counts := make(map[string]int)
	for rows.Next() {
		var status string
		var count int64
		if err := rows.Scan(&status, &count); err != nil {
			return nil, fmt.Errorf("scan lead count: %w", err)
		}
		counts[status] = int(count)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("count leads by status: %w", err)
	}

	return counts, nil
}

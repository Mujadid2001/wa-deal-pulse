package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	clientColumns         = `id, name, plan, timezone, business_hours, brief_time, sheet_id, sheet_tab, crm_webhook_url, crm_webhook_secret, status, last_brief_on, created_at`
	defaultBusinessHours  = `{"start":"09:00","end":"18:00","days":[1,2,3,4,5,6]}`
	defaultClientPlan     = "starter"
	defaultClientTimezone = "UTC"
	defaultBriefTime      = "20:00"
	defaultSheetTab       = "Leads"
	defaultClientStatus   = "active"
)

func scanClient(row pgx.Row, c *Client) error {
	return row.Scan(
		&c.ID,
		&c.Name,
		&c.Plan,
		&c.Timezone,
		&c.BusinessHours,
		&c.BriefTime,
		&c.SheetID,
		&c.SheetTab,
		&c.CRMWebhookURL,
		&c.CRMWebhookSecret,
		&c.Status,
		&c.LastBriefOn,
		&c.CreatedAt,
	)
}

func applyClientDefaults(c *Client) {
	if c.Plan == "" {
		c.Plan = defaultClientPlan
	}
	if c.Timezone == "" {
		c.Timezone = defaultClientTimezone
	}
	if len(c.BusinessHours) == 0 {
		c.BusinessHours = json.RawMessage(defaultBusinessHours)
	}
	if c.BriefTime == "" {
		c.BriefTime = defaultBriefTime
	}
	if c.SheetTab == "" {
		c.SheetTab = defaultSheetTab
	}
	if c.Status == "" {
		c.Status = defaultClientStatus
	}
}

func CreateClient(ctx context.Context, q Querier, c *Client) error {
	applyClientDefaults(c)

	err := q.QueryRow(ctx,
		`INSERT INTO clients
			(name, plan, timezone, business_hours, brief_time, sheet_id, sheet_tab, crm_webhook_url, crm_webhook_secret, status)
		 VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7, $8, $9, $10)
		 RETURNING id, created_at`,
		c.Name, c.Plan, c.Timezone, string(c.BusinessHours), c.BriefTime,
		c.SheetID, c.SheetTab, c.CRMWebhookURL, c.CRMWebhookSecret, c.Status,
	).Scan(&c.ID, &c.CreatedAt)
	if err != nil {
		return fmt.Errorf("create client: %w", err)
	}

	return nil
}

func GetClient(ctx context.Context, q Querier, id uuid.UUID) (*Client, error) {
	var c Client
	if err := scanClient(q.QueryRow(ctx,
		`SELECT `+clientColumns+` FROM clients WHERE id = $1`, id), &c); err != nil {
		return nil, mapNoRows(err)
	}
	return &c, nil
}

func ListClientSummaries(ctx context.Context, q Querier) ([]ClientSummary, error) {
	rows, err := q.Query(ctx,
		`SELECT `+clientColumns+`,
			(SELECT count(*) FROM whatsapp_numbers n WHERE n.client_id = clients.id),
			(SELECT count(*) FROM leads l WHERE l.client_id = clients.id)
		 FROM clients
		 ORDER BY created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("list client summaries: %w", err)
	}
	defer rows.Close()

	summaries := make([]ClientSummary, 0)
	for rows.Next() {
		var summary ClientSummary
		if err := rows.Scan(
			&summary.ID,
			&summary.Name,
			&summary.Plan,
			&summary.Timezone,
			&summary.BusinessHours,
			&summary.BriefTime,
			&summary.SheetID,
			&summary.SheetTab,
			&summary.CRMWebhookURL,
			&summary.CRMWebhookSecret,
			&summary.Status,
			&summary.LastBriefOn,
			&summary.CreatedAt,
			&summary.NumberCount,
			&summary.LeadCount,
		); err != nil {
			return nil, fmt.Errorf("scan client summary: %w", err)
		}
		summaries = append(summaries, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list client summaries: %w", err)
	}

	return summaries, nil
}

func ListClients(ctx context.Context, q Querier) ([]Client, error) {
	rows, err := q.Query(ctx, `SELECT `+clientColumns+` FROM clients ORDER BY created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("list clients: %w", err)
	}
	defer rows.Close()

	clients := make([]Client, 0)
	for rows.Next() {
		var c Client
		if err := scanClient(rows, &c); err != nil {
			return nil, fmt.Errorf("scan client: %w", err)
		}
		clients = append(clients, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list clients: %w", err)
	}

	return clients, nil
}

func UpdateClient(ctx context.Context, q Querier, c *Client) error {
	tag, err := q.Exec(ctx,
		`UPDATE clients SET
			name = $2, plan = $3, timezone = $4, business_hours = $5::jsonb,
			brief_time = $6, sheet_id = $7, sheet_tab = $8,
			crm_webhook_url = $9, crm_webhook_secret = $10, status = $11
		 WHERE id = $1`,
		c.ID, c.Name, c.Plan, c.Timezone, string(c.BusinessHours), c.BriefTime,
		c.SheetID, c.SheetTab, c.CRMWebhookURL, c.CRMWebhookSecret, c.Status,
	)
	if err != nil {
		return fmt.Errorf("update client: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

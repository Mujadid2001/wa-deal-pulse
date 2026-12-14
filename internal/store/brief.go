package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type BriefHotLead struct {
	Name    string
	Service string
	Budget  string
}

type BriefStats struct {
	New       int
	Hot       int
	Qualified int
	Booked    int
	Silent    int
	TopHot    []BriefHotLead
}

func ListActiveClients(ctx context.Context, q Querier) ([]Client, error) {
	rows, err := q.Query(ctx,
		`SELECT `+clientColumns+` FROM clients WHERE status = 'active' ORDER BY created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("list active clients: %w", err)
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
		return nil, fmt.Errorf("list active clients: %w", err)
	}
	return clients, nil
}

// ClaimBriefDay records day as the client's last brief date, returning true
// only when the caller won the claim. This keeps the brief to once per day.
func ClaimBriefDay(ctx context.Context, q Querier, clientID uuid.UUID, day string) (bool, error) {
	tag, err := q.Exec(ctx,
		`UPDATE clients SET last_brief_on = $2::date
		 WHERE id = $1 AND status = 'active'
		   AND (last_brief_on IS NULL OR last_brief_on < $2::date)`,
		clientID, day)
	if err != nil {
		return false, fmt.Errorf("claim brief day: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func GetBriefStats(ctx context.Context, q Querier, clientID uuid.UUID, since time.Time) (BriefStats, error) {
	var stats BriefStats

	err := q.QueryRow(ctx,
		`SELECT
			count(*) FILTER (WHERE created_at >= $2),
			count(*) FILTER (WHERE score = 'hot' AND updated_at >= $2),
			count(*) FILTER (WHERE status = 'qualified' AND updated_at >= $2),
			count(*) FILTER (WHERE status = 'booked' AND updated_at >= $2)
		 FROM leads WHERE client_id = $1`,
		clientID, since,
	).Scan(&stats.New, &stats.Hot, &stats.Qualified, &stats.Booked)
	if err != nil {
		return BriefStats{}, fmt.Errorf("brief stats counts: %w", err)
	}

	err = q.QueryRow(ctx,
		`SELECT count(*)
		 FROM leads l
		 LEFT JOIN conversations c ON c.lead_id = l.id
		 WHERE l.client_id = $1
		   AND l.status IN ('qualified', 'follow_up_sent')
		   AND COALESCE(c.last_inbound_at, l.created_at) < $2`,
		clientID, since,
	).Scan(&stats.Silent)
	if err != nil {
		return BriefStats{}, fmt.Errorf("brief stats silent: %w", err)
	}

	rows, err := q.Query(ctx,
		`SELECT name, phone, service_needed, budget
		 FROM leads
		 WHERE client_id = $1 AND score = 'hot' AND updated_at >= $2
		 ORDER BY updated_at DESC, created_at DESC, id
		 LIMIT 5`,
		clientID, since)
	if err != nil {
		return BriefStats{}, fmt.Errorf("brief stats top hot: %w", err)
	}
	defer rows.Close()

	stats.TopHot = make([]BriefHotLead, 0)
	for rows.Next() {
		var name, service, budget *string
		var phone string
		if err := rows.Scan(&name, &phone, &service, &budget); err != nil {
			return BriefStats{}, fmt.Errorf("scan top hot lead: %w", err)
		}
		displayName := briefStringOrEmpty(name)
		if displayName == "" {
			displayName = lastFourDigits(phone)
		}
		stats.TopHot = append(stats.TopHot, BriefHotLead{
			Name:    displayName,
			Service: briefStringOrEmpty(service),
			Budget:  briefStringOrEmpty(budget),
		})
	}
	if err := rows.Err(); err != nil {
		return BriefStats{}, fmt.Errorf("brief stats top hot: %w", err)
	}

	return stats, nil
}

func briefStringOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func lastFourDigits(phone string) string {
	digits := make([]byte, 0, len(phone))
	for i := 0; i < len(phone); i++ {
		if phone[i] >= '0' && phone[i] <= '9' {
			digits = append(digits, phone[i])
		}
	}
	if len(digits) > 4 {
		digits = digits[len(digits)-4:]
	}
	return string(digits)
}

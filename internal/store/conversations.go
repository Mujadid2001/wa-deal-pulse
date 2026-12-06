package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const conversationColumns = `id, lead_id, takeover_until, opted_out, last_inbound_at, last_outbound_at, window_expires_at, created_at`

func scanConversation(row pgx.Row, c *Conversation) error {
	return row.Scan(
		&c.ID,
		&c.LeadID,
		&c.TakeoverUntil,
		&c.OptedOut,
		&c.LastInboundAt,
		&c.LastOutboundAt,
		&c.WindowExpiresAt,
		&c.CreatedAt,
	)
}

func GetOrCreateConversation(ctx context.Context, q Querier, leadID uuid.UUID) (Conversation, error) {
	var c Conversation
	if err := scanConversation(q.QueryRow(ctx,
		`INSERT INTO conversations (lead_id) VALUES ($1)
		 ON CONFLICT (lead_id) DO UPDATE SET lead_id = EXCLUDED.lead_id
		 RETURNING `+conversationColumns, leadID), &c); err != nil {
		return Conversation{}, fmt.Errorf("get or create conversation: %w", err)
	}
	return c, nil
}

func GetConversation(ctx context.Context, q Querier, id uuid.UUID) (*Conversation, error) {
	var c Conversation
	if err := scanConversation(q.QueryRow(ctx,
		`SELECT `+conversationColumns+` FROM conversations WHERE id = $1`, id), &c); err != nil {
		return nil, mapNoRows(err)
	}
	return &c, nil
}

func UpdateConversationInbound(ctx context.Context, q Querier, id uuid.UUID, at time.Time) error {
	tag, err := q.Exec(ctx,
		`UPDATE conversations SET
			last_inbound_at = $2::timestamptz,
			window_expires_at = $2::timestamptz + interval '24 hours'
		 WHERE id = $1`, id, at)
	if err != nil {
		return fmt.Errorf("update conversation inbound: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func UpdateConversationOutbound(ctx context.Context, q Querier, id uuid.UUID, at time.Time) error {
	tag, err := q.Exec(ctx,
		`UPDATE conversations SET last_outbound_at = $2 WHERE id = $1`, id, at)
	if err != nil {
		return fmt.Errorf("update conversation outbound: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func SetTakeoverUntil(ctx context.Context, q Querier, id uuid.UUID, until *time.Time) error {
	tag, err := q.Exec(ctx,
		`UPDATE conversations SET takeover_until = $2 WHERE id = $1`, id, until)
	if err != nil {
		return fmt.Errorf("set takeover until: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func SetOptedOut(ctx context.Context, q Querier, id uuid.UUID) error {
	tag, err := q.Exec(ctx,
		`UPDATE conversations SET opted_out = true WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("set opted out: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

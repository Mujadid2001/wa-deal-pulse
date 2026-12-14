package store

import (
	"context"
	"errors"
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

func GetOrCreateConversation(ctx context.Context, q Querier, clientID, leadID uuid.UUID) (Conversation, error) {
	var c Conversation
	err := scanConversation(q.QueryRow(ctx,
		`INSERT INTO conversations (lead_id)
		 SELECT id FROM leads WHERE id = $2 AND client_id = $1
		 ON CONFLICT (lead_id) DO UPDATE SET lead_id = EXCLUDED.lead_id
		 RETURNING `+conversationColumns, clientID, leadID), &c)
	if errors.Is(err, pgx.ErrNoRows) {
		return Conversation{}, ErrNotFound
	}
	if err != nil {
		return Conversation{}, fmt.Errorf("get or create conversation: %w", err)
	}
	return c, nil
}

func GetConversation(ctx context.Context, q Querier, clientID, id uuid.UUID) (*Conversation, error) {
	var c Conversation
	if err := scanConversation(q.QueryRow(ctx,
		`SELECT `+conversationColumns+` FROM conversations
		 WHERE id = $2
		   AND EXISTS (
			SELECT 1 FROM leads l
			WHERE l.id = conversations.lead_id AND l.client_id = $1
		   )`, clientID, id), &c); err != nil {
		return nil, mapNoRows(err)
	}
	return &c, nil
}

func UpdateConversationInbound(ctx context.Context, q Querier, clientID, id uuid.UUID, at time.Time) error {
	tag, err := q.Exec(ctx,
		`UPDATE conversations SET
			last_inbound_at = $3::timestamptz,
			window_expires_at = $3::timestamptz + interval '24 hours'
		 WHERE id = $2
		   AND EXISTS (
			SELECT 1 FROM leads l
			WHERE l.id = conversations.lead_id AND l.client_id = $1
		   )`, clientID, id, at)
	if err != nil {
		return fmt.Errorf("update conversation inbound: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func UpdateConversationOutbound(ctx context.Context, q Querier, clientID, id uuid.UUID, at time.Time) error {
	tag, err := q.Exec(ctx,
		`UPDATE conversations SET last_outbound_at = $3
		 WHERE id = $2
		   AND EXISTS (
			SELECT 1 FROM leads l
			WHERE l.id = conversations.lead_id AND l.client_id = $1
		   )`, clientID, id, at)
	if err != nil {
		return fmt.Errorf("update conversation outbound: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func SetTakeoverUntil(ctx context.Context, q Querier, clientID, id uuid.UUID, until *time.Time) error {
	tag, err := q.Exec(ctx,
		`UPDATE conversations SET takeover_until = $3
		 WHERE id = $2
		   AND EXISTS (
			SELECT 1 FROM leads l
			WHERE l.id = conversations.lead_id AND l.client_id = $1
		   )`, clientID, id, until)
	if err != nil {
		return fmt.Errorf("set takeover until: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func SetOptedOut(ctx context.Context, q Querier, clientID, id uuid.UUID) error {
	tag, err := q.Exec(ctx,
		`UPDATE conversations SET opted_out = true
		 WHERE id = $2
		   AND EXISTS (
			SELECT 1 FROM leads l
			WHERE l.id = conversations.lead_id AND l.client_id = $1
		   )`, clientID, id)
	if err != nil {
		return fmt.Errorf("set opted out: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

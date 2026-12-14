package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const messageColumns = `id, conversation_id, direction, sender_type, msg_type, body, wa_message_id, delivery_status, created_at`

func scanMessage(row pgx.Row, m *Message) error {
	return row.Scan(
		&m.ID,
		&m.ConversationID,
		&m.Direction,
		&m.SenderType,
		&m.MsgType,
		&m.Body,
		&m.WAMessageID,
		&m.DeliveryStatus,
		&m.CreatedAt,
	)
}

func InsertMessage(ctx context.Context, q Querier, clientID uuid.UUID, m Message) (uuid.UUID, bool, error) {
	var createdAt *time.Time
	if !m.CreatedAt.IsZero() {
		createdAt = &m.CreatedAt
	}

	var id uuid.UUID
	err := q.QueryRow(ctx,
		`INSERT INTO messages
			(conversation_id, direction, sender_type, msg_type, body, wa_message_id, delivery_status, created_at)
		 SELECT $1, $2, $3, COALESCE(NULLIF($4, ''), 'text'), $5, $6, $7, COALESCE($8, now())
		 WHERE EXISTS (
			SELECT 1 FROM conversations c
			JOIN leads l ON l.id = c.lead_id
			WHERE c.id = $1 AND l.client_id = $9
		 )
		 ON CONFLICT (wa_message_id) DO NOTHING
		 RETURNING id`,
		m.ConversationID, m.Direction, m.SenderType, m.MsgType, m.Body,
		m.WAMessageID, m.DeliveryStatus, createdAt, clientID,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("insert message: %w", err)
	}

	return id, true, nil
}

func ListRecentMessages(ctx context.Context, q Querier, clientID, conversationID uuid.UUID, limit int) ([]Message, error) {
	rows, err := q.Query(ctx,
		`SELECT `+messageColumns+` FROM (
			SELECT `+messageColumns+` FROM messages
			WHERE conversation_id = $2
			  AND EXISTS (
				SELECT 1 FROM conversations c
				JOIN leads l ON l.id = c.lead_id
				WHERE c.id = $2 AND l.client_id = $1
			  )
			ORDER BY created_at DESC, id DESC
			LIMIT $3
		 ) AS recent
		 ORDER BY created_at, id`, clientID, conversationID, limit)
	if err != nil {
		return nil, fmt.Errorf("list recent messages: %w", err)
	}
	defer rows.Close()

	messages := make([]Message, 0)
	for rows.Next() {
		var m Message
		if err := scanMessage(rows, &m); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		messages = append(messages, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list recent messages: %w", err)
	}

	return messages, nil
}

func GetMessageByWAID(ctx context.Context, q Querier, clientID uuid.UUID, waMessageID string) (*Message, error) {
	var m Message
	if err := scanMessage(q.QueryRow(ctx,
		`SELECT `+messageColumns+` FROM messages
		 WHERE wa_message_id = $2
		   AND conversation_id IN (
			SELECT c.id FROM conversations c
			JOIN leads l ON l.id = c.lead_id
			WHERE l.client_id = $1
		   )`, clientID, waMessageID), &m); err != nil {
		return nil, mapNoRows(err)
	}
	return &m, nil
}

func HasNewerInbound(ctx context.Context, q Querier, clientID, conversationID uuid.UUID, afterCreatedAt time.Time) (bool, error) {
	var exists bool
	err := q.QueryRow(ctx,
		`SELECT EXISTS (
			SELECT 1 FROM messages
			WHERE conversation_id = $2 AND direction = 'in' AND created_at > $3
			  AND EXISTS (
				SELECT 1 FROM conversations c
				JOIN leads l ON l.id = c.lead_id
				WHERE c.id = $2 AND l.client_id = $1
			  )
		)`, clientID, conversationID, afterCreatedAt).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("has newer inbound: %w", err)
	}
	return exists, nil
}

func HasOutboundAfter(ctx context.Context, q Querier, clientID, conversationID uuid.UUID, afterCreatedAt time.Time) (bool, error) {
	var exists bool
	err := q.QueryRow(ctx,
		`SELECT EXISTS (
			SELECT 1 FROM messages
			WHERE conversation_id = $2 AND direction = 'out' AND created_at > $3
			  AND EXISTS (
				SELECT 1 FROM conversations c
				JOIN leads l ON l.id = c.lead_id
				WHERE c.id = $2 AND l.client_id = $1
			  )
		)`, clientID, conversationID, afterCreatedAt).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("has outbound after: %w", err)
	}
	return exists, nil
}

func UpdateDeliveryStatus(ctx context.Context, q Querier, clientID uuid.UUID, waMessageID, status string) error {
	tag, err := q.Exec(ctx,
		`UPDATE messages SET delivery_status = $3
		 WHERE wa_message_id = $2
		   AND conversation_id IN (
			SELECT c.id FROM conversations c
			JOIN leads l ON l.id = c.lead_id
			WHERE l.client_id = $1
		   )`, clientID, waMessageID, status)
	if err != nil {
		return fmt.Errorf("update delivery status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func ListMessages(ctx context.Context, q Querier, clientID, conversationID uuid.UUID) ([]Message, error) {
	rows, err := q.Query(ctx,
		`SELECT `+messageColumns+` FROM messages
		 WHERE conversation_id = $2
		   AND EXISTS (
			SELECT 1 FROM conversations c
			JOIN leads l ON l.id = c.lead_id
			WHERE c.id = $2 AND l.client_id = $1
		   )
		 ORDER BY created_at, id`, clientID, conversationID)
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}
	defer rows.Close()

	messages := make([]Message, 0)
	for rows.Next() {
		var m Message
		if err := scanMessage(rows, &m); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		messages = append(messages, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}

	return messages, nil
}

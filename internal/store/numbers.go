package store

import (
	"context"
	"fmt"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const numberColumns = `id, client_id, phone_number_id, display_phone, webhook_token, verify_token, owner_phone, kill_switch, coexistence, owner_last_inbound_at, created_at`

func scanNumber(row pgx.Row, n *Number) error {
	return row.Scan(
		&n.ID,
		&n.ClientID,
		&n.PhoneNumberID,
		&n.DisplayPhone,
		&n.WebhookToken,
		&n.VerifyToken,
		&n.OwnerPhone,
		&n.KillSwitch,
		&n.Coexistence,
		&n.OwnerLastInboundAt,
		&n.CreatedAt,
	)
}

func CreateNumber(ctx context.Context, q Querier, n *Number) error {
	webhookToken, err := crypto.RandomToken(24)
	if err != nil {
		return fmt.Errorf("generate webhook token: %w", err)
	}
	verifyToken, err := crypto.RandomToken(24)
	if err != nil {
		return fmt.Errorf("generate verify token: %w", err)
	}
	n.WebhookToken = webhookToken
	n.VerifyToken = verifyToken

	err = q.QueryRow(ctx,
		`INSERT INTO whatsapp_numbers
			(client_id, phone_number_id, display_phone, webhook_token, verify_token, owner_phone, kill_switch, coexistence, owner_last_inbound_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		 RETURNING id, created_at`,
		n.ClientID, n.PhoneNumberID, n.DisplayPhone, n.WebhookToken, n.VerifyToken,
		n.OwnerPhone, n.KillSwitch, n.Coexistence, n.OwnerLastInboundAt,
	).Scan(&n.ID, &n.CreatedAt)
	if err != nil {
		return fmt.Errorf("create number: %w", err)
	}

	return nil
}

func GetNumber(ctx context.Context, q Querier, clientID, id uuid.UUID) (*Number, error) {
	var n Number
	if err := scanNumber(q.QueryRow(ctx,
		`SELECT `+numberColumns+` FROM whatsapp_numbers WHERE id = $2 AND client_id = $1`, clientID, id), &n); err != nil {
		return nil, mapNoRows(err)
	}
	return &n, nil
}

func GetNumberByID(ctx context.Context, q Querier, id uuid.UUID) (*Number, error) {
	var n Number
	if err := scanNumber(q.QueryRow(ctx,
		`SELECT `+numberColumns+` FROM whatsapp_numbers WHERE id = $1`, id), &n); err != nil {
		return nil, mapNoRows(err)
	}
	return &n, nil
}

func GetNumberByWebhookToken(ctx context.Context, q Querier, token string) (*Number, error) {
	var n Number
	if err := scanNumber(q.QueryRow(ctx,
		`SELECT `+numberColumns+` FROM whatsapp_numbers WHERE webhook_token = $1`, token), &n); err != nil {
		return nil, mapNoRows(err)
	}
	return &n, nil
}

func GetNumberByPhoneNumberID(ctx context.Context, q Querier, phoneNumberID string) (*Number, error) {
	var n Number
	if err := scanNumber(q.QueryRow(ctx,
		`SELECT `+numberColumns+` FROM whatsapp_numbers WHERE phone_number_id = $1`, phoneNumberID), &n); err != nil {
		return nil, mapNoRows(err)
	}
	return &n, nil
}

func ListNumbersByClient(ctx context.Context, q Querier, clientID uuid.UUID) ([]Number, error) {
	rows, err := q.Query(ctx,
		`SELECT `+numberColumns+` FROM whatsapp_numbers WHERE client_id = $1 ORDER BY created_at, id`, clientID)
	if err != nil {
		return nil, fmt.Errorf("list numbers: %w", err)
	}
	defer rows.Close()

	numbers := make([]Number, 0)
	for rows.Next() {
		var n Number
		if err := scanNumber(rows, &n); err != nil {
			return nil, fmt.Errorf("scan number: %w", err)
		}
		numbers = append(numbers, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list numbers: %w", err)
	}

	return numbers, nil
}

func SetKillSwitch(ctx context.Context, q Querier, clientID, numberID uuid.UUID, on bool) error {
	tag, err := q.Exec(ctx,
		`UPDATE whatsapp_numbers SET kill_switch = $3 WHERE id = $2 AND client_id = $1`, clientID, numberID, on)
	if err != nil {
		return fmt.Errorf("set kill switch: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func TouchOwnerInbound(ctx context.Context, q Querier, clientID, numberID uuid.UUID, at time.Time) error {
	tag, err := q.Exec(ctx,
		`UPDATE whatsapp_numbers SET owner_last_inbound_at = $3 WHERE id = $2 AND client_id = $1`,
		clientID, numberID, at)
	if err != nil {
		return fmt.Errorf("touch owner inbound: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

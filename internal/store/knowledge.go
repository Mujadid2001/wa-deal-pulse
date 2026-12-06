package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	knowledgeColumns           = `id, client_id, faq, pricing, services, tone, booking_link, qualifying_questions, updated_at, created_at`
	defaultQualifyingQuestions = `["service","budget","timeline"]`
)

func scanKnowledgeBase(row pgx.Row, kb *KnowledgeBase) error {
	return row.Scan(
		&kb.ID,
		&kb.ClientID,
		&kb.FAQ,
		&kb.Pricing,
		&kb.Services,
		&kb.Tone,
		&kb.BookingLink,
		&kb.QualifyingQuestions,
		&kb.UpdatedAt,
		&kb.CreatedAt,
	)
}

func GetKnowledgeBase(ctx context.Context, q Querier, clientID uuid.UUID) (*KnowledgeBase, error) {
	var kb KnowledgeBase
	err := scanKnowledgeBase(q.QueryRow(ctx,
		`SELECT `+knowledgeColumns+` FROM knowledge_bases WHERE client_id = $1`, clientID), &kb)
	if err != nil {
		if errors.Is(mapNoRows(err), ErrNotFound) {
			return &KnowledgeBase{
				ClientID:            clientID,
				QualifyingQuestions: json.RawMessage(defaultQualifyingQuestions),
			}, nil
		}
		return nil, err
	}
	return &kb, nil
}

func UpsertKnowledgeBase(ctx context.Context, q Querier, kb *KnowledgeBase) error {
	if len(kb.QualifyingQuestions) == 0 {
		kb.QualifyingQuestions = json.RawMessage(defaultQualifyingQuestions)
	}

	err := q.QueryRow(ctx,
		`INSERT INTO knowledge_bases
			(client_id, faq, pricing, services, tone, booking_link, qualifying_questions)
		 VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb)
		 ON CONFLICT (client_id) DO UPDATE SET
			faq = EXCLUDED.faq,
			pricing = EXCLUDED.pricing,
			services = EXCLUDED.services,
			tone = EXCLUDED.tone,
			booking_link = EXCLUDED.booking_link,
			qualifying_questions = EXCLUDED.qualifying_questions,
			updated_at = now()
		 RETURNING id, updated_at, created_at`,
		kb.ClientID, kb.FAQ, kb.Pricing, kb.Services, kb.Tone, kb.BookingLink,
		string(kb.QualifyingQuestions),
	).Scan(&kb.ID, &kb.UpdatedAt, &kb.CreatedAt)
	if err != nil {
		return fmt.Errorf("upsert knowledge base: %w", err)
	}

	return nil
}

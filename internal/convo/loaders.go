package convo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Mujadid2001/wa-deal-pulse/internal/llm"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (h *Handler) loadMessage(ctx context.Context, clientID, conversationID, messageID uuid.UUID) (*store.Message, error) {
	var message store.Message
	err := h.DB.Pool.QueryRow(ctx,
		`SELECT m.id, m.conversation_id, m.direction, m.sender_type, m.msg_type, m.body,
			m.wa_message_id, m.delivery_status, m.created_at
		 FROM messages m
		 JOIN conversations c ON c.id = m.conversation_id
		 JOIN leads l ON l.id = c.lead_id
		 WHERE m.id = $2 AND m.conversation_id = $3 AND l.client_id = $1`,
		clientID, messageID, conversationID,
	).Scan(
		&message.ID,
		&message.ConversationID,
		&message.Direction,
		&message.SenderType,
		&message.MsgType,
		&message.Body,
		&message.WAMessageID,
		&message.DeliveryStatus,
		&message.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("load message: %w", store.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("load message: %w", err)
	}
	return &message, nil
}

func (h *Handler) loadLead(ctx context.Context, clientID, leadID uuid.UUID) (*store.Lead, error) {
	var lead store.Lead
	err := h.DB.Pool.QueryRow(ctx,
		`SELECT id, client_id, number_id, phone, name, service_needed, budget,
			urgency, status, score, sheet_row, last_inbound_at, updated_at, created_at
		 FROM leads WHERE id = $2 AND client_id = $1`, clientID, leadID,
	).Scan(
		&lead.ID,
		&lead.ClientID,
		&lead.NumberID,
		&lead.Phone,
		&lead.Name,
		&lead.ServiceNeeded,
		&lead.Budget,
		&lead.Urgency,
		&lead.Status,
		&lead.Score,
		&lead.SheetRow,
		&lead.LastInboundAt,
		&lead.UpdatedAt,
		&lead.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("load lead: %w", store.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("load lead: %w", err)
	}
	return &lead, nil
}

func (h *Handler) buildLLMRequest(
	ctx context.Context,
	client *store.Client,
	knowledge *store.KnowledgeBase,
	lead *store.Lead,
	conversation *store.Conversation,
) (llm.Request, error) {
	messages, err := store.ListRecentMessages(ctx, h.DB.Pool, client.ID, conversation.ID, 12)
	if err != nil {
		return llm.Request{}, fmt.Errorf("load recent messages: %w", err)
	}

	var questions []string
	if len(knowledge.QualifyingQuestions) > 0 {
		if err := json.Unmarshal(knowledge.QualifyingQuestions, &questions); err != nil {
			return llm.Request{}, fmt.Errorf("decode qualifying questions: %w", err)
		}
	}

	return llm.Request{
		Model: h.Config.Model,
		Business: llm.BusinessContext{
			Name:                client.Name,
			FAQ:                 knowledge.FAQ,
			Pricing:             knowledge.Pricing,
			Services:            knowledge.Services,
			Tone:                knowledge.Tone,
			BookingLink:         knowledge.BookingLink,
			Hours:               string(client.BusinessHours),
			QualifyingQuestions: questions,
		},
		Lead: llm.LeadFields{
			Name:          deref(lead.Name),
			ServiceNeeded: deref(lead.ServiceNeeded),
			Budget:        deref(lead.Budget),
			Urgency:       deref(lead.Urgency),
		},
		History: historyFromMessages(messages),
		Purpose: "reply",
	}, nil
}

func historyFromMessages(messages []store.Message) []llm.Message {
	history := make([]llm.Message, 0, len(messages))
	for _, message := range messages {
		role := ""
		switch strings.ToLower(strings.TrimSpace(message.SenderType)) {
		case "lead":
			role = "lead"
		case "ai":
			role = "assistant"
		case "human":
			role = "human"
		default:
			continue
		}
		history = append(history, llm.Message{Role: role, Text: message.Body})
	}
	return history
}

func mergedLeadState(current store.Lead, extraction llm.Extraction, nextAction string) (string, string, store.Lead) {
	known := Extracted{
		ServiceNeeded: firstNonEmpty(extraction.ServiceNeeded, deref(current.ServiceNeeded)),
		Budget:        firstNonEmpty(extraction.Budget, deref(current.Budget)),
		Urgency:       firstNonEmpty(extraction.Urgency, deref(current.Urgency)),
		Timeline:      extraction.Timeline,
	}
	status := NextStatus(current.Status, known, nextAction)
	score := Score(status, firstNonEmpty(extraction.Urgency, deref(current.Urgency)))

	updated := current
	applyExtraction(&updated, extraction)
	updated.Status = status
	updated.Score = score
	return status, score, updated
}

func applyExtraction(lead *store.Lead, extraction llm.Extraction) {
	if value := optionalString(extraction.Name); value != nil {
		lead.Name = value
	}
	if value := optionalString(extraction.ServiceNeeded); value != nil {
		lead.ServiceNeeded = value
	}
	if value := optionalString(extraction.Budget); value != nil {
		lead.Budget = value
	}
	if value := optionalString(extraction.Urgency); value != nil {
		lead.Urgency = value
	}
}

func leadUpdate(extraction llm.Extraction, status, score string) store.LeadUpdate {
	return store.LeadUpdate{
		Name:          optionalString(extraction.Name),
		ServiceNeeded: optionalString(extraction.ServiceNeeded),
		Budget:        optionalString(extraction.Budget),
		Urgency:       optionalString(extraction.Urgency),
		Status:        status,
		Score:         score,
	}
}

func optionalString(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

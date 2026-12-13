package convo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
)

type takeoverAudit struct {
	PreviousStatus string `json:"previous_status"`
	Status         string `json:"status"`
}

func (h *Handler) restoreTakeoverStatus(ctx context.Context, clientID uuid.UUID, lead *store.Lead, conversationID uuid.UUID) error {
	status, err := previousTakeoverStatus(ctx, h.DB.Pool, clientID, conversationID)
	if err != nil {
		return err
	}
	if err := store.SetLeadStatus(ctx, h.DB.Pool, clientID, lead.ID, status); err != nil {
		return fmt.Errorf("restore lead status after takeover: %w", err)
	}
	lead.Status = status
	return nil
}

func previousTakeoverStatus(ctx context.Context, q store.Querier, clientID, conversationID uuid.UUID) (string, error) {
	event, err := store.LatestAuditEvent(ctx, q, clientID, "takeover_set", "conversation_id", conversationID.String())
	if errors.Is(err, store.ErrNotFound) {
		event, err = store.LatestAuditEvent(ctx, q, clientID, "takeover_set", "", "")
	}
	if errors.Is(err, store.ErrNotFound) {
		return store.LeadQualifying, nil
	}
	if err != nil {
		return "", fmt.Errorf("load takeover audit: %w", err)
	}

	var payload takeoverAudit
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return "", fmt.Errorf("decode takeover audit: %w", err)
	}

	status := strings.TrimSpace(payload.PreviousStatus)
	if status == "" {
		status = strings.TrimSpace(payload.Status)
	}
	switch status {
	case store.LeadNew,
		store.LeadQualifying,
		store.LeadQualified,
		store.LeadBooked,
		store.LeadFollowUpSent,
		store.LeadCold,
		store.LeadOptedOut,
		store.LeadNeedsReview:
		return status, nil
	default:
		return store.LeadQualifying, nil
	}
}

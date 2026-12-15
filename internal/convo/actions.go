package convo

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/llm"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/Mujadid2001/wa-deal-pulse/internal/wa"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	mediaAcknowledgement = "Thanks! A team member will look at this shortly."
	defaultFallbackText  = "Thanks for your message! A team member will reply shortly."
)

func (h *Handler) shouldStop(
	ctx context.Context,
	message *store.Message,
	conversation *store.Conversation,
	lead *store.Lead,
	number *store.Number,
) (bool, error) {
	if number.KillSwitch {
		return true, nil
	}
	if conversation.OptedOut || strings.EqualFold(strings.TrimSpace(lead.Status), store.LeadOptedOut) {
		return true, nil
	}

	outbound, err := store.HasOutboundAfter(ctx, h.DB.Pool, lead.ClientID, conversation.ID, message.CreatedAt)
	if err != nil {
		return false, fmt.Errorf("check outbound after: %w", err)
	}
	if outbound {
		return true, nil
	}

	newer, err := store.HasNewerInbound(ctx, h.DB.Pool, lead.ClientID, conversation.ID, message.CreatedAt)
	if err != nil {
		return false, fmt.Errorf("check newer inbound: %w", err)
	}
	if newer {
		return true, nil
	}

	locked, err := h.takeoverLocked(ctx, lead.ClientID, conversation.ID)
	if err != nil {
		return false, err
	}
	if locked {
		return true, nil
	}

	now := h.now().UTC()
	allowed, err := h.allow(ctx,
		fmt.Sprintf("rl:num:%s:%s", number.ID, now.Format("200601021504")), 30, time.Minute)
	if err != nil || !allowed {
		return !allowed, err
	}

	allowed, err = h.allow(ctx,
		fmt.Sprintf("rl:lead:%s:%s", lead.ID, now.Format("2006010215")), 20, time.Hour)
	if err != nil || !allowed {
		return !allowed, err
	}

	return false, nil
}

func (h *Handler) allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error) {
	allowed, err := h.currentLimiter().Allow(ctx, key, limit, window)
	if err != nil {
		h.log().Warn("rate limiter failed; allowing message", slog.String("error", err.Error()))
		return true, nil
	}
	return allowed, nil
}

func (h *Handler) handleOptOut(
	ctx context.Context,
	client *store.Client,
	lead *store.Lead,
	conversation *store.Conversation,
) error {
	return h.DB.WithTx(ctx, func(tx pgx.Tx) error {
		if err := store.SetOptedOut(ctx, tx, client.ID, conversation.ID); err != nil {
			return fmt.Errorf("set opted out: %w", err)
		}
		if err := store.SetLeadStatus(ctx, tx, client.ID, lead.ID, store.LeadOptedOut); err != nil {
			return fmt.Errorf("set lead opted out: %w", err)
		}
		if err := store.SkipPendingFollowUps(ctx, tx, client.ID, lead.ID, "opted_out"); err != nil {
			return fmt.Errorf("skip follow ups on opt out: %w", err)
		}
		if err := store.InsertAuditEvent(ctx, tx, client.ID, "opted_out", nil); err != nil {
			return fmt.Errorf("audit opt out: %w", err)
		}
		return nil
	})
}

func (h *Handler) takeoverLocked(ctx context.Context, clientID, conversationID uuid.UUID) (bool, error) {
	locked, err := h.currentLocker().IsLocked(ctx, clientID, conversationID)
	if err != nil {
		return false, fmt.Errorf("re-check takeover lock: %w", err)
	}
	return locked, nil
}

func (h *Handler) handleNonText(
	ctx context.Context,
	client *store.Client,
	lead *store.Lead,
	number *store.Number,
	conversationID uuid.UUID,
	msgType string,
) error {
	locked, err := h.takeoverLocked(ctx, client.ID, conversationID)
	if err != nil {
		return err
	}
	if locked {
		return nil
	}

	waMessageID, err := h.sendReply(ctx, client, number, lead.Phone, mediaAcknowledgement)
	if err != nil {
		return fmt.Errorf("send media acknowledgement: %w", err)
	}
	if err := h.recordOutbound(ctx, client.ID, conversationID, mediaAcknowledgement, waMessageID); err != nil {
		return err
	}
	if err := store.InsertAuditEvent(ctx, h.DB.Pool, client.ID, "needs_human_review",
		map[string]string{"type": msgType}); err != nil {
		return fmt.Errorf("audit media message: %w", err)
	}
	return nil
}

func (h *Handler) handleLLMFailure(
	ctx context.Context,
	client *store.Client,
	lead *store.Lead,
	number *store.Number,
	conversationID uuid.UUID,
) error {
	locked, err := h.takeoverLocked(ctx, client.ID, conversationID)
	if err != nil {
		return err
	}
	if locked {
		return nil
	}

	fallback := h.fallbackText()
	waMessageID, err := h.sendReply(ctx, client, number, lead.Phone, fallback)
	if err != nil {
		h.log().Warn("fallback message send failed", slog.String("error", err.Error()))
	} else if err := h.recordOutbound(ctx, client.ID, conversationID, fallback, waMessageID); err != nil {
		return err
	}

	return h.DB.WithTx(ctx, func(tx pgx.Tx) error {
		if err := store.SetLeadStatus(ctx, tx, client.ID, lead.ID, store.LeadNeedsReview); err != nil {
			return fmt.Errorf("mark lead needs review: %w", err)
		}
		if err := store.InsertAuditEvent(ctx, tx, client.ID, "llm_failed", nil); err != nil {
			return fmt.Errorf("audit llm failure: %w", err)
		}
		return h.enqueueSync(ctx, tx, client.ID, lead.ID)
	})
}

func (h *Handler) handleHumanReview(
	ctx context.Context,
	client *store.Client,
	lead *store.Lead,
	number *store.Number,
	conversationID uuid.UUID,
	reason string,
) error {
	locked, err := h.takeoverLocked(ctx, client.ID, conversationID)
	if err != nil {
		return err
	}
	if locked {
		return nil
	}

	fallback := h.fallbackText()
	waMessageID, err := h.sendReply(ctx, client, number, lead.Phone, fallback)
	if err != nil {
		h.log().Warn("human review fallback send failed", slog.String("error", err.Error()))
	} else if err := h.recordOutbound(ctx, client.ID, conversationID, fallback, waMessageID); err != nil {
		return err
	}

	return h.DB.WithTx(ctx, func(tx pgx.Tx) error {
		if err := store.SetLeadStatus(ctx, tx, client.ID, lead.ID, store.LeadNeedsReview); err != nil {
			return fmt.Errorf("mark lead needs review: %w", err)
		}
		if err := store.InsertAuditEvent(ctx, tx, client.ID, "needs_human_review",
			map[string]string{"reason": reason}); err != nil {
			return fmt.Errorf("audit needs review: %w", err)
		}
		return h.enqueueSync(ctx, tx, client.ID, lead.ID)
	})
}

func (h *Handler) converse(ctx context.Context, client *store.Client, request llm.Request) (llm.Response, error) {
	if h.Provider == nil {
		return llm.Response{}, fmt.Errorf("convo: provider is not configured")
	}

	apiKey, err := store.GetSecret(ctx, h.DB.Pool, h.Keyring, client.ID, store.SecretLLMKey)
	if err != nil {
		return llm.Response{}, fmt.Errorf("get llm key: %w", err)
	}

	for attempt := 0; attempt < 2; attempt++ {
		callCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		response, callErr := h.Provider.Converse(callCtx, apiKey, request)
		cancel()

		retry := false
		if callErr == nil {
			if validationErr := llm.Validate(&response); validationErr != nil {
				callErr = validationErr
				retry = true
			} else {
				return response, nil
			}
		} else {
			retry = errors.Is(callErr, llm.ErrBadResponse)
		}

		if attempt == 0 && retry {
			continue
		}
		return llm.Response{}, callErr
	}

	return llm.Response{}, llm.ErrBadResponse
}

func (h *Handler) recordOutbound(
	ctx context.Context,
	clientID, conversationID uuid.UUID,
	body, waMessageID string,
) error {
	now := h.now()
	if _, _, err := store.InsertMessage(ctx, h.DB.Pool, clientID, store.Message{
		ConversationID: conversationID,
		Direction:      "out",
		SenderType:     "ai",
		MsgType:        "text",
		Body:           body,
		WAMessageID:    &waMessageID,
		CreatedAt:      now,
	}); err != nil {
		return fmt.Errorf("insert outbound message: %w", err)
	}
	if err := store.UpdateConversationOutbound(ctx, h.DB.Pool, clientID, conversationID, now); err != nil {
		return fmt.Errorf("update conversation outbound: %w", err)
	}
	return nil
}

func (h *Handler) sendReply(
	ctx context.Context,
	client *store.Client,
	number *store.Number,
	to, body string,
) (string, error) {
	return h.sendWithCredentials(ctx, client, number, to, body)
}

func (h *Handler) sendWithCredentials(
	ctx context.Context,
	client *store.Client,
	number *store.Number,
	to, body string,
) (string, error) {
	if h.Sender == nil {
		return "", fmt.Errorf("convo: sender is not configured")
	}

	apiKey, err := store.GetSecret(ctx, h.DB.Pool, h.Keyring, client.ID, store.SecretWAToken)
	if err != nil {
		return "", fmt.Errorf("get whatsapp token: %w", err)
	}
	messageID, err := h.Sender.SendText(ctx,
		wa.Credentials{PhoneNumberID: number.PhoneNumberID, Token: apiKey}, to, body)
	if err != nil {
		return "", fmt.Errorf("send whatsapp message: %w", err)
	}
	return messageID, nil
}

func (h *Handler) enqueueSync(ctx context.Context, tx pgx.Tx, clientID, leadID uuid.UUID) error {
	if h.Enqueuer == nil {
		return nil
	}
	if err := h.Enqueuer.EnqueueTx(ctx, tx, jobs.SyncLead{ClientID: clientID, LeadID: leadID}); err != nil {
		return fmt.Errorf("enqueue sync lead: %w", err)
	}
	return nil
}

func (h *Handler) fallbackText() string {
	if text := strings.TrimSpace(h.Config.FallbackText); text != "" {
		return text
	}
	return defaultFallbackText
}

func isOptOut(text string) bool {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "stop", "unsubscribe", "cancel", "stop all":
		return true
	default:
		return false
	}
}

func isTextMessage(message *store.Message, text string) bool {
	return strings.EqualFold(strings.TrimSpace(message.MsgType), "text") && text != ""
}

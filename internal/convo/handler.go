package convo

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/llm"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/Mujadid2001/wa-deal-pulse/internal/wa"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Locker interface {
	IsLocked(ctx context.Context, clientID, conversationID uuid.UUID) (bool, error)
}

type Limiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error)
}

type FollowUps interface {
	ScheduleFollowUps(ctx context.Context, tx pgx.Tx, lead store.Lead, conv store.Conversation) error
}

const lowConfidenceThreshold = 0.5

func needsHumanReview(response llm.Response) bool {
	if response.NextAction == "escalate" {
		return true
	}
	return response.Confidence < lowConfidenceThreshold
}

func humanReviewReason(response llm.Response) string {
	if response.NextAction == "escalate" {
		return "out_of_scope"
	}
	return "low_confidence"
}

type Config struct {
	FallbackText string
	Model        string
}

type Handler struct {
	DB        *store.DB
	Keyring   *crypto.Keyring
	Sender    wa.Sender
	Provider  llm.Provider
	Locker    Locker
	Limiter   Limiter
	Enqueuer  jobs.Enqueuer
	FollowUps FollowUps
	Clock     clock.Clock
	Config    Config
	Logger    *slog.Logger
}

func (h *Handler) HandleInbound(ctx context.Context, job jobs.HandleInbound, _ jobs.Meta) error {
	if h == nil || h.DB == nil || h.DB.Pool == nil {
		return fmt.Errorf("convo: handler database is not configured")
	}

	release, err := h.lockConversation(ctx, job.ConversationID)
	if err != nil {
		return err
	}
	defer release()

	message, err := h.loadMessage(ctx, job.ClientID, job.ConversationID, job.MessageID)
	if err != nil {
		return err
	}
	conversation, err := store.GetConversation(ctx, h.DB.Pool, job.ClientID, job.ConversationID)
	if err != nil {
		return fmt.Errorf("load conversation: %w", err)
	}
	lead, err := h.loadLead(ctx, job.ClientID, conversation.LeadID)
	if err != nil {
		return err
	}
	number, err := store.GetNumber(ctx, h.DB.Pool, lead.ClientID, lead.NumberID)
	if err != nil {
		return fmt.Errorf("load number: %w", err)
	}
	client, err := store.GetClient(ctx, h.DB.Pool, lead.ClientID)
	if err != nil {
		return fmt.Errorf("load client: %w", err)
	}
	knowledge, err := store.GetKnowledgeBase(ctx, h.DB.Pool, lead.ClientID)
	if err != nil {
		return fmt.Errorf("load knowledge base: %w", err)
	}

	if err := store.SkipPendingFollowUps(ctx, h.DB.Pool, lead.ClientID, lead.ID, "lead_replied"); err != nil {
		return fmt.Errorf("skip pending follow ups: %w", err)
	}

	text := strings.TrimSpace(message.Body)
	if isOptOut(text) {
		return h.handleOptOut(ctx, client, lead, conversation)
	}

	stop, err := h.shouldStop(ctx, message, conversation, lead, number)
	if err != nil {
		return err
	}
	if stop {
		return nil
	}
	if strings.EqualFold(lead.Status, store.LeadHumanActive) {
		if err := h.restoreTakeoverStatus(ctx, client.ID, lead, conversation.ID); err != nil {
			return err
		}
	}

	if !isTextMessage(message, text) {
		return h.handleNonText(ctx, client, lead, number, conversation.ID, message.MsgType)
	}

	request, err := h.buildLLMRequest(ctx, client, knowledge, lead, conversation)
	if err != nil {
		return err
	}
	response, err := h.converse(ctx, client, request)
	if err != nil {
		return h.handleLLMFailure(ctx, client, lead, number, conversation.ID)
	}
	if needsHumanReview(response) {
		return h.handleHumanReview(ctx, client, lead, number, conversation.ID, humanReviewReason(response))
	}

	status, score, updatedLead := mergedLeadState(*lead, response.Extraction, response.NextAction)
	locked, err := h.takeoverLocked(ctx, client.ID, conversation.ID)
	if err != nil {
		return err
	}
	if locked {
		return nil
	}

	waMessageID, err := h.sendReply(ctx, client, number, lead.Phone, response.Reply)
	if err != nil {
		return err
	}

	if err := h.recordOutbound(ctx, client.ID, conversation.ID, response.Reply, waMessageID); err != nil {
		return err
	}

	if err := h.DB.WithTx(ctx, func(tx pgx.Tx) error {
		if err := store.UpdateLeadExtraction(ctx, tx, client.ID, lead.ID,
			leadUpdate(response.Extraction, status, score)); err != nil {
			return err
		}
		if err := h.enqueueSync(ctx, tx, client.ID, lead.ID); err != nil {
			return fmt.Errorf("enqueue sync: %w", err)
		}
		if status == store.LeadQualified {
			if err := h.currentFollowUps().ScheduleFollowUps(ctx, tx, updatedLead, *conversation); err != nil {
				return fmt.Errorf("schedule follow ups: %w", err)
			}
		}
		return nil
	}); err != nil {
		return fmt.Errorf("save reply state: %w", err)
	}

	return nil
}

func (h *Handler) lockConversation(ctx context.Context, conversationID uuid.UUID) (func(), error) {
	conn, err := h.DB.Pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("acquire conversation lock connection: %w", err)
	}

	key := conversationID.String()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(hashtext($1))`, key); err != nil {
		conn.Release()
		return nil, fmt.Errorf("acquire conversation lock: %w", err)
	}

	return func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := conn.Exec(unlockCtx, `SELECT pg_advisory_unlock(hashtext($1))`, key); err != nil {
			h.log().Warn("release conversation lock failed", slog.String("error", err.Error()))
		}
		conn.Release()
	}, nil
}

func (h *Handler) now() time.Time {
	if h.Clock == nil {
		return clock.RealClock{}.Now()
	}
	return h.Clock.Now()
}

func (h *Handler) log() *slog.Logger {
	if h.Logger == nil {
		return slog.Default()
	}
	return h.Logger
}

func (h *Handler) currentLocker() Locker {
	if h.Locker == nil {
		return nilLocker{}
	}
	return h.Locker
}

func (h *Handler) currentLimiter() Limiter {
	if h.Limiter == nil {
		return NoopLimiter{}
	}
	return h.Limiter
}

func (h *Handler) currentFollowUps() FollowUps {
	if h.FollowUps == nil {
		return NoopFollowUps{}
	}
	return h.FollowUps
}

type nilLocker struct{}

func (nilLocker) IsLocked(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}

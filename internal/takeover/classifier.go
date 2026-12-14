package takeover

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/Mujadid2001/wa-deal-pulse/internal/wa"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
)

const (
	defaultTakeoverHours = 24
	echoReason           = "human_echo"
	commandReason        = "owner_command"
	unknownCommandReply  = "Unknown command. Use /pause <phone> or /resume <phone>."
)

type Classifier struct {
	DB            *store.DB
	Keyring       *crypto.Keyring
	Sender        wa.Sender
	Locker        *Locker
	Redis         *redis.Client
	Clock         clock.Clock
	Logger        *slog.Logger
	TakeoverHours int
}

type Commands = Classifier
type OwnerCommands = Classifier

func (c *Classifier) ClassifyEcho(ctx context.Context, job jobs.ClassifyEcho, meta jobs.Meta) error {
	if c == nil || c.DB == nil || c.DB.Pool == nil {
		return fmt.Errorf("takeover: classifier database is not configured")
	}

	number, err := c.loadNumber(ctx, job.NumberID)
	if err != nil {
		return fmt.Errorf("load number: %w", err)
	}

	message, err := store.GetMessageByWAID(ctx, c.DB.Pool, number.ClientID, job.WAMessageID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("lookup echo message: %w", err)
	}
	if message != nil {
		if strings.EqualFold(strings.TrimSpace(message.SenderType), "ai") {
			return nil
		}
		return c.ensureHumanTakeover(ctx, number, message.ConversationID)
	}
	if meta.Attempt == 1 {
		return jobs.Snooze(5 * time.Second)
	}

	return c.recordHuman(ctx, number, job)
}

func (c *Classifier) HandleClassifyEcho(ctx context.Context, job jobs.ClassifyEcho, meta jobs.Meta) error {
	return c.ClassifyEcho(ctx, job, meta)
}

func (c *Classifier) recordHuman(ctx context.Context, number *store.Number, job jobs.ClassifyEcho) error {
	if strings.TrimSpace(job.CustomerPhone) == "" {
		return fmt.Errorf("takeover: echo is missing customer phone")
	}

	lead, _, err := store.UpsertLeadByPhone(ctx, c.DB.Pool,
		number.ClientID, number.ID, job.CustomerPhone, "")
	if err != nil {
		return fmt.Errorf("find or create echo lead: %w", err)
	}
	conversation, err := store.GetOrCreateConversation(ctx, c.DB.Pool, number.ClientID, lead.ID)
	if err != nil {
		return fmt.Errorf("get or create echo conversation: %w", err)
	}

	at := job.At
	if at.IsZero() {
		at = c.now()
	}
	waMessageID := job.WAMessageID
	_, inserted, err := store.InsertMessage(ctx, c.DB.Pool, number.ClientID, store.Message{
		ConversationID: conversation.ID,
		Direction:      "out",
		SenderType:     "human",
		MsgType:        "text",
		Body:           job.Body,
		WAMessageID:    &waMessageID,
		CreatedAt:      at,
	})
	if err != nil {
		return fmt.Errorf("insert human echo: %w", err)
	}
	if !inserted {
		return nil
	}
	if err := store.UpdateConversationOutbound(ctx, c.DB.Pool, number.ClientID, conversation.ID, at); err != nil {
		return fmt.Errorf("update echo conversation: %w", err)
	}

	return c.applyHumanTakeover(ctx, number.ClientID, &lead, conversation.ID)
}

func (c *Classifier) ensureHumanTakeover(ctx context.Context, number *store.Number, conversationID uuid.UUID) error {
	conversation, err := store.GetConversation(ctx, c.DB.Pool, number.ClientID, conversationID)
	if err != nil {
		return fmt.Errorf("load echo conversation: %w", err)
	}
	lead, err := store.GetLead(ctx, c.DB.Pool, number.ClientID, conversation.LeadID)
	if err != nil {
		return fmt.Errorf("load echo lead: %w", err)
	}
	if lead.Status == store.LeadHumanActive {
		return nil
	}
	return c.applyHumanTakeover(ctx, number.ClientID, lead, conversation.ID)
}

func (c *Classifier) applyHumanTakeover(ctx context.Context, clientID uuid.UUID, lead *store.Lead, conversationID uuid.UUID) error {
	if err := c.locker().Lock(ctx, clientID, conversationID, c.takeoverTTL(), echoReason); err != nil {
		return fmt.Errorf("lock echo conversation: %w", err)
	}

	return c.DB.WithTx(ctx, func(tx pgx.Tx) error {
		if err := store.InsertAuditEvent(ctx, tx, clientID, "takeover_set", takeoverPayload(*lead, conversationID)); err != nil {
			return fmt.Errorf("audit human takeover: %w", err)
		}
		if err := store.SetLeadStatus(ctx, tx, clientID, lead.ID, store.LeadHumanActive); err != nil {
			return fmt.Errorf("set lead human active: %w", err)
		}
		if err := store.SkipPendingFollowUps(ctx, tx, clientID, lead.ID, "human_takeover"); err != nil {
			return fmt.Errorf("skip follow ups on takeover: %w", err)
		}
		return nil
	})
}

func (c *Classifier) loadNumber(ctx context.Context, id uuid.UUID) (*store.Number, error) {
	var number store.Number
	err := c.DB.Pool.QueryRow(ctx,
		`SELECT id, client_id, phone_number_id, owner_phone
		 FROM whatsapp_numbers WHERE id = $1`, id,
	).Scan(&number.ID, &number.ClientID, &number.PhoneNumberID, &number.OwnerPhone)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &number, nil
}

func (c *Classifier) locker() *Locker {
	if c.Locker != nil {
		return c.Locker
	}
	return &Locker{DB: c.DB, Redis: c.Redis, Clock: c.Clock, Logger: c.Logger}
}

func (c *Classifier) takeoverTTL() time.Duration {
	hours := c.TakeoverHours
	if hours <= 0 {
		hours = defaultTakeoverHours
	}
	return time.Duration(hours) * time.Hour
}

func (c *Classifier) now() time.Time {
	if c.Clock == nil {
		return clock.RealClock{}.Now()
	}
	return c.Clock.Now()
}

func (c *Classifier) log() *slog.Logger {
	if c.Logger == nil {
		return slog.Default()
	}
	return c.Logger
}

func takeoverPayload(lead store.Lead, conversationID uuid.UUID) map[string]string {
	return map[string]string{
		"previous_status": lead.Status,
		"status":          lead.Status,
		"lead_id":         lead.ID.String(),
		"conversation_id": conversationID.String(),
	}
}

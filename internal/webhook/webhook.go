package webhook

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/Mujadid2001/wa-deal-pulse/internal/wa"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

const (
	maxBodyBytes = 1 << 20
	notFoundBody = `{"error":"not found"}`
)

type Handler struct {
	DB       *store.DB
	Keyring  *crypto.Keyring
	Enqueuer jobs.Enqueuer
	Clock    clock.Clock
	Logger   *slog.Logger
}

func (h *Handler) Get(c *gin.Context) {
	number := h.numberForToken(c)
	if number == nil {
		return
	}

	mode := c.Query("hub.mode")
	verifyToken := c.Query("hub.verify_token")
	challenge := c.Query("hub.challenge")

	if mode != "subscribe" ||
		subtle.ConstantTimeCompare([]byte(verifyToken), []byte(number.VerifyToken)) != 1 {
		c.Status(http.StatusForbidden)
		return
	}

	c.String(http.StatusOK, challenge)
}

func (h *Handler) Post(c *gin.Context) {
	ctx := c.Request.Context()

	number := h.numberForToken(c)
	if number == nil {
		return
	}

	body, ok := readBody(c)
	if !ok {
		return
	}

	appSecret, err := store.GetSecret(ctx, h.DB.Pool, h.Keyring, number.ClientID, store.SecretWAAppSecret)
	if err != nil {
		h.Logger.Error("webhook app secret unavailable", slog.String("error", err.Error()))
		c.Status(http.StatusInternalServerError)
		return
	}

	if !wa.VerifySignature(appSecret, body, c.GetHeader("X-Hub-Signature-256")) {
		c.Status(http.StatusUnauthorized)
		return
	}

	events, err := wa.ParseWebhook(body)
	if err != nil {
		h.Logger.Error("webhook parse failed", slog.String("error", err.Error()))
		c.Status(http.StatusBadRequest)
		return
	}

	if err := validateEvents(events, number.PhoneNumberID); err != nil {
		h.Logger.Warn("webhook event rejected", slog.String("error", err.Error()))
		c.Status(http.StatusBadRequest)
		return
	}

	err = h.DB.WithTx(ctx, func(tx pgx.Tx) error {
		return h.processEvents(ctx, tx, number, events)
	})
	if err != nil {
		h.Logger.Error("webhook transaction failed", slog.String("error", err.Error()))
		c.Status(http.StatusInternalServerError)
		return
	}

	h.Logger.Info("webhook processed", slog.Int("events", len(events)))
	c.JSON(http.StatusOK, gin.H{})
}

func (h *Handler) numberForToken(c *gin.Context) *store.Number {
	number, err := store.GetNumberByWebhookToken(c.Request.Context(), h.DB.Pool, c.Param("token"))
	if errors.Is(err, store.ErrNotFound) {
		writeNotFound(c)
		return nil
	}
	if err != nil {
		h.Logger.Error("webhook number lookup failed", slog.String("error", err.Error()))
		c.Status(http.StatusInternalServerError)
		return nil
	}
	return number
}

func writeNotFound(c *gin.Context) {
	c.Data(http.StatusNotFound, "application/json; charset=utf-8", []byte(notFoundBody))
}

func readBody(c *gin.Context) ([]byte, bool) {
	reader := http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	body, err := io.ReadAll(reader)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			c.Status(http.StatusRequestEntityTooLarge)
		} else {
			c.Status(http.StatusBadRequest)
		}
		return nil, false
	}
	return body, true
}

func (h *Handler) processEvents(ctx context.Context, tx pgx.Tx, number *store.Number, events []wa.Event) error {
	for _, event := range events {
		switch event.Kind {
		case wa.EventInbound:
			if isOwner(number, event.From) {
				if err := h.processOwnerCommand(ctx, tx, number, event); err != nil {
					return err
				}
				continue
			}
			if err := h.processInbound(ctx, tx, number, event); err != nil {
				return err
			}
		case wa.EventEcho:
			if err := h.Enqueuer.EnqueueTx(ctx, tx, jobs.ClassifyEcho{
				NumberID:      number.ID,
				WAMessageID:   event.WAMessageID,
				CustomerPhone: event.To,
				Body:          event.Text,
				At:            h.eventTime(event.Timestamp),
			}); err != nil {
				return fmt.Errorf("enqueue classify echo: %w", err)
			}
		case wa.EventStatus:
			if err := store.UpdateDeliveryStatus(ctx, tx, number.ClientID, event.WAMessageID, event.Status); err != nil &&
				!errors.Is(err, store.ErrNotFound) {
				return fmt.Errorf("update delivery status: %w", err)
			}
		}
	}

	return nil
}

func (h *Handler) processOwnerCommand(ctx context.Context, tx pgx.Tx, number *store.Number, event wa.Event) error {
	at := h.eventTime(event.Timestamp)
	if err := store.TouchOwnerInbound(ctx, tx, number.ClientID, number.ID, at); err != nil {
		return fmt.Errorf("touch owner inbound: %w", err)
	}
	if err := h.Enqueuer.EnqueueTx(ctx, tx, jobs.OwnerCommand{
		NumberID: number.ID,
		Text:     event.Text,
	}); err != nil {
		return fmt.Errorf("enqueue owner command: %w", err)
	}
	return nil
}

func (h *Handler) processInbound(ctx context.Context, tx pgx.Tx, number *store.Number, event wa.Event) error {
	lead, _, err := store.UpsertLeadByPhone(ctx, tx, number.ClientID, number.ID, event.From, event.ContactName)
	if err != nil {
		return fmt.Errorf("upsert lead: %w", err)
	}

	conversation, err := store.GetOrCreateConversation(ctx, tx, number.ClientID, lead.ID)
	if err != nil {
		return fmt.Errorf("get or create conversation: %w", err)
	}

	var waMessageID *string
	if event.WAMessageID != "" {
		id := event.WAMessageID
		waMessageID = &id
	}

	at := h.eventTime(event.Timestamp)
	messageID, inserted, err := store.InsertMessage(ctx, tx, number.ClientID, store.Message{
		ConversationID: conversation.ID,
		Direction:      "in",
		SenderType:     "lead",
		MsgType:        event.Type,
		Body:           event.Text,
		WAMessageID:    waMessageID,
		CreatedAt:      at,
	})
	if err != nil {
		return fmt.Errorf("insert inbound message: %w", err)
	}
	if !inserted {
		return nil
	}

	if err := store.UpdateConversationInbound(ctx, tx, number.ClientID, conversation.ID, at); err != nil {
		return fmt.Errorf("update conversation inbound: %w", err)
	}
	if err := h.Enqueuer.EnqueueTx(ctx, tx, jobs.HandleInbound{
		ClientID:       number.ClientID,
		ConversationID: conversation.ID,
		MessageID:      messageID,
	}); err != nil {
		return fmt.Errorf("enqueue handle inbound: %w", err)
	}

	return nil
}

func (h *Handler) eventTime(timestamp time.Time) time.Time {
	if timestamp.IsZero() {
		return h.Clock.Now()
	}
	return timestamp
}

func validateEvents(events []wa.Event, phoneNumberID string) error {
	for _, event := range events {
		if event.PhoneNumberID != "" && event.PhoneNumberID != phoneNumberID {
			return fmt.Errorf("%s event phone number mismatch", event.Kind)
		}
		switch event.Kind {
		case wa.EventInbound, wa.EventEcho:
			if event.WAMessageID == "" {
				return fmt.Errorf("%s event missing message id", event.Kind)
			}
		}
	}
	return nil
}

func isOwner(number *store.Number, from string) bool {
	return number.OwnerPhone != nil && *number.OwnerPhone != "" && *number.OwnerPhone == from
}

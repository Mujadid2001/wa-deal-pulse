package takeover

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/Mujadid2001/wa-deal-pulse/internal/wa"
	"github.com/google/uuid"
)

func (c *Classifier) OwnerCommand(ctx context.Context, job jobs.OwnerCommand, _ jobs.Meta) error {
	if c == nil || c.DB == nil || c.DB.Pool == nil {
		return fmt.Errorf("takeover: classifier database is not configured")
	}

	number, err := c.loadNumber(ctx, job.NumberID)
	if err != nil {
		return fmt.Errorf("load command number: %w", err)
	}

	command, phone, ok := parseCommand(job.Text)
	reply := unknownCommandReply
	if ok {
		lead, lookupErr := store.GetLeadByPhone(ctx, c.DB.Pool, number.ClientID, phone)
		if lookupErr != nil && !errors.Is(lookupErr, store.ErrNotFound) {
			return fmt.Errorf("load command lead: %w", lookupErr)
		}
		if lookupErr == nil {
			if err := c.runCommand(ctx, command, number.ClientID, lead); err != nil {
				return err
			}
			if command == "pause" {
				reply = "Paused " + phone
			} else {
				reply = "Resumed " + phone
			}
		}
	}

	if err := c.sendOwnerReply(ctx, number, reply); err != nil {
		return fmt.Errorf("send owner command reply: %w", err)
	}
	return nil
}

func (c *Classifier) HandleOwnerCommand(ctx context.Context, job jobs.OwnerCommand, meta jobs.Meta) error {
	return c.OwnerCommand(ctx, job, meta)
}

func (c *Classifier) runCommand(ctx context.Context, command string, clientID uuid.UUID, lead *store.Lead) error {
	conversation, err := store.GetOrCreateConversation(ctx, c.DB.Pool, clientID, lead.ID)
	if err != nil {
		return fmt.Errorf("get or create command conversation: %w", err)
	}

	if command == "resume" {
		return c.resume(ctx, clientID, lead, conversation.ID)
	}
	return c.pause(ctx, clientID, lead, conversation.ID)
}

func (c *Classifier) pause(ctx context.Context, clientID uuid.UUID, lead *store.Lead, conversationID uuid.UUID) error {
	return c.controller().Pause(ctx, clientID, lead, conversationID, commandReason)
}

func (c *Classifier) resume(ctx context.Context, clientID uuid.UUID, lead *store.Lead, conversationID uuid.UUID) error {
	return c.controller().Resume(ctx, clientID, lead, conversationID)
}

func (c *Classifier) controller() *Controller {
	return &Controller{DB: c.DB, Locker: c.locker(), TakeoverHours: c.TakeoverHours}
}

func (c *Classifier) sendOwnerReply(ctx context.Context, number *store.Number, body string) error {
	if c.Sender == nil {
		return fmt.Errorf("sender is not configured")
	}
	if number.OwnerPhone == nil || strings.TrimSpace(*number.OwnerPhone) == "" {
		return fmt.Errorf("owner phone is not configured")
	}
	if c.Keyring == nil {
		return fmt.Errorf("keyring is not configured")
	}

	token, err := store.GetSecret(ctx, c.DB.Pool, c.Keyring, number.ClientID, store.SecretWAToken)
	if err != nil {
		return fmt.Errorf("get whatsapp token: %w", err)
	}
	_, err = c.Sender.SendText(ctx,
		wa.Credentials{PhoneNumberID: number.PhoneNumberID, Token: token},
		*number.OwnerPhone, body)
	if err != nil {
		return fmt.Errorf("send whatsapp reply: %w", err)
	}
	return nil
}

func parseCommand(text string) (string, string, bool) {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) < 2 {
		return "", "", false
	}

	command := strings.ToLower(fields[0])
	if command != "/pause" && command != "/resume" {
		return "", "", false
	}

	phone := digitsOnly(strings.Join(fields[1:], ""))
	if phone == "" {
		return "", "", false
	}
	return strings.TrimPrefix(command, "/"), phone, true
}

func digitsOnly(value string) string {
	var builder strings.Builder
	for _, r := range value {
		if r >= '0' && r <= '9' {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

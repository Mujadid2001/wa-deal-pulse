package brief

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/Mujadid2001/wa-deal-pulse/internal/wa"
)

const (
	defaultTemplateBrief = "daily_brief"
	templateLanguage     = "en"
	briefWindow          = 24 * time.Hour
)

type Worker struct {
	DB              *store.DB
	Keyring         *crypto.Keyring
	Sender          wa.Sender
	Clock           clock.Clock
	Enqueuer        jobs.Enqueuer
	WATemplateBrief string
}

func (w *Worker) SendBrief(ctx context.Context, job jobs.SendBrief, _ jobs.Meta) error {
	if err := w.validate(); err != nil {
		return err
	}

	client, err := store.GetClient(ctx, w.DB.Pool, job.ClientID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("brief: load client: %w", err)
	}

	numbers, err := store.ListNumbersByClient(ctx, w.DB.Pool, client.ID)
	if err != nil {
		return fmt.Errorf("brief: list numbers: %w", err)
	}

	recipients := make([]store.Number, 0, len(numbers))
	for _, number := range numbers {
		if strings.TrimSpace(derefString(number.OwnerPhone)) == "" {
			continue
		}
		recipients = append(recipients, number)
	}
	if len(recipients) == 0 {
		return nil
	}

	now := w.now()
	stats, err := store.GetBriefStats(ctx, w.DB.Pool, client.ID, now.Add(-briefWindow))
	if err != nil {
		return fmt.Errorf("brief: load stats: %w", err)
	}
	text, params := BuildBrief(client.Name, stats)

	token, err := store.GetSecret(ctx, w.DB.Pool, w.Keyring, client.ID, store.SecretWAToken)
	if err != nil {
		return fmt.Errorf("brief: get whatsapp token: %w", err)
	}

	template := strings.TrimSpace(w.WATemplateBrief)
	if template == "" {
		template = defaultTemplateBrief
	}

	for _, number := range recipients {
		ownerPhone := strings.TrimSpace(derefString(number.OwnerPhone))
		creds := wa.Credentials{PhoneNumberID: number.PhoneNumberID, Token: token}
		if withinOwnerWindow(number.OwnerLastInboundAt, now) {
			if _, err := w.Sender.SendText(ctx, creds, ownerPhone, text); err != nil {
				return fmt.Errorf("brief: send text: %w", err)
			}
			continue
		}
		if _, err := w.Sender.SendTemplate(
			ctx, creds, ownerPhone, template, templateLanguage, params,
		); err != nil {
			return fmt.Errorf("brief: send template: %w", err)
		}
	}
	return nil
}

func (w *Worker) validate() error {
	if w == nil || w.DB == nil || w.DB.Pool == nil {
		return fmt.Errorf("brief: worker database is not configured")
	}
	if w.Sender == nil {
		return fmt.Errorf("brief: sender is not configured")
	}
	if w.Keyring == nil {
		return fmt.Errorf("brief: keyring is not configured")
	}
	return nil
}

func (w *Worker) now() time.Time {
	if w.Clock == nil {
		return clock.RealClock{}.Now()
	}
	return w.Clock.Now()
}

func withinOwnerWindow(at *time.Time, now time.Time) bool {
	if at == nil {
		return false
	}
	return now.Sub(*at) <= briefWindow
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

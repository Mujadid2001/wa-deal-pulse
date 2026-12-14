package followup

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/llm"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/Mujadid2001/wa-deal-pulse/internal/wa"
	"github.com/jackc/pgx/v5"
)

const llmCallTimeout = 4 * time.Second

func (w *Worker) deliver(
	ctx context.Context,
	state *workerState,
	now time.Time,
	token string,
) (string, string, string, bool, error) {
	credentials := wa.Credentials{PhoneNumberID: state.number.PhoneNumberID, Token: token}
	if state.conv.WindowExpiresAt != nil && now.Before(*state.conv.WindowExpiresAt) {
		text, err := w.composeText(ctx, state)
		if err != nil {
			text = fallbackText(state.lead)
		}
		locked, err := w.recheckLock(ctx, state)
		if err != nil || locked {
			return "", "", "", locked, err
		}
		messageID, err := w.Sender.SendText(ctx, credentials, state.lead.Phone, text)
		return messageID, text, "text", false, err
	}

	params := []string{displayName(state.lead), displayService(state.lead)}
	locked, err := w.recheckLock(ctx, state)
	if err != nil || locked {
		return "", "", "", locked, err
	}
	name := w.templateName()
	messageID, err := w.Sender.SendTemplate(ctx, credentials, state.lead.Phone, name, templateLanguage, params)
	return messageID, name, "template", false, err
}

func (w *Worker) recordSent(
	ctx context.Context,
	state *workerState,
	job jobs.FollowUp,
	now time.Time,
	messageID, body, msgType string,
) error {
	status := store.LeadFollowUpSent
	if job.FollowUpKind == FollowUpFinal {
		status = store.LeadCold
	}

	return w.DB.WithTx(ctx, func(tx pgx.Tx) error {
		if _, _, err := store.InsertMessage(ctx, tx, state.lead.ClientID, store.Message{
			ConversationID: state.conv.ID,
			Direction:      "out",
			SenderType:     "ai",
			MsgType:        msgType,
			Body:           body,
			WAMessageID:    &messageID,
			CreatedAt:      now,
		}); err != nil {
			return fmt.Errorf("followup: insert outbound message: %w", err)
		}
		if err := store.MarkFollowUpSent(ctx, tx, state.lead.ClientID, state.row.ID); err != nil {
			return fmt.Errorf("followup: mark sent: %w", err)
		}
		if err := store.SetLeadStatus(ctx, tx, state.lead.ClientID, state.lead.ID, status); err != nil {
			return fmt.Errorf("followup: set lead status: %w", err)
		}
		if w.Enqueuer != nil {
			if err := w.Enqueuer.EnqueueTx(ctx, tx, jobs.SyncLead{
				ClientID: state.lead.ClientID,
				LeadID:   state.lead.ID,
			}); err != nil {
				return fmt.Errorf("followup: enqueue sync: %w", err)
			}
		}
		return nil
	})
}

func (w *Worker) composeText(ctx context.Context, state *workerState) (string, error) {
	if w.Provider == nil {
		return "", fmt.Errorf("followup: provider is not configured")
	}
	apiKey, err := store.GetSecret(ctx, w.DB.Pool, w.Keyring, state.lead.ClientID, store.SecretLLMKey)
	if err != nil {
		return "", fmt.Errorf("followup: get llm key: %w", err)
	}
	knowledge, err := store.GetKnowledgeBase(ctx, w.DB.Pool, state.lead.ClientID)
	if err != nil {
		return "", fmt.Errorf("followup: load knowledge base: %w", err)
	}
	messages, err := store.ListRecentMessages(ctx, w.DB.Pool, state.lead.ClientID, state.conv.ID, 12)
	if err != nil {
		return "", fmt.Errorf("followup: load recent messages: %w", err)
	}

	callCtx, cancel := context.WithTimeout(ctx, llmCallTimeout)
	response, err := w.Provider.Converse(callCtx, apiKey, llm.Request{
		Model: w.Model,
		Business: llm.BusinessContext{
			Name:        state.client.Name,
			FAQ:         knowledge.FAQ,
			Pricing:     knowledge.Pricing,
			Services:    knowledge.Services,
			Tone:        knowledge.Tone,
			BookingLink: knowledge.BookingLink,
			Hours:       string(state.client.BusinessHours),
		},
		Lead: llm.LeadFields{
			Name:          textValue(state.lead.Name),
			ServiceNeeded: textValue(state.lead.ServiceNeeded),
			Budget:        textValue(state.lead.Budget),
			Urgency:       textValue(state.lead.Urgency),
		},
		History: historyFromMessages(messages),
		Purpose: "followup",
	})
	cancel()
	if err != nil {
		return "", err
	}
	reply := strings.TrimSpace(response.Reply)
	if reply == "" {
		return "", fmt.Errorf("followup: llm returned an empty reply")
	}
	return reply, nil
}

func (w *Worker) recheckLock(ctx context.Context, state *workerState) (bool, error) {
	if w.Locker == nil {
		return false, nil
	}
	locked, err := w.Locker.IsLocked(ctx, state.lead.ClientID, state.conv.ID)
	if err != nil {
		return false, fmt.Errorf("followup: re-check takeover lock: %w", err)
	}
	return locked, nil
}

func (w *Worker) now() time.Time {
	if w.Clock == nil {
		return clock.RealClock{}.Now()
	}
	return w.Clock.Now()
}

func (w *Worker) templateName() string {
	name := strings.TrimSpace(w.WATemplateFollowup)
	if name == "" {
		return defaultTemplateName
	}
	return name
}

func parseBusinessHours(raw json.RawMessage) (BusinessHours, error) {
	var hours BusinessHours
	if len(bytes.TrimSpace(raw)) == 0 {
		return hours, nil
	}
	if err := json.Unmarshal(raw, &hours); err != nil {
		return BusinessHours{}, fmt.Errorf("followup: decode business hours: %w", err)
	}
	return hours, nil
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

func fallbackText(lead *store.Lead) string {
	return fmt.Sprintf(
		"Hi %s, just checking in about %s. Happy to help whenever you are ready.",
		displayName(lead), displayService(lead),
	)
}

func displayName(lead *store.Lead) string {
	if name := textValue(lead.Name); name != "" {
		return name
	}
	return "there"
}

func displayService(lead *store.Lead) string {
	if service := textValue(lead.ServiceNeeded); service != "" {
		return service
	}
	return "your enquiry"
}

func textValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

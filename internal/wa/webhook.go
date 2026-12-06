package wa

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type EventKind string

const (
	EventInbound EventKind = "inbound"
	EventEcho    EventKind = "echo"
	EventStatus  EventKind = "status"
)

type Event struct {
	Kind          EventKind
	PhoneNumberID string
	WAMessageID   string
	From          string
	To            string
	ContactName   string
	Type          string
	Text          string
	Timestamp     time.Time
	Status        string
}

func VerifySignature(appSecret string, body []byte, header string) bool {
	const prefix = "sha256="

	if !strings.HasPrefix(header, prefix) {
		return false
	}

	provided, err := hex.DecodeString(strings.TrimPrefix(header, prefix))
	if err != nil || len(provided) == 0 {
		return false
	}

	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write(body)
	expected := mac.Sum(nil)

	return hmac.Equal(expected, provided)
}

type webhookPayload struct {
	Entry []webhookEntry `json:"entry"`
}

type webhookEntry struct {
	Changes []webhookChange `json:"changes"`
}

type webhookChange struct {
	Field string       `json:"field"`
	Value webhookValue `json:"value"`
}

type webhookValue struct {
	Metadata struct {
		PhoneNumberID string `json:"phone_number_id"`
	} `json:"metadata"`
	Contacts []struct {
		Profile struct {
			Name string `json:"name"`
		} `json:"profile"`
		WAID string `json:"wa_id"`
	} `json:"contacts"`
	Messages      []webhookMessage `json:"messages"`
	Statuses      []webhookStatus  `json:"statuses"`
	MessageEchoes []webhookEcho    `json:"message_echoes"`
}

type webhookMessage struct {
	ID        string `json:"id"`
	From      string `json:"from"`
	Timestamp string `json:"timestamp"`
	Type      string `json:"type"`
	Text      struct {
		Body string `json:"body"`
	} `json:"text"`
}

type webhookStatus struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	RecipientID string `json:"recipient_id"`
	Timestamp   string `json:"timestamp"`
}

type webhookEcho struct {
	ID        string `json:"id"`
	From      string `json:"from"`
	To        string `json:"to"`
	Timestamp string `json:"timestamp"`
	Type      string `json:"type"`
	Text      struct {
		Body string `json:"body"`
	} `json:"text"`
}

func ParseWebhook(body []byte) ([]Event, error) {
	var payload webhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("parse webhook payload: %w", err)
	}

	events := make([]Event, 0)
	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			switch change.Field {
			case "messages":
				parsed, err := parseMessages(change.Value)
				if err != nil {
					return nil, err
				}
				events = append(events, parsed...)
			case "smb_message_echoes":
				parsed, err := parseEcho(change.Value)
				if err != nil {
					return nil, err
				}
				events = append(events, parsed...)
			}
		}
	}

	return events, nil
}

func parseMessages(value webhookValue) ([]Event, error) {
	contactNames := make(map[string]string, len(value.Contacts))
	for _, contact := range value.Contacts {
		contactNames[contact.WAID] = contact.Profile.Name
	}

	events := make([]Event, 0, len(value.Messages)+len(value.Statuses))
	for _, message := range value.Messages {
		timestamp, err := parseUnixTimestamp(message.Timestamp)
		if err != nil {
			return nil, err
		}

		eventType := normalizeType(message.Type)
		event := Event{
			Kind:          EventInbound,
			PhoneNumberID: value.Metadata.PhoneNumberID,
			WAMessageID:   message.ID,
			From:          message.From,
			ContactName:   contactNames[message.From],
			Type:          eventType,
			Timestamp:     timestamp,
		}
		if eventType == "text" {
			event.Text = message.Text.Body
		}
		events = append(events, event)
	}

	for _, status := range value.Statuses {
		timestamp, err := parseUnixTimestamp(status.Timestamp)
		if err != nil {
			return nil, err
		}

		events = append(events, Event{
			Kind:          EventStatus,
			PhoneNumberID: value.Metadata.PhoneNumberID,
			WAMessageID:   status.ID,
			To:            status.RecipientID,
			Timestamp:     timestamp,
			Status:        status.Status,
		})
	}

	return events, nil
}

func parseEcho(value webhookValue) ([]Event, error) {
	events := make([]Event, 0, len(value.MessageEchoes))
	for _, echo := range value.MessageEchoes {
		timestamp, err := parseUnixTimestamp(echo.Timestamp)
		if err != nil {
			return nil, err
		}

		eventType := normalizeType(echo.Type)
		event := Event{
			Kind:          EventEcho,
			PhoneNumberID: value.Metadata.PhoneNumberID,
			WAMessageID:   echo.ID,
			From:          echo.From,
			To:            echo.To,
			Type:          eventType,
			Timestamp:     timestamp,
		}
		if eventType == "text" {
			event.Text = echo.Text.Body
		}
		events = append(events, event)
	}

	return events, nil
}

func normalizeType(raw string) string {
	switch raw {
	case "text", "image", "audio", "video", "document", "button", "interactive":
		return raw
	default:
		return "other"
	}
}

func parseUnixTimestamp(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, nil
	}
	seconds, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse timestamp %q: %w", raw, err)
	}
	return time.Unix(seconds, 0).UTC(), nil
}

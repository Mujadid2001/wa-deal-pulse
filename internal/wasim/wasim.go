package wasim

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const defaultDisplayPhone = "923000000002"

type Inbound struct {
	PhoneNumberID string
	DisplayPhone  string
	From          string
	Name          string
	Text          string
	WAMessageID   string
	Timestamp     time.Time
}

type Echo struct {
	PhoneNumberID string
	DisplayPhone  string
	From          string
	To            string
	Text          string
	WAMessageID   string
	Timestamp     time.Time
}

func InboundPayload(in Inbound) ([]byte, error) {
	if err := validateCommon(in.PhoneNumberID, in.From, in.Text); err != nil {
		return nil, err
	}
	id, err := messageID(in.WAMessageID)
	if err != nil {
		return nil, err
	}
	if in.Timestamp.IsZero() {
		in.Timestamp = time.Now().UTC()
	}
	display := in.DisplayPhone
	if display == "" {
		display = defaultDisplayPhone
	}

	payload := map[string]any{
		"object": "whatsapp_business_account",
		"entry": []any{
			map[string]any{
				"id": "102290129340398",
				"changes": []any{
					map[string]any{
						"field": "messages",
						"value": map[string]any{
							"messaging_product": "whatsapp",
							"metadata": map[string]any{
								"display_phone_number": display,
								"phone_number_id":      in.PhoneNumberID,
							},
							"contacts": []any{
								map[string]any{
									"profile": map[string]any{"name": in.Name},
									"wa_id":   in.From,
								},
							},
							"messages": []any{
								map[string]any{
									"from":      in.From,
									"id":        id,
									"timestamp": strconv.FormatInt(in.Timestamp.Unix(), 10),
									"type":      "text",
									"text":      map[string]any{"body": in.Text},
								},
							},
						},
					},
				},
			},
		},
	}
	return json.Marshal(payload)
}

func EchoPayload(echo Echo) ([]byte, error) {
	if err := validateCommon(echo.PhoneNumberID, echo.To, echo.Text); err != nil {
		return nil, err
	}
	if strings.TrimSpace(echo.From) == "" {
		return nil, fmt.Errorf("wasim: echo from phone is required")
	}
	id, err := messageID(echo.WAMessageID)
	if err != nil {
		return nil, err
	}
	if echo.Timestamp.IsZero() {
		echo.Timestamp = time.Now().UTC()
	}
	display := echo.DisplayPhone
	if display == "" {
		display = echo.From
	}

	payload := map[string]any{
		"object": "whatsapp_business_account",
		"entry": []any{
			map[string]any{
				"id": "102290129340398",
				"changes": []any{
					map[string]any{
						"field": "smb_message_echoes",
						"value": map[string]any{
							"messaging_product": "whatsapp",
							"metadata": map[string]any{
								"display_phone_number": display,
								"phone_number_id":      echo.PhoneNumberID,
							},
							"message_echoes": []any{
								map[string]any{
									"from":      echo.From,
									"to":        echo.To,
									"id":        id,
									"timestamp": strconv.FormatInt(echo.Timestamp.Unix(), 10),
									"type":      "text",
									"text":      map[string]any{"body": echo.Text},
								},
							},
						},
					},
				},
			},
		},
	}
	return json.Marshal(payload)
}

func Sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func NewMessageID() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("wasim: generate message id: %w", err)
	}
	return "wamid.sim." + hex.EncodeToString(buf), nil
}

func validateCommon(phoneNumberID, party, text string) error {
	if strings.TrimSpace(phoneNumberID) == "" {
		return fmt.Errorf("wasim: phone number id is required")
	}
	if strings.TrimSpace(party) == "" {
		return fmt.Errorf("wasim: phone is required")
	}
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("wasim: text is required")
	}
	return nil
}

func messageID(id string) (string, error) {
	if id = strings.TrimSpace(id); id != "" {
		return id, nil
	}
	return NewMessageID()
}

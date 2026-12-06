package wa

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"reflect"
	"testing"
	"time"
)

func signBody(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestVerifySignatureValid(t *testing.T) {
	secret := "app-secret"
	body := []byte(`{"hello":"world"}`)

	if !VerifySignature(secret, body, signBody(secret, body)) {
		t.Fatal("valid signature rejected")
	}
}

func TestVerifySignatureInvalid(t *testing.T) {
	secret := "app-secret"
	body := []byte(`{"hello":"world"}`)
	header := signBody(secret, body)

	if VerifySignature("wrong-secret", body, header) {
		t.Fatal("signature with wrong secret accepted")
	}
	if VerifySignature(secret, []byte(`{"hello":"tampered"}`), header) {
		t.Fatal("signature for different body accepted")
	}
}

func TestVerifySignatureMalformedHeader(t *testing.T) {
	secret := "app-secret"
	body := []byte(`{}`)

	cases := []string{
		"",
		"sha256=",
		"sha256=not-hex",
		"sha1=abcdef",
		"abcdef",
		"sha256=" + hex.EncodeToString([]byte("too-short")),
	}

	for _, header := range cases {
		if VerifySignature(secret, body, header) {
			t.Errorf("malformed header %q accepted", header)
		}
	}
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()

	body, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return body
}

func TestParseWebhookFixtures(t *testing.T) {
	phoneNumberID := "123456789012345"

	cases := []struct {
		name   string
		file   string
		events []Event
	}{
		{
			name: "inbound text",
			file: "inbound_text.json",
			events: []Event{
				{
					Kind:          EventInbound,
					PhoneNumberID: phoneNumberID,
					WAMessageID:   "wamid.HBgLMTU1NTAwMDExMTEVAgASGBQzQkQ0NkQ1RkQxQjM4RjY5QTESEA==",
					From:          "15550001111",
					ContactName:   "Alice",
					Type:          "text",
					Text:          "Hi, I need a quote for a bathroom remodel",
					Timestamp:     time.Unix(1700000000, 0).UTC(),
				},
			},
		},
		{
			name: "inbound image",
			file: "inbound_image.json",
			events: []Event{
				{
					Kind:          EventInbound,
					PhoneNumberID: phoneNumberID,
					WAMessageID:   "wamid.HBgLMTU1NTAwMDIyMjIVAgASGBQzRUIyRTUxQjNEMkY0QTdCMTISEA==",
					From:          "15550002222",
					ContactName:   "Bob",
					Type:          "image",
					Timestamp:     time.Unix(1700000100, 0).UTC(),
				},
			},
		},
		{
			name: "status delivered",
			file: "status_delivered.json",
			events: []Event{
				{
					Kind:          EventStatus,
					PhoneNumberID: phoneNumberID,
					WAMessageID:   "wamid.HBgLMTU1NTAwMDExMTEVAgASGBQzQkQ0NkQ1RkQxQjM4RjY5QTESEA==",
					To:            "15550001111",
					Timestamp:     time.Unix(1700000200, 0).UTC(),
					Status:        "delivered",
				},
			},
		},
		{
			name: "echo text",
			file: "echo_text.json",
			events: []Event{
				{
					Kind:          EventEcho,
					PhoneNumberID: phoneNumberID,
					WAMessageID:   "wamid.HBgLMTU1NTEyMzQ1NjcVAgASGBQzQUI0RDVFMkYzQjE2QzdEMzhEEA==",
					From:          "15551234567",
					To:            "15550001111",
					Type:          "text",
					Text:          "On it, I will send the quote shortly.",
					Timestamp:     time.Unix(1700000300, 0).UTC(),
				},
			},
		},
		{
			name: "multiple messages",
			file: "multiple_messages.json",
			events: []Event{
				{
					Kind:          EventInbound,
					PhoneNumberID: phoneNumberID,
					WAMessageID:   "wamid.multi.001",
					From:          "15550003333",
					ContactName:   "Carol",
					Type:          "text",
					Text:          "How much for a kitchen?",
					Timestamp:     time.Unix(1700000400, 0).UTC(),
				},
				{
					Kind:          EventInbound,
					PhoneNumberID: phoneNumberID,
					WAMessageID:   "wamid.multi.002",
					From:          "15550004444",
					ContactName:   "Dave",
					Type:          "audio",
					Timestamp:     time.Unix(1700000401, 0).UTC(),
				},
			},
		},
		{
			name:   "unknown field",
			file:   "unknown_field.json",
			events: []Event{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			events, err := ParseWebhook(readFixture(t, tc.file))
			if err != nil {
				t.Fatalf("ParseWebhook: %v", err)
			}
			if !reflect.DeepEqual(events, tc.events) {
				t.Fatalf("events = %#v, want %#v", events, tc.events)
			}
		})
	}
}

func TestParseWebhookInvalidJSON(t *testing.T) {
	if _, err := ParseWebhook([]byte(`{"entry":`)); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

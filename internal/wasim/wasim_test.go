package wasim

import (
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/wa"
)

func TestInboundPayloadRoundTripAndSignature(t *testing.T) {
	at := time.Unix(1700000000, 0).UTC()
	body, err := InboundPayload(Inbound{
		PhoneNumberID: "100000000000001",
		From:          "923001111111",
		Name:          "Ayesha",
		Text:          "I want to buy a 2-bed apartment",
		WAMessageID:   "wamid.test.1",
		Timestamp:     at,
	})
	if err != nil {
		t.Fatalf("build inbound payload: %v", err)
	}

	signature := Sign("demo-secret", body)
	if !wa.VerifySignature("demo-secret", body, signature) {
		t.Fatal("signature did not verify")
	}
	if wa.VerifySignature("wrong-secret", body, signature) {
		t.Fatal("signature verified with wrong secret")
	}

	events, err := wa.ParseWebhook(body)
	if err != nil {
		t.Fatalf("parse inbound payload: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	event := events[0]
	if event.Kind != wa.EventInbound || event.PhoneNumberID != "100000000000001" ||
		event.From != "923001111111" || event.ContactName != "Ayesha" ||
		event.Text != "I want to buy a 2-bed apartment" || event.WAMessageID != "wamid.test.1" ||
		!event.Timestamp.Equal(at) {
		t.Fatalf("event = %+v", event)
	}
}

func TestEchoPayloadRoundTrip(t *testing.T) {
	at := time.Unix(1700000300, 0).UTC()
	body, err := EchoPayload(Echo{
		PhoneNumberID: "100000000000001",
		From:          "923000000002",
		To:            "923001111111",
		Text:          "I will handle this lead.",
		WAMessageID:   "wamid.test.echo.1",
		Timestamp:     at,
	})
	if err != nil {
		t.Fatalf("build echo payload: %v", err)
	}

	events, err := wa.ParseWebhook(body)
	if err != nil {
		t.Fatalf("parse echo payload: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	event := events[0]
	if event.Kind != wa.EventEcho || event.To != "923001111111" ||
		event.From != "923000000002" || event.Text != "I will handle this lead." ||
		event.WAMessageID != "wamid.test.echo.1" || !event.Timestamp.Equal(at) {
		t.Fatalf("event = %+v", event)
	}
}

func TestPayloadBuildersGenerateUniqueIDs(t *testing.T) {
	first, err := InboundPayload(Inbound{
		PhoneNumberID: "100000000000001",
		From:          "923001111111",
		Text:          "hello",
	})
	if err != nil {
		t.Fatalf("first payload: %v", err)
	}
	second, err := InboundPayload(Inbound{
		PhoneNumberID: "100000000000001",
		From:          "923001111111",
		Text:          "hello",
	})
	if err != nil {
		t.Fatalf("second payload: %v", err)
	}

	firstEvents, err := wa.ParseWebhook(first)
	if err != nil {
		t.Fatalf("parse first: %v", err)
	}
	secondEvents, err := wa.ParseWebhook(second)
	if err != nil {
		t.Fatalf("parse second: %v", err)
	}
	if firstEvents[0].WAMessageID == secondEvents[0].WAMessageID {
		t.Fatal("generated message ids are equal")
	}
}

func TestPayloadBuilderValidation(t *testing.T) {
	if _, err := InboundPayload(Inbound{From: "1", Text: "hi"}); err == nil {
		t.Fatal("missing phone number id was accepted")
	}
	if _, err := InboundPayload(Inbound{PhoneNumberID: "1", Text: "hi"}); err == nil {
		t.Fatal("missing from was accepted")
	}
	if _, err := InboundPayload(Inbound{PhoneNumberID: "1", From: "2"}); err == nil {
		t.Fatal("missing text was accepted")
	}
	if _, err := EchoPayload(Echo{PhoneNumberID: "1", To: "2", Text: "hi"}); err == nil {
		t.Fatal("missing echo from was accepted")
	}
	if _, err := EchoPayload(Echo{PhoneNumberID: "1", From: "3", Text: "hi"}); err == nil {
		t.Fatal("missing echo to was accepted")
	}
}

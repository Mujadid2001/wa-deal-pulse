package llm

import (
	"context"
	"strings"
	"testing"
)

func TestFakeProviderWalkThroughToOfferSlot(t *testing.T) {
	provider := FakeProvider{}
	business := BusinessContext{
		Name:        "Acme",
		Services:    "website design, SEO",
		Pricing:     "Websites start at $500.",
		BookingLink: "https://cal.example/acme",
	}
	history := []Message{{Role: "lead", Text: "Hi"}}

	response := fakeConverse(t, provider, Request{Business: business, History: history, Purpose: "reply"})
	if response.NextAction != nextAskQuestion || !strings.Contains(response.Reply, "service") {
		t.Fatalf("first response = %+v", response)
	}

	history = append(history,
		Message{Role: "assistant", Text: response.Reply},
		Message{Role: "lead", Text: "I need a website"},
	)
	response = fakeConverse(t, provider, Request{Business: business, History: history, Purpose: "reply"})
	if response.NextAction != nextAskQuestion || !strings.Contains(response.Reply, "budget") {
		t.Fatalf("second response = %+v", response)
	}
	if response.Extraction.ServiceNeeded == "" {
		t.Fatal("service was not extracted")
	}

	history = append(history,
		Message{Role: "assistant", Text: response.Reply},
		Message{Role: "lead", Text: "My budget is 500"},
	)
	response = fakeConverse(t, provider, Request{Business: business, History: history, Purpose: "reply"})
	if response.NextAction != nextAskQuestion || !strings.Contains(response.Reply, "started") {
		t.Fatalf("third response = %+v", response)
	}
	if response.Extraction.Budget != "500" {
		t.Fatalf("budget = %q, want 500", response.Extraction.Budget)
	}

	history = append(history,
		Message{Role: "assistant", Text: response.Reply},
		Message{Role: "lead", Text: "Next month"},
	)
	response = fakeConverse(t, provider, Request{Business: business, History: history, Purpose: "reply"})
	if response.NextAction != nextOfferSlot || !strings.Contains(response.Reply, business.BookingLink) {
		t.Fatalf("final response = %+v", response)
	}
	if response.Extraction.Timeline == "" {
		t.Fatal("timeline was not extracted")
	}
}

func TestFakeProviderAnswersPriceFromPricing(t *testing.T) {
	provider := FakeProvider{}
	response := fakeConverse(t, provider, Request{
		Business: BusinessContext{Pricing: "Websites start at $500."},
		History:  []Message{{Role: "lead", Text: "How much does it cost?"}},
		Purpose:  "reply",
	})

	if response.NextAction != nextAnswer {
		t.Fatalf("next action = %q", response.NextAction)
	}
	if !strings.Contains(response.Reply, "Websites start at $500.") {
		t.Fatalf("reply = %q", response.Reply)
	}
}

func TestFakeProviderExtractsUrgency(t *testing.T) {
	provider := FakeProvider{}
	response := fakeConverse(t, provider, Request{
		History: []Message{{Role: "lead", Text: "I need this ASAP"}},
		Purpose: "reply",
	})

	if response.Extraction.Urgency != urgencyHigh {
		t.Fatalf("urgency = %q, want high", response.Extraction.Urgency)
	}
}

func TestFakeProviderConfirmsBooking(t *testing.T) {
	provider := FakeProvider{}
	response := fakeConverse(t, provider, Request{
		History: []Message{{Role: "lead", Text: "Yes book it"}},
		Purpose: "reply",
	})

	if response.NextAction != nextBookingConfirmed {
		t.Fatalf("next action = %q", response.NextAction)
	}
}

func TestFakeProviderFollowUp(t *testing.T) {
	provider := FakeProvider{}
	response := fakeConverse(t, provider, Request{
		History: []Message{{Role: "lead", Text: "I need website design"}},
		Purpose: "followup",
	})

	if response.NextAction != nextAskQuestion {
		t.Fatalf("next action = %q", response.NextAction)
	}
	if !strings.Contains(response.Reply, "following up") {
		t.Fatalf("reply = %q", response.Reply)
	}
}

func TestFakeProviderRespectsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := (FakeProvider{}).Converse(ctx, "", Request{}); err == nil {
		t.Fatal("expected context error")
	}
}

func TestNewFakeProvider(t *testing.T) {
	var provider Provider = NewFakeProvider()
	response, err := provider.Converse(context.Background(), "", Request{
		History: []Message{{Role: "lead", Text: "Hi"}},
	})
	if err != nil {
		t.Fatalf("converse: %v", err)
	}
	if response.NextAction != nextAskQuestion {
		t.Fatalf("next action = %q", response.NextAction)
	}
}

func fakeConverse(t *testing.T, provider FakeProvider, request Request) Response {
	t.Helper()
	response, err := provider.Converse(context.Background(), "", request)
	if err != nil {
		t.Fatalf("converse: %v", err)
	}
	return response
}

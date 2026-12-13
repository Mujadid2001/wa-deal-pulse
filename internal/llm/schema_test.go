package llm

import (
	"strings"
	"testing"
)

func TestValidateNormalizesAndClamps(t *testing.T) {
	response := &Response{
		Reply: "  Hello there  ",
		Extraction: Extraction{
			Name:          "  Ali ",
			ServiceNeeded: " website ",
			Budget:        " 500 ",
			Urgency:       " HIGH ",
			Timeline:      " next month ",
		},
		NextAction: " ANSWER ",
		Confidence: 1.5,
	}

	if err := Validate(response); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if response.Reply != "Hello there" || response.NextAction != nextAnswer {
		t.Fatalf("normalized response = %+v", response)
	}
	if response.Extraction.Name != "Ali" || response.Extraction.ServiceNeeded != "website" ||
		response.Extraction.Budget != "500" || response.Extraction.Timeline != "next month" {
		t.Fatalf("normalized extraction = %+v", response.Extraction)
	}
	if response.Extraction.Urgency != urgencyHigh {
		t.Fatalf("urgency = %q", response.Extraction.Urgency)
	}
	if response.Confidence != 1 {
		t.Fatalf("confidence = %v, want 1", response.Confidence)
	}

	response.Confidence = -0.5
	if err := Validate(response); err != nil {
		t.Fatalf("validate negative confidence: %v", err)
	}
	if response.Confidence != 0 {
		t.Fatalf("confidence = %v, want 0", response.Confidence)
	}
}

func TestValidateAcceptsEveryNextActionAndEmptyUrgency(t *testing.T) {
	for _, action := range []string{nextAskQuestion, nextAnswer, nextOfferSlot, nextBookingConfirmed, nextEscalate} {
		response := &Response{Reply: "Hello", NextAction: action, Confidence: 0.5}
		if err := Validate(response); err != nil {
			t.Errorf("action %q rejected: %v", action, err)
		}
	}
}

func TestValidateRejectsBadResponses(t *testing.T) {
	tests := []struct {
		name     string
		response *Response
		want     string
	}{
		{name: "nil", response: nil, want: "nil"},
		{name: "empty reply", response: &Response{Reply: "   ", NextAction: nextAnswer}, want: "reply is empty"},
		{name: "long reply", response: &Response{Reply: strings.Repeat("a", 1001), NextAction: nextAnswer}, want: "exceeds"},
		{name: "bad next action", response: &Response{Reply: "Hello", NextAction: "shrug"}, want: "next_action"},
		{
			name:     "bad urgency",
			response: &Response{Reply: "Hello", NextAction: nextAnswer, Extraction: Extraction{Urgency: "critical"}},
			want:     "urgency",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := Validate(test.response)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want substring %q", err, test.want)
			}
		})
	}
}

func TestValidateAllowsExactlyMaxLength(t *testing.T) {
	response := &Response{Reply: strings.Repeat("a", 1000), NextAction: nextAnswer}
	if err := Validate(response); err != nil {
		t.Fatalf("validate max length: %v", err)
	}
}

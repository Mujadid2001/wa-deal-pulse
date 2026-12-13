package llm

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

const (
	nextAskQuestion      = "ask_question"
	nextAnswer           = "answer"
	nextOfferSlot        = "offer_slot"
	nextBookingConfirmed = "booking_confirmed"
	nextEscalate         = "escalate"

	urgencyLow    = "low"
	urgencyMedium = "medium"
	urgencyHigh   = "high"

	maxReplyLength = 1000
)

func Validate(response *Response) error {
	if response == nil {
		return fmt.Errorf("llm: response is nil")
	}

	response.Reply = strings.TrimSpace(response.Reply)
	if response.Reply == "" {
		return fmt.Errorf("llm: reply is empty")
	}
	if utf8.RuneCountInString(response.Reply) > maxReplyLength {
		return fmt.Errorf("llm: reply exceeds %d characters", maxReplyLength)
	}

	response.NextAction = strings.ToLower(strings.TrimSpace(response.NextAction))
	if !validNextAction(response.NextAction) {
		return fmt.Errorf("llm: invalid next_action %q", response.NextAction)
	}

	response.Extraction.Name = strings.TrimSpace(response.Extraction.Name)
	response.Extraction.ServiceNeeded = strings.TrimSpace(response.Extraction.ServiceNeeded)
	response.Extraction.Budget = strings.TrimSpace(response.Extraction.Budget)
	response.Extraction.Timeline = strings.TrimSpace(response.Extraction.Timeline)
	response.Extraction.Urgency = strings.ToLower(strings.TrimSpace(response.Extraction.Urgency))
	if response.Extraction.Urgency != "" && !validUrgency(response.Extraction.Urgency) {
		return fmt.Errorf("llm: invalid urgency %q", response.Extraction.Urgency)
	}

	if math.IsNaN(response.Confidence) || response.Confidence < 0 {
		response.Confidence = 0
	} else if response.Confidence > 1 {
		response.Confidence = 1
	}

	return nil
}

func validNextAction(action string) bool {
	switch action {
	case nextAskQuestion, nextAnswer, nextOfferSlot, nextBookingConfirmed, nextEscalate:
		return true
	default:
		return false
	}
}

func validUrgency(urgency string) bool {
	switch urgency {
	case urgencyLow, urgencyMedium, urgencyHigh:
		return true
	default:
		return false
	}
}

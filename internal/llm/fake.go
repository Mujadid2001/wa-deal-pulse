package llm

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

type FakeProvider struct{}

func NewFakeProvider() *FakeProvider {
	return &FakeProvider{}
}

func (FakeProvider) Converse(ctx context.Context, _ string, req Request) (Response, error) {
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}

	extraction := fakeExtraction(req)
	response := Response{Extraction: extraction, Confidence: 0.8}
	last := strings.ToLower(lastLeadText(req.History))

	if containsAny(last, "price", "pricing", "how much", "cost") {
		response.Reply, response.NextAction = priceAnswer(req.Business.Pricing)
		return response, nil
	}
	if containsAny(last, "yes book", "book", "confirm", "let's do it", "go ahead", "sign me up") {
		response.Reply = "Great — your booking is confirmed. We will send the details shortly."
		response.NextAction = nextBookingConfirmed
		return response, nil
	}
	if strings.EqualFold(strings.TrimSpace(req.Purpose), "followup") {
		fakeFollowUp(&response, req.Business)
		return response, nil
	}

	fakeNextQuestion(&response, req.Business)
	return response, nil
}

func fakeExtraction(req Request) Extraction {
	allText := allLeadText(req.History)
	lastText := lastLeadText(req.History)

	extraction := Extraction{
		Name:          strings.TrimSpace(req.Lead.Name),
		ServiceNeeded: strings.TrimSpace(req.Lead.ServiceNeeded),
		Budget:        strings.TrimSpace(req.Lead.Budget),
		Urgency:       strings.TrimSpace(req.Lead.Urgency),
	}
	if extraction.ServiceNeeded == "" {
		extraction.ServiceNeeded = detectService(req.Business.Services, allText, lastText)
	}
	if extraction.Budget == "" {
		extraction.Budget = detectBudget(allText)
	}
	if extraction.Timeline == "" {
		extraction.Timeline = detectTimeline(allText)
	}
	if extraction.Urgency == "" {
		extraction.Urgency = detectUrgency(allText)
	}
	return extraction
}

func fakeNextQuestion(response *Response, business BusinessContext) {
	switch {
	case response.Extraction.ServiceNeeded == "":
		response.Reply = "Happy to help! What service are you looking for?"
		response.NextAction = nextAskQuestion
	case response.Extraction.Budget == "":
		response.Reply = "Great. What budget are you working with?"
		response.NextAction = nextAskQuestion
	case response.Extraction.Timeline == "":
		response.Reply = "Got it. When would you like to get started?"
		response.NextAction = nextAskQuestion
	default:
		setOffer(response, business)
	}
}

func fakeFollowUp(response *Response, business BusinessContext) {
	if response.Extraction.ServiceNeeded == "" {
		response.Reply = "Just following up to see how we can help. What are you looking for?"
		response.NextAction = nextAskQuestion
		return
	}
	if response.Extraction.Budget == "" || response.Extraction.Timeline == "" {
		response.Reply = fmt.Sprintf(
			"Just following up about %s — is there anything I can help clarify?",
			response.Extraction.ServiceNeeded,
		)
		response.NextAction = nextAskQuestion
		return
	}
	setOffer(response, business)
}

func setOffer(response *Response, business BusinessContext) {
	if link := strings.TrimSpace(business.BookingLink); link != "" {
		response.Reply = "Perfect — let's book a quick call: " + link
	} else {
		response.Reply = "Perfect — would you like to book a quick call?"
	}
	response.NextAction = nextOfferSlot
}

func priceAnswer(pricing string) (string, string) {
	pricing = strings.TrimSpace(pricing)
	if pricing == "" {
		return "A team member will confirm pricing with you shortly.", nextEscalate
	}
	return "Here is our pricing: " + pricing, nextAnswer
}

func allLeadText(history []Message) string {
	var parts []string
	for _, message := range history {
		if strings.EqualFold(strings.TrimSpace(message.Role), "lead") {
			if text := strings.TrimSpace(message.Text); text != "" {
				parts = append(parts, text)
			}
		}
	}
	return strings.Join(parts, "\n")
}

func lastLeadText(history []Message) string {
	for i := len(history) - 1; i >= 0; i-- {
		if strings.EqualFold(strings.TrimSpace(history[i].Role), "lead") {
			return strings.TrimSpace(history[i].Text)
		}
	}
	return ""
}

func containsAny(text string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

var requestedServicePattern = regexp.MustCompile(
	`(?i)(?:i\s+(?:need|want)|we\s+(?:need|want)|looking for|need)\s+([^.!?]+)`,
)

func detectService(services, allText, lastText string) string {
	lowerAll := strings.ToLower(allText)
	for _, item := range strings.FieldsFunc(services, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n'
	}) {
		service := strings.TrimSpace(item)
		if service != "" && strings.Contains(lowerAll, strings.ToLower(service)) {
			return service
		}
	}

	if match := requestedServicePattern.FindStringSubmatch(allText); len(match) > 1 {
		if service := cleanService(match[1]); service != "" {
			return service
		}
	}

	if isBareService(lastText) {
		return cleanService(lastText)
	}
	return ""
}

func cleanService(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, " .,!?;:\"'")
	lower := strings.ToLower(value)
	for _, prefix := range []string{"a ", "an ", "the "} {
		if strings.HasPrefix(lower, prefix) {
			return strings.TrimSpace(value[len(prefix):])
		}
	}
	return value
}

func isBareService(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" || len(strings.Fields(text)) > 5 {
		return false
	}
	lower := strings.ToLower(text)
	if containsAny(lower, "hello", "hi", "hey", "price", "cost", "how much", "budget",
		"yes", "no", "confirm", "book", "urgent", "asap", "today", "tomorrow",
		"week", "month", "soon") {
		return false
	}
	return true
}

var budgetPattern = regexp.MustCompile(
	`(?i)(?:budget(?:\s*(?:is|of|around|about))?\s*[:=]?\s*|[$₹]|usd\s*|pkr\s*|rs\.?\s*)([0-9][0-9,]*(?:\s*(?:k|thousand|dollars|usd|pkr|rs))?)`,
)

func detectBudget(text string) string {
	lower := strings.ToLower(text)
	if !containsAny(lower, "budget", "$", "₹", "usd", "pkr", "dollars") {
		return ""
	}
	if match := budgetPattern.FindStringSubmatch(text); len(match) > 1 {
		return strings.TrimSpace(match[1])
	}
	return ""
}

var timelineKeywords = []string{
	"as soon as possible", "asap", "urgent", "today", "tomorrow",
	"this week", "next week", "this month", "next month", "within", "soon",
}

func detectTimeline(text string) string {
	lower := strings.ToLower(text)
	for _, keyword := range timelineKeywords {
		if strings.Contains(lower, keyword) {
			return keyword
		}
	}
	return ""
}

func detectUrgency(text string) string {
	lower := strings.ToLower(text)
	if containsAny(lower, "no rush", "whenever", "not urgent", "low priority") {
		return urgencyLow
	}
	if containsAny(lower, "urgent", "asap", "as soon as possible", "immediately") {
		return urgencyHigh
	}
	if containsAny(lower, "soon", "this week", "next week", "today", "tomorrow") {
		return urgencyMedium
	}
	return ""
}

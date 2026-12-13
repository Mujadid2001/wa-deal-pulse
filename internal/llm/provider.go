package llm

import (
	"context"
	"errors"
	"fmt"
)

var ErrBadResponse = errors.New("llm: bad response")

type HTTPError struct {
	Status int
}

func (e *HTTPError) Error() string {
	if e == nil {
		return "llm: http error"
	}
	return fmt.Sprintf("llm: http error: status %d", e.Status)
}

type Message struct {
	Role string
	Text string
}

type BusinessContext struct {
	Name                string
	FAQ                 string
	Pricing             string
	Services            string
	Tone                string
	BookingLink         string
	Hours               string
	QualifyingQuestions []string
}

type LeadFields struct {
	Name          string
	ServiceNeeded string
	Budget        string
	Urgency       string
}

type Request struct {
	Model    string
	Business BusinessContext
	Lead     LeadFields
	History  []Message
	Purpose  string
}

type Extraction struct {
	Name          string
	ServiceNeeded string
	Budget        string
	Urgency       string
	Timeline      string
}

type Response struct {
	Reply      string
	Extraction Extraction
	NextAction string
	Confidence float64
}

type Provider interface {
	Converse(ctx context.Context, apiKey string, req Request) (Response, error)
}

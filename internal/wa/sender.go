package wa

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	graphBaseURL       = "https://graph.facebook.com"
	maxResponseBytes   = 1 << 20
	defaultHTTPTimeout = 8 * time.Second
)

var retryDelays = []time.Duration{200 * time.Millisecond, 600 * time.Millisecond}

type Credentials struct {
	PhoneNumberID string
	Token         string
}

type Sender interface {
	SendText(ctx context.Context, c Credentials, to, body string) (waMessageID string, err error)
	SendTemplate(ctx context.Context, c Credentials, to, name, lang string, params []string) (string, error)
}

type APIError struct {
	Status    int
	Code      int
	Message   string
	Retryable bool
}

func (e *APIError) Error() string {
	return fmt.Sprintf("whatsapp api error: status=%d code=%d message=%s", e.Status, e.Code, e.Message)
}

type LiveSender struct {
	GraphVersion string
	Client       *http.Client

	baseURL string
}

func NewLiveSender(graphVersion string) *LiveSender {
	return &LiveSender{
		GraphVersion: graphVersion,
		Client:       &http.Client{Timeout: defaultHTTPTimeout},
		baseURL:      graphBaseURL,
	}
}

func (s *LiveSender) SendText(ctx context.Context, c Credentials, to, body string) (string, error) {
	payload := textPayload{
		MessagingProduct: "whatsapp",
		To:               normalizeRecipient(to),
		Type:             "text",
		Text:             textBody{Body: body},
	}
	return s.sendWithRetry(ctx, c, payload)
}

func (s *LiveSender) SendTemplate(
	ctx context.Context,
	c Credentials,
	to, name, lang string,
	params []string,
) (string, error) {
	parameters := make([]templateParameter, 0, len(params))
	for _, param := range params {
		parameters = append(parameters, templateParameter{Type: "text", Text: param})
	}

	payload := templatePayload{
		MessagingProduct: "whatsapp",
		To:               normalizeRecipient(to),
		Type:             "template",
		Template: template{
			Name:     name,
			Language: templateLanguage{Code: lang},
			Components: []templateComponent{{
				Type:       "body",
				Parameters: parameters,
			}},
		},
	}
	return s.sendWithRetry(ctx, c, payload)
}

func (s *LiveSender) sendWithRetry(ctx context.Context, c Credentials, payload any) (string, error) {
	for attempt := 0; ; attempt++ {
		id, err := s.sendOnce(ctx, c, payload)
		if err == nil {
			return id, nil
		}

		var apiErr *APIError
		if !errors.As(err, &apiErr) || !apiErr.Retryable || attempt >= len(retryDelays) {
			return "", err
		}
		if err := wait(ctx, retryDelays[attempt]); err != nil {
			return "", err
		}
	}
}

func (s *LiveSender) sendOnce(ctx context.Context, c Credentials, payload any) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode whatsapp request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint(c), bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create whatsapp request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("send whatsapp request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		apiErr := parseAPIError(resp)
		if c.Token != "" {
			apiErr.Message = strings.ReplaceAll(apiErr.Message, c.Token, "[redacted]")
		}
		return "", apiErr
	}

	var result sendResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&result); err != nil {
		return "", fmt.Errorf("decode whatsapp response: %w", err)
	}
	if len(result.Messages) == 0 || result.Messages[0].ID == "" {
		return "", fmt.Errorf("whatsapp response missing message id")
	}
	return result.Messages[0].ID, nil
}

func (s *LiveSender) endpoint(c Credentials) string {
	base := s.baseURL
	if base == "" {
		base = graphBaseURL
	}
	return strings.TrimRight(base, "/") + "/" +
		url.PathEscape(s.GraphVersion) + "/" +
		url.PathEscape(c.PhoneNumberID) + "/messages"
}

func (s *LiveSender) httpClient() *http.Client {
	if s.Client != nil {
		if s.Client.Timeout > 0 {
			return s.Client
		}
		client := *s.Client
		client.Timeout = defaultHTTPTimeout
		return &client
	}
	return &http.Client{Timeout: defaultHTTPTimeout}
}

func parseAPIError(resp *http.Response) *APIError {
	apiErr := &APIError{
		Status:    resp.StatusCode,
		Message:   http.StatusText(resp.StatusCode),
		Retryable: resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= http.StatusInternalServerError,
	}

	var payload errorResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&payload); err == nil {
		apiErr.Code = payload.Error.Code
		if payload.Error.Message != "" {
			apiErr.Message = payload.Error.Message
		}
	}
	return apiErr
}

func wait(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func normalizeRecipient(to string) string {
	return strings.TrimPrefix(to, "+")
}

type textPayload struct {
	MessagingProduct string   `json:"messaging_product"`
	To               string   `json:"to"`
	Type             string   `json:"type"`
	Text             textBody `json:"text"`
}

type textBody struct {
	Body string `json:"body"`
}

type templatePayload struct {
	MessagingProduct string   `json:"messaging_product"`
	To               string   `json:"to"`
	Type             string   `json:"type"`
	Template         template `json:"template"`
}

type template struct {
	Name       string              `json:"name"`
	Language   templateLanguage    `json:"language"`
	Components []templateComponent `json:"components"`
}

type templateLanguage struct {
	Code string `json:"code"`
}

type templateComponent struct {
	Type       string              `json:"type"`
	Parameters []templateParameter `json:"parameters"`
}

type templateParameter struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type sendResponse struct {
	Messages []struct {
		ID string `json:"id"`
	} `json:"messages"`
}

type errorResponse struct {
	Error struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func NewSender(mode, graphVersion string) Sender {
	if strings.EqualFold(strings.TrimSpace(mode), "fake") {
		return NewFakeSender()
	}
	return NewLiveSender(graphVersion)
}

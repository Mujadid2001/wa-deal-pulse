package wa

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type capturedRequest struct {
	path        string
	auth        string
	contentType string
	body        []byte
}

func newLiveTestSender(t *testing.T, handler http.HandlerFunc) *LiveSender {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	sender := NewLiveSender("v23.0")
	sender.Client = server.Client()
	sender.baseURL = server.URL
	return sender
}

func TestLiveSenderSendTextRequest(t *testing.T) {
	requests := make(chan capturedRequest, 1)
	sender := newLiveTestSender(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests <- capturedRequest{
			path:        r.URL.Path,
			auth:        r.Header.Get("Authorization"),
			contentType: r.Header.Get("Content-Type"),
			body:        body,
		}
		fmt.Fprint(w, `{"messages":[{"id":"wamid.OK"}]}`)
	})

	id, err := sender.SendText(
		context.Background(),
		Credentials{PhoneNumberID: "123456789", Token: "secret-token"},
		"+15551234567",
		"Hello there",
	)
	if err != nil {
		t.Fatalf("send text: %v", err)
	}
	if id != "wamid.OK" {
		t.Fatalf("id = %q, want wamid.OK", id)
	}

	got := <-requests
	if got.path != "/v23.0/123456789/messages" {
		t.Fatalf("path = %q", got.path)
	}
	if got.auth != "Bearer secret-token" {
		t.Fatalf("authorization = %q", got.auth)
	}
	if got.contentType != "application/json" {
		t.Fatalf("content type = %q", got.contentType)
	}

	var body struct {
		MessagingProduct string `json:"messaging_product"`
		To               string `json:"to"`
		Type             string `json:"type"`
		Text             struct {
			Body string `json:"body"`
		} `json:"text"`
	}
	if err := json.Unmarshal(got.body, &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.MessagingProduct != "whatsapp" || body.To != "15551234567" ||
		body.Type != "text" || body.Text.Body != "Hello there" {
		t.Fatalf("body = %+v", body)
	}
	if strings.Contains(string(got.body), "secret-token") {
		t.Fatal("token leaked into request body")
	}
}

func TestLiveSenderSendTemplateRequest(t *testing.T) {
	requests := make(chan capturedRequest, 1)
	sender := newLiveTestSender(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests <- capturedRequest{path: r.URL.Path, body: body}
		fmt.Fprint(w, `{"messages":[{"id":"wamid.TPL"}]}`)
	})

	id, err := sender.SendTemplate(
		context.Background(),
		Credentials{PhoneNumberID: "123456789", Token: "secret-token"},
		"+923001234567",
		"welcome_message",
		"en_US",
		[]string{"Ali", "Order 42"},
	)
	if err != nil {
		t.Fatalf("send template: %v", err)
	}
	if id != "wamid.TPL" {
		t.Fatalf("id = %q, want wamid.TPL", id)
	}

	got := <-requests
	if got.path != "/v23.0/123456789/messages" {
		t.Fatalf("path = %q", got.path)
	}

	var body struct {
		MessagingProduct string `json:"messaging_product"`
		To               string `json:"to"`
		Type             string `json:"type"`
		Template         struct {
			Name     string `json:"name"`
			Language struct {
				Code string `json:"code"`
			} `json:"language"`
			Components []struct {
				Type       string `json:"type"`
				Parameters []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"parameters"`
			} `json:"components"`
		} `json:"template"`
	}
	if err := json.Unmarshal(got.body, &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.MessagingProduct != "whatsapp" || body.To != "923001234567" || body.Type != "template" {
		t.Fatalf("body = %+v", body)
	}
	if body.Template.Name != "welcome_message" || body.Template.Language.Code != "en_US" {
		t.Fatalf("template = %+v", body.Template)
	}
	if len(body.Template.Components) != 1 || body.Template.Components[0].Type != "body" {
		t.Fatalf("components = %+v", body.Template.Components)
	}
	params := body.Template.Components[0].Parameters
	if len(params) != 2 || params[0].Type != "text" || params[0].Text != "Ali" ||
		params[1].Type != "text" || params[1].Text != "Order 42" {
		t.Fatalf("parameters = %+v", params)
	}
}

func TestLiveSenderDoesNotRetry400(t *testing.T) {
	var calls atomic.Int32
	sender := newLiveTestSender(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":{"code":100,"message":"bad request"}}`)
	})

	_, err := sender.SendText(
		context.Background(),
		Credentials{PhoneNumberID: "123", Token: "secret-token"},
		"15551234567",
		"Hello",
	)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v, want *APIError", err)
	}
	if apiErr.Status != http.StatusBadRequest || apiErr.Code != 100 ||
		apiErr.Message != "bad request" || apiErr.Retryable {
		t.Fatalf("api error = %+v", apiErr)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
	if strings.Contains(err.Error(), "secret-token") {
		t.Fatal("token leaked into error")
	}
}

func TestLiveSenderRedactsTokenFromAPIError(t *testing.T) {
	sender := newLiveTestSender(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":{"code":190,"message":"bad token secret-token"}}`)
	})

	_, err := sender.SendText(
		context.Background(),
		Credentials{PhoneNumberID: "123", Token: "secret-token"},
		"15551234567",
		"Hello",
	)
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("token leaked into error: %v", err)
	}
}

func TestLiveSenderRetries500(t *testing.T) {
	var calls atomic.Int32
	sender := newLiveTestSender(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"error":{"code":2,"message":"temporary"}}`)
			return
		}
		fmt.Fprint(w, `{"messages":[{"id":"wamid.RETRY"}]}`)
	})

	start := time.Now()
	id, err := sender.SendText(
		context.Background(),
		Credentials{PhoneNumberID: "123", Token: "secret-token"},
		"15551234567",
		"Hello",
	)
	if err != nil {
		t.Fatalf("send text: %v", err)
	}
	if id != "wamid.RETRY" {
		t.Fatalf("id = %q", id)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2", calls.Load())
	}
	if elapsed := time.Since(start); elapsed < 150*time.Millisecond {
		t.Fatalf("elapsed = %s, want retry delay", elapsed)
	}
}

func TestLiveSenderContextCancelStopsRetries(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var calls atomic.Int32
	sender := newLiveTestSender(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		cancel()
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"error":{"code":2,"message":"temporary"}}`)
	})

	_, err := sender.SendText(ctx, Credentials{PhoneNumberID: "123", Token: "secret-token"}, "15551234567", "Hello")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context canceled", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
}

func TestLiveSenderUsesHTTPTimeout(t *testing.T) {
	if got := NewLiveSender("v23.0").httpClient().Timeout; got != defaultHTTPTimeout {
		t.Fatalf("new sender timeout = %s, want %s", got, defaultHTTPTimeout)
	}
	zero := &LiveSender{Client: &http.Client{}}
	if got := zero.httpClient().Timeout; got != defaultHTTPTimeout || zero.Client.Timeout != 0 {
		t.Fatalf("zero client timeout = %s (original %s)", got, zero.Client.Timeout)
	}
	if got := (&LiveSender{}).httpClient().Timeout; got != defaultHTTPTimeout {
		t.Fatalf("nil client timeout = %s", got)
	}
}

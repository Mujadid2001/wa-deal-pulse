package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenAICompatibleProviderRequestAndResponse(t *testing.T) {
	var request compatibleRequest
	var method, path, authorization string
	input := `{"reply":"What is your budget?","name":"Ayesha","service_needed":"rent","budget":"12000","timeline":"next month","urgency":"medium","next_action":"ask_question","confidence":0.9}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		authorization = r.Header.Get("Authorization")
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
			return
		}
		if err := json.Unmarshal(body, &request); err != nil {
			t.Errorf("decode request body: %v", err)
			return
		}
		fmt.Fprintf(w,
			`{"choices":[{"message":{"tool_calls":[{"function":{"name":"respond","arguments":%q}}]}}]}`,
			input,
		)
	}))
	t.Cleanup(server.Close)

	provider := &OpenAICompatibleProvider{HTTP: server.Client(), BaseURL: server.URL + "/v1beta/openai/"}
	response, err := provider.Converse(context.Background(), "test-key", Request{
		Model: "gemini-test",
		Business: BusinessContext{
			Name:                "Demo Realty",
			Services:            "buy, sell, rent",
			QualifyingQuestions: []string{"What is your budget?"},
		},
		History: []Message{{Role: "lead", Text: "I want to rent"}},
	})
	if err != nil {
		t.Fatalf("Converse() error = %v", err)
	}

	if method != http.MethodPost || path != "/v1beta/openai/chat/completions" {
		t.Fatalf("request = %s %s", method, path)
	}
	if authorization != "Bearer test-key" {
		t.Fatalf("Authorization = %q", authorization)
	}
	if request.Model != "gemini-test" || len(request.Messages) != 2 ||
		request.Messages[0].Role != "system" || request.Messages[1].Role != "user" {
		t.Fatalf("request = %+v", request)
	}
	if !strings.Contains(request.Messages[0].Content, "You are the WhatsApp assistant for Demo Realty.") {
		t.Fatalf("system prompt missing business context: %q", request.Messages[0].Content)
	}
	if len(request.Tools) != 1 || request.Tools[0].Function.Name != "respond" ||
		request.ToolChoice.Function.Name != "respond" {
		t.Fatalf("tool request = %+v", request)
	}
	if response.Reply != "What is your budget?" ||
		response.Extraction.ServiceNeeded != "rent" ||
		response.Extraction.Budget != "12000" ||
		response.Extraction.Timeline != "next month" ||
		response.NextAction != nextAskQuestion ||
		response.Confidence != 0.9 {
		t.Fatalf("response = %+v", response)
	}
}

func TestOpenAICompatibleProviderAcceptsObjectToolArguments(t *testing.T) {
	var compatible compatibleResponse
	err := json.Unmarshal([]byte(
		`{"choices":[{"message":{"tool_calls":[{"function":{"name":"respond","arguments":{"reply":"Hello","next_action":"answer"}}}]}}]}`,
	), &compatible)
	if err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	response, err := decodeCompatibleResponse(compatible)
	if err != nil {
		t.Fatalf("decodeCompatibleResponse() error = %v", err)
	}
	if response.Reply != "Hello" || response.NextAction != "answer" {
		t.Fatalf("response = %+v", response)
	}
}

func TestOpenAICompatibleProviderRejectsMissingToolCall(t *testing.T) {
	_, err := decodeCompatibleResponse(compatibleResponse{})
	if !errors.Is(err, ErrBadResponse) {
		t.Fatalf("decodeCompatibleResponse() error = %v, want ErrBadResponse", err)
	}
}

func TestOpenAICompatibleProviderHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":"do not include API keys in errors"}`)
	}))
	t.Cleanup(server.Close)

	provider := &OpenAICompatibleProvider{HTTP: server.Client(), BaseURL: server.URL}
	_, err := provider.Converse(context.Background(), "secret-key", Request{Model: "m"})
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.Status != http.StatusUnauthorized {
		t.Fatalf("Converse() error = %v, want unauthorized HTTPError", err)
	}
	if strings.Contains(err.Error(), "secret-key") {
		t.Fatal("API key leaked into error")
	}
}

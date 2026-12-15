package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	defaultAnthropicBaseURL = "https://api.anthropic.com"
	anthropicVersion        = "2023-06-01"
	anthropicMaxTokens      = 600
	maxResponseBytes        = 1 << 20
	defaultHTTPTimeout      = 10 * time.Second
)

type ClaudeProvider struct {
	HTTP    *http.Client
	BaseURL string
}

type anthropicRequest struct {
	Model      string              `json:"model"`
	MaxTokens  int                 `json:"max_tokens"`
	System     string              `json:"system"`
	Messages   []anthropicMessage  `json:"messages"`
	Tools      []anthropicTool     `json:"tools"`
	ToolChoice anthropicToolChoice `json:"tool_choice"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type anthropicTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
}

type anthropicToolChoice struct {
	Type string `json:"type"`
	Name string `json:"name"`
}

type anthropicResponse struct {
	Content []anthropicContentBlock `json:"content"`
}

type anthropicContentBlock struct {
	Type  string          `json:"type"`
	Input json.RawMessage `json:"input"`
}

type respondInput struct {
	Reply         string  `json:"reply"`
	Name          string  `json:"name"`
	ServiceNeeded string  `json:"service_needed"`
	Budget        string  `json:"budget"`
	Timeline      string  `json:"timeline"`
	Urgency       string  `json:"urgency"`
	NextAction    string  `json:"next_action"`
	Confidence    float64 `json:"confidence"`
}

func (p *ClaudeProvider) Converse(ctx context.Context, apiKey string, req Request) (Response, error) {
	body, err := json.Marshal(p.buildRequest(req))
	if err != nil {
		return Response{}, fmt.Errorf("encode anthropic request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint(), bytes.NewReader(body))
	if err != nil {
		return Response{}, fmt.Errorf("create anthropic request: %w", err)
	}
	httpReq.Header.Set("x-api-key", apiKey)
	httpReq.Header.Set("anthropic-version", anthropicVersion)
	httpReq.Header.Set("content-type", "application/json")

	resp, err := p.httpClient().Do(httpReq)
	if err != nil {
		return Response{}, fmt.Errorf("call anthropic: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Response{}, &HTTPError{Status: resp.StatusCode}
	}

	var decoded anthropicResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&decoded); err != nil {
		return Response{}, fmt.Errorf("decode anthropic response: %w", err)
	}

	for _, block := range decoded.Content {
		if block.Type != "tool_use" {
			continue
		}
		var input respondInput
		if err := json.Unmarshal(block.Input, &input); err != nil {
			return Response{}, fmt.Errorf("decode respond tool input: %w", err)
		}
		return Response{
			Reply: input.Reply,
			Extraction: Extraction{
				Name:          input.Name,
				ServiceNeeded: input.ServiceNeeded,
				Budget:        input.Budget,
				Urgency:       input.Urgency,
				Timeline:      input.Timeline,
			},
			NextAction: input.NextAction,
			Confidence: input.Confidence,
		}, nil
	}

	return Response{}, ErrBadResponse
}

func (p *ClaudeProvider) buildRequest(req Request) anthropicRequest {
	return anthropicRequest{
		Model:      req.Model,
		MaxTokens:  anthropicMaxTokens,
		System:     BuildSystem(req),
		Messages:   buildMessages(req.History),
		Tools:      []anthropicTool{respondTool()},
		ToolChoice: anthropicToolChoice{Type: "tool", Name: "respond"},
	}
}

func (p *ClaudeProvider) endpoint() string {
	base := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	if base == "" {
		base = defaultAnthropicBaseURL
	}
	return base + "/v1/messages"
}

func (p *ClaudeProvider) httpClient() *http.Client {
	if p.HTTP != nil {
		if p.HTTP.Timeout > 0 {
			return p.HTTP
		}
		client := *p.HTTP
		client.Timeout = defaultHTTPTimeout
		return &client
	}
	return &http.Client{Timeout: defaultHTTPTimeout}
}

func buildMessages(history []Message) []anthropicMessage {
	result := make([]anthropicMessage, 0, len(history))
	for _, message := range history {
		role := messageRole(message.Role)
		text := strings.TrimSpace(message.Text)
		if role == "" || text == "" {
			continue
		}

		if n := len(result); n > 0 && result[n-1].Role == role {
			result[n-1].Content += "\n\n" + text
			continue
		}
		result = append(result, anthropicMessage{Role: role, Content: text})
	}

	if len(result) == 0 {
		return []anthropicMessage{{Role: "user", Content: "Hello"}}
	}
	if result[0].Role != "user" {
		result = append([]anthropicMessage{{Role: "user", Content: "Continue the conversation."}}, result...)
	}
	return result
}

func messageRole(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "lead":
		return "user"
	case "assistant", "human":
		return "assistant"
	default:
		return ""
	}
}

func respondTool() anthropicTool {
	return anthropicTool{
		Name:        "respond",
		Description: "Return the reply, any newly extracted lead fields, and the next action.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"reply":          map[string]any{"type": "string"},
				"name":           map[string]any{"type": "string"},
				"service_needed": map[string]any{"type": "string"},
				"budget":         map[string]any{"type": "string"},
				"timeline":       map[string]any{"type": "string"},
				"urgency": map[string]any{
					"type": "string",
					"enum": []string{urgencyLow, urgencyMedium, urgencyHigh},
				},
				"next_action": map[string]any{
					"type": "string",
					"enum": []string{nextAskQuestion, nextAnswer, nextOfferSlot, nextBookingConfirmed, nextEscalate},
				},
				"confidence": map[string]any{
					"type":    "number",
					"minimum": 0,
					"maximum": 1,
				},
			},
			"required": []string{"reply", "next_action"},
		},
	}
}

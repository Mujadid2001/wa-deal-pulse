package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const defaultOpenAICompatibleBaseURL = "https://api.openai.com/v1"

type OpenAICompatibleProvider struct {
	HTTP    *http.Client
	BaseURL string
}

type compatibleRequest struct {
	Model      string                  `json:"model"`
	MaxTokens  int                     `json:"max_tokens"`
	Messages   []compatibleMessage     `json:"messages"`
	Tools      []compatibleRequestTool `json:"tools"`
	ToolChoice compatibleToolChoice    `json:"tool_choice"`
}

type compatibleMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type compatibleRequestTool struct {
	Type     string             `json:"type"`
	Function compatibleFunction `json:"function"`
}

type compatibleFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type compatibleToolChoice struct {
	Type     string                   `json:"type"`
	Function compatibleFunctionChoice `json:"function"`
}

type compatibleFunctionChoice struct {
	Name string `json:"name"`
}

type compatibleResponse struct {
	Choices []struct {
		Message struct {
			ToolCalls []struct {
				Function struct {
					Name      string          `json:"name"`
					Arguments json.RawMessage `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"message"`
	} `json:"choices"`
}

func (p *OpenAICompatibleProvider) Converse(ctx context.Context, apiKey string, req Request) (Response, error) {
	body, err := json.Marshal(buildCompatibleRequest(req))
	if err != nil {
		return Response{}, fmt.Errorf("encode OpenAI-compatible request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint(), bytes.NewReader(body))
	if err != nil {
		return Response{}, fmt.Errorf("create OpenAI-compatible request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(apiKey) != "" {
		httpReq.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	}

	resp, err := p.httpClient().Do(httpReq)
	if err != nil {
		return Response{}, fmt.Errorf("call OpenAI-compatible API: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Response{}, &HTTPError{Status: resp.StatusCode}
	}

	var decoded compatibleResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&decoded); err != nil {
		return Response{}, fmt.Errorf("decode OpenAI-compatible response: %w", err)
	}
	return decodeCompatibleResponse(decoded)
}

func buildCompatibleRequest(req Request) compatibleRequest {
	history := buildMessages(req.History)
	messages := make([]compatibleMessage, 0, len(history)+1)
	messages = append(messages, compatibleMessage{Role: "system", Content: BuildSystem(req)})
	for _, message := range history {
		messages = append(messages, compatibleMessage{Role: message.Role, Content: message.Content})
	}

	tool := respondTool()
	return compatibleRequest{
		Model:     req.Model,
		MaxTokens: defaultMaxTokens,
		Messages:  messages,
		Tools: []compatibleRequestTool{{
			Type: "function",
			Function: compatibleFunction{
				Name:        tool.Name,
				Description: tool.Description,
				Parameters:  tool.InputSchema,
			},
		}},
		ToolChoice: compatibleToolChoice{
			Type:     "function",
			Function: compatibleFunctionChoice{Name: tool.Name},
		},
	}
}

func decodeCompatibleResponse(response compatibleResponse) (Response, error) {
	for _, choice := range response.Choices {
		for _, call := range choice.Message.ToolCalls {
			if call.Function.Name != "respond" {
				continue
			}
			arguments, err := toolArguments(call.Function.Arguments)
			if err != nil {
				return Response{}, err
			}
			var input respondInput
			if err := json.Unmarshal(arguments, &input); err != nil {
				return Response{}, fmt.Errorf("decode OpenAI-compatible tool arguments: %w", err)
			}
			return Response{
				Reply: input.Reply,
				Extraction: Extraction{
					Name:          input.Name,
					ServiceNeeded: input.ServiceNeeded,
					Budget:        input.Budget,
					Timeline:      input.Timeline,
					Urgency:       input.Urgency,
				},
				NextAction: input.NextAction,
				Confidence: input.Confidence,
			}, nil
		}
	}
	return Response{}, ErrBadResponse
}

func toolArguments(raw json.RawMessage) ([]byte, error) {
	if len(raw) == 0 {
		return nil, ErrBadResponse
	}
	if raw[0] != '"' {
		return raw, nil
	}
	var arguments string
	if err := json.Unmarshal(raw, &arguments); err != nil {
		return nil, fmt.Errorf("decode OpenAI-compatible tool arguments: %w", err)
	}
	if strings.TrimSpace(arguments) == "" {
		return nil, ErrBadResponse
	}
	return []byte(arguments), nil
}

func (p *OpenAICompatibleProvider) endpoint() string {
	base := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	if base == "" {
		base = defaultOpenAICompatibleBaseURL
	}
	return base + "/chat/completions"
}

func (p *OpenAICompatibleProvider) httpClient() *http.Client {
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

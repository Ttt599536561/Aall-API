package relay

import (
	"context"
	"encoding/json"

	"github.com/example/aall-api/server/internal/modules/relay/dto"
)

const defaultAnthropicMaxTokens = 4096

type AnthropicAdapter struct{}

func (a *AnthropicAdapter) Name() string { return "anthropic" }

func (a *AnthropicAdapter) BuildHeaders(apiKey string) map[string]string {
	return map[string]string{
		"x-api-key":         apiKey,
		"anthropic-version": "2023-06-01",
		"content-type":      "application/json",
	}
}

func (a *AnthropicAdapter) BuildRequest(ctx context.Context, req *ChatRequest) (string, []byte, error) {
	var system string
	var messages []dto.AnthropicMessage

	for _, m := range req.Messages {
		text := m.ContentAsText()
		if m.Role == "system" {
			system = text
			continue
		}
		messages = append(messages, dto.AnthropicMessage{
			Role:    m.Role,
			Content: text,
		})
	}

	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = defaultAnthropicMaxTokens
	}

	anthropicReq := dto.AnthropicRequest{
		Model:     req.Model,
		Messages:  messages,
		MaxTokens: maxTokens,
	}

	if system != "" {
		anthropicReq.System = system
	}
	if req.Temperature != nil {
		anthropicReq.Temperature = req.Temperature
	}
	if req.TopP != nil {
		anthropicReq.TopP = req.TopP
	}
	if len(req.Stop) > 0 {
		anthropicReq.StopSequences = req.Stop
	}

	body, err := json.Marshal(anthropicReq)
	if err != nil {
		return "", nil, err
	}

	return "/v1/messages", body, nil
}

func (a *AnthropicAdapter) ParseResponse(ctx context.Context, statusCode int, body []byte) (*ChatResponse, error) {
	if statusCode >= 400 {
		msg := extractAnthropicError(body)
		return nil, &UpstreamError{
			StatusCode: statusCode,
			Body:       body,
			Message:    msg,
		}
	}

	var resp dto.AnthropicResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, &UpstreamError{
			StatusCode: statusCode,
			Body:       body,
			Message:    "failed to parse Anthropic response: " + err.Error(),
		}
	}

	var content string
	for _, c := range resp.Content {
		if c.Type == "text" {
			content += c.Text
		}
	}

	finishReason := mapStopReason(resp.StopReason)

	return &ChatResponse{
		ID:               resp.ID,
		Model:            resp.Model,
		Content:          content,
		FinishReason:     finishReason,
		PromptTokens:     resp.Usage.InputTokens,
		CompletionTokens: resp.Usage.OutputTokens,
		TotalTokens:      resp.Usage.InputTokens + resp.Usage.OutputTokens,
	}, nil
}

func mapStopReason(reason string) string {
	switch reason {
	case "end_turn":
		return "stop"
	case "max_tokens":
		return "length"
	case "stop_sequence":
		return "stop"
	default:
		return reason
	}
}

func extractAnthropicError(body []byte) string {
	var errResp dto.AnthropicErrorResponse
	if err := json.Unmarshal(body, &errResp); err == nil && errResp.Error.Message != "" {
		return errResp.Error.Message
	}
	if len(body) > 200 {
		return string(body[:200])
	}
	return string(body)
}

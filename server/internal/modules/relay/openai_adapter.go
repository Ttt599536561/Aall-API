package relay

import (
	"context"
	"encoding/json"

	"github.com/example/aall-api/server/internal/modules/relay/dto"
)

type OpenAIAdapter struct{}

func (a *OpenAIAdapter) Name() string { return "openai" }

func (a *OpenAIAdapter) BuildHeaders(apiKey string) map[string]string {
	return map[string]string{
		"Authorization": "Bearer " + apiKey,
		"content-type":  "application/json",
	}
}

func (a *OpenAIAdapter) BuildRequest(ctx context.Context, req *ChatRequest) (string, []byte, error) {
	messages := make([]map[string]interface{}, len(req.Messages))
	for i, m := range req.Messages {
		var content interface{}
		if err := json.Unmarshal(m.Content, &content); err != nil {
			content = m.ContentAsText()
		}
		messages[i] = map[string]interface{}{
			"role":    m.Role,
			"content": content,
		}
	}

	payload := map[string]interface{}{
		"model":    req.Model,
		"messages": messages,
	}

	if req.MaxTokens > 0 {
		payload["max_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}
	if req.TopP != nil {
		payload["top_p"] = *req.TopP
	}
	if len(req.Stop) > 0 {
		payload["stop"] = req.Stop
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", nil, err
	}

	return "/v1/chat/completions", body, nil
}

func (a *OpenAIAdapter) ParseResponse(ctx context.Context, statusCode int, body []byte) (*ChatResponse, error) {
	if statusCode >= 400 {
		msg := extractOpenAIError(body)
		return nil, &UpstreamError{
			StatusCode: statusCode,
			Body:       body,
			Message:    msg,
		}
	}

	var resp dto.OpenAIChatResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, &UpstreamError{
			StatusCode: statusCode,
			Body:       body,
			Message:    "failed to parse OpenAI response: " + err.Error(),
		}
	}

	content := ""
	finishReason := ""
	if len(resp.Choices) > 0 {
		content = resp.Choices[0].Message.Content
		finishReason = resp.Choices[0].FinishReason
	}

	return &ChatResponse{
		ID:               resp.ID,
		Model:            resp.Model,
		Content:          content,
		FinishReason:     finishReason,
		PromptTokens:     resp.Usage.PromptTokens,
		CompletionTokens: resp.Usage.CompletionTokens,
		TotalTokens:      resp.Usage.TotalTokens,
	}, nil
}

func extractOpenAIError(body []byte) string {
	var errResp dto.OpenAIErrorResponse
	if err := json.Unmarshal(body, &errResp); err == nil && errResp.Error.Message != "" {
		return errResp.Error.Message
	}
	if len(body) > 200 {
		return string(body[:200])
	}
	return string(body)
}

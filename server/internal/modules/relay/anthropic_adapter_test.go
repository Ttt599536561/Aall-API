package relay

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// AnthropicAdapter.Name
// ---------------------------------------------------------------------------

func TestAnthropicAdapter_Name(t *testing.T) {
	a := &AnthropicAdapter{}
	assert.Equal(t, "anthropic", a.Name())
}

// ---------------------------------------------------------------------------
// AnthropicAdapter.BuildHeaders
// ---------------------------------------------------------------------------

func TestAnthropicAdapter_BuildHeaders(t *testing.T) {
	a := &AnthropicAdapter{}
	headers := a.BuildHeaders("sk-ant-test-key")

	assert.Equal(t, "sk-ant-test-key", headers["x-api-key"])
	assert.Equal(t, "2023-06-01", headers["anthropic-version"])
	assert.Empty(t, headers["Authorization"])
}

// ---------------------------------------------------------------------------
// AnthropicAdapter.BuildRequest — system message extraction
// ---------------------------------------------------------------------------

func TestAnthropicAdapter_BuildRequest_ExtractSystemMessage(t *testing.T) {
	a := &AnthropicAdapter{}
	req := &ChatRequest{
		Model: "claude-sonnet-4-20250514",
		Messages: []Message{
			{Role: "system", Content: json.RawMessage(`"You are a helpful assistant."`)},
			{Role: "user", Content: json.RawMessage(`"Hello"`)},
		},
		MaxTokens: 1024,
	}

	path, body, err := a.BuildRequest(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, "/v1/messages", path)

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(body, &parsed))

	assert.Equal(t, "You are a helpful assistant.", parsed["system"])

	messages := parsed["messages"].([]interface{})
	assert.Len(t, messages, 1)
	msg := messages[0].(map[string]interface{})
	assert.Equal(t, "user", msg["role"])
}

func TestAnthropicAdapter_BuildRequest_NoSystemMessage(t *testing.T) {
	a := &AnthropicAdapter{}
	req := &ChatRequest{
		Model: "claude-sonnet-4-20250514",
		Messages: []Message{
			{Role: "user", Content: json.RawMessage(`"Hello"`)},
		},
		MaxTokens: 1024,
	}

	_, body, err := a.BuildRequest(context.Background(), req)
	require.NoError(t, err)

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(body, &parsed))

	sys, exists := parsed["system"]
	if exists {
		assert.Empty(t, sys)
	}
}

// ---------------------------------------------------------------------------
// AnthropicAdapter.BuildRequest — parameter mapping
// ---------------------------------------------------------------------------

func TestAnthropicAdapter_BuildRequest_ParameterMapping(t *testing.T) {
	a := &AnthropicAdapter{}
	temp := 0.8
	topP := 0.95
	req := &ChatRequest{
		Model: "claude-sonnet-4-20250514",
		Messages: []Message{
			{Role: "user", Content: json.RawMessage(`"Hello"`)},
		},
		MaxTokens:   2048,
		Temperature: &temp,
		TopP:        &topP,
		Stop:        []string{"END", "STOP"},
	}

	_, body, err := a.BuildRequest(context.Background(), req)
	require.NoError(t, err)

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(body, &parsed))

	assert.InDelta(t, 0.8, parsed["temperature"], 0.001)
	assert.InDelta(t, 0.95, parsed["top_p"], 0.001)
	assert.Equal(t, float64(2048), parsed["max_tokens"])

	stops := parsed["stop_sequences"].([]interface{})
	assert.Len(t, stops, 2)
	assert.Equal(t, "END", stops[0])
	assert.Equal(t, "STOP", stops[1])
}

func TestAnthropicAdapter_BuildRequest_DefaultMaxTokens(t *testing.T) {
	a := &AnthropicAdapter{}
	req := &ChatRequest{
		Model: "claude-sonnet-4-20250514",
		Messages: []Message{
			{Role: "user", Content: json.RawMessage(`"Hello"`)},
		},
		MaxTokens: 0,
	}

	_, body, err := a.BuildRequest(context.Background(), req)
	require.NoError(t, err)

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(body, &parsed))

	assert.Equal(t, float64(4096), parsed["max_tokens"])
}

func TestAnthropicAdapter_BuildRequest_Path(t *testing.T) {
	a := &AnthropicAdapter{}
	req := &ChatRequest{
		Model: "claude-sonnet-4-20250514",
		Messages: []Message{
			{Role: "user", Content: json.RawMessage(`"Hello"`)},
		},
		MaxTokens: 100,
	}

	path, _, err := a.BuildRequest(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, "/v1/messages", path)
}

// ---------------------------------------------------------------------------
// AnthropicAdapter.ParseResponse — success
// ---------------------------------------------------------------------------

func TestAnthropicAdapter_ParseResponse_ContentConcatenation(t *testing.T) {
	a := &AnthropicAdapter{}
	body := `{
		"id": "msg_abc",
		"type": "message",
		"role": "assistant",
		"content": [
			{"type": "text", "text": "Hello "},
			{"type": "text", "text": "world!"}
		],
		"model": "claude-sonnet-4-20250514",
		"stop_reason": "end_turn",
		"usage": {"input_tokens": 10, "output_tokens": 5}
	}`

	resp, err := a.ParseResponse(context.Background(), 200, []byte(body))
	require.NoError(t, err)

	assert.Equal(t, "Hello world!", resp.Content)
}

func TestAnthropicAdapter_ParseResponse_StopReasonMapping(t *testing.T) {
	tests := []struct {
		anthropicReason string
		openaiReason    string
	}{
		{"end_turn", "stop"},
		{"max_tokens", "length"},
		{"stop_sequence", "stop"},
	}

	for _, tt := range tests {
		t.Run(tt.anthropicReason, func(t *testing.T) {
			a := &AnthropicAdapter{}
			body := `{
				"id": "msg_abc",
				"type": "message",
				"role": "assistant",
				"content": [{"type": "text", "text": "hi"}],
				"model": "claude-sonnet-4-20250514",
				"stop_reason": "` + tt.anthropicReason + `",
				"usage": {"input_tokens": 5, "output_tokens": 1}
			}`

			resp, err := a.ParseResponse(context.Background(), 200, []byte(body))
			require.NoError(t, err)
			assert.Equal(t, tt.openaiReason, resp.FinishReason)
		})
	}
}

func TestAnthropicAdapter_ParseResponse_UsageMapping(t *testing.T) {
	a := &AnthropicAdapter{}
	body := `{
		"id": "msg_abc",
		"type": "message",
		"role": "assistant",
		"content": [{"type": "text", "text": "ok"}],
		"model": "claude-sonnet-4-20250514",
		"stop_reason": "end_turn",
		"usage": {"input_tokens": 25, "output_tokens": 10}
	}`

	resp, err := a.ParseResponse(context.Background(), 200, []byte(body))
	require.NoError(t, err)

	assert.Equal(t, 25, resp.PromptTokens)
	assert.Equal(t, 10, resp.CompletionTokens)
	assert.Equal(t, 35, resp.TotalTokens)
}

func TestAnthropicAdapter_ParseResponse_IDAndModel(t *testing.T) {
	a := &AnthropicAdapter{}
	body := `{
		"id": "msg_xyz789",
		"type": "message",
		"role": "assistant",
		"content": [{"type": "text", "text": "test"}],
		"model": "claude-opus-4-20250514",
		"stop_reason": "end_turn",
		"usage": {"input_tokens": 5, "output_tokens": 1}
	}`

	resp, err := a.ParseResponse(context.Background(), 200, []byte(body))
	require.NoError(t, err)

	assert.Equal(t, "msg_xyz789", resp.ID)
	assert.Equal(t, "claude-opus-4-20250514", resp.Model)
}

// ---------------------------------------------------------------------------
// AnthropicAdapter.ParseResponse — upstream error
// ---------------------------------------------------------------------------

func TestAnthropicAdapter_ParseResponse_UpstreamError(t *testing.T) {
	a := &AnthropicAdapter{}
	body := `{
		"type": "error",
		"error": {
			"type": "invalid_request_error",
			"message": "max_tokens: must be greater than 0"
		}
	}`

	resp, err := a.ParseResponse(context.Background(), 400, []byte(body))
	assert.Nil(t, resp)
	require.Error(t, err)

	ue, ok := err.(*UpstreamError)
	require.True(t, ok, "should return *UpstreamError")
	assert.Equal(t, 400, ue.StatusCode)
	assert.Contains(t, ue.Message, "max_tokens")
}

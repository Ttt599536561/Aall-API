package dto

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// AnthropicRequest JSON serialization
// ---------------------------------------------------------------------------

func TestAnthropicRequest_SerializeBasic(t *testing.T) {
	req := AnthropicRequest{
		Model: "claude-sonnet-4-20250514",
		Messages: []AnthropicMessage{
			{Role: "user", Content: "hello"},
		},
		MaxTokens: 1024,
	}

	data, err := json.Marshal(req)
	require.NoError(t, err)

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &parsed))

	assert.Equal(t, "claude-sonnet-4-20250514", parsed["model"])
	assert.Equal(t, float64(1024), parsed["max_tokens"])
	assert.Nil(t, parsed["system"])           // omitempty
	assert.Nil(t, parsed["temperature"])      // omitempty
	assert.Nil(t, parsed["top_p"])            // omitempty
	assert.Nil(t, parsed["stop_sequences"])   // omitempty
}

func TestAnthropicRequest_SerializeWithAllFields(t *testing.T) {
	temp := 0.8
	topP := 0.95
	req := AnthropicRequest{
		Model: "claude-sonnet-4-20250514",
		Messages: []AnthropicMessage{
			{Role: "user", Content: "hello"},
		},
		MaxTokens:     2048,
		System:        "You are helpful.",
		Temperature:   &temp,
		TopP:          &topP,
		StopSequences: []string{"END", "STOP"},
	}

	data, err := json.Marshal(req)
	require.NoError(t, err)

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &parsed))

	assert.Equal(t, "You are helpful.", parsed["system"])
	assert.InDelta(t, 0.8, parsed["temperature"], 0.001)
	assert.InDelta(t, 0.95, parsed["top_p"], 0.001)

	stops := parsed["stop_sequences"].([]interface{})
	assert.Len(t, stops, 2)
	assert.Equal(t, "END", stops[0])
	assert.Equal(t, "STOP", stops[1])
}

// ---------------------------------------------------------------------------
// AnthropicResponse JSON parsing
// ---------------------------------------------------------------------------

func TestAnthropicResponse_Parse(t *testing.T) {
	raw := `{
		"id": "msg_123",
		"type": "message",
		"role": "assistant",
		"content": [
			{"type": "text", "text": "Hello "},
			{"type": "text", "text": "world!"}
		],
		"model": "claude-sonnet-4-20250514",
		"stop_reason": "end_turn",
		"usage": {
			"input_tokens": 12,
			"output_tokens": 5
		}
	}`

	var resp AnthropicResponse
	err := json.Unmarshal([]byte(raw), &resp)
	require.NoError(t, err)

	assert.Equal(t, "msg_123", resp.ID)
	assert.Equal(t, "message", resp.Type)
	assert.Equal(t, "assistant", resp.Role)
	assert.Equal(t, "claude-sonnet-4-20250514", resp.Model)
	assert.Equal(t, "end_turn", resp.StopReason)
	assert.Len(t, resp.Content, 2)
	assert.Equal(t, "text", resp.Content[0].Type)
	assert.Equal(t, "Hello ", resp.Content[0].Text)
	assert.Equal(t, "world!", resp.Content[1].Text)
	assert.Equal(t, 12, resp.Usage.InputTokens)
	assert.Equal(t, 5, resp.Usage.OutputTokens)
}

// ---------------------------------------------------------------------------
// AnthropicErrorResponse JSON parsing
// ---------------------------------------------------------------------------

func TestAnthropicErrorResponse_Parse(t *testing.T) {
	raw := `{
		"type": "error",
		"error": {
			"type": "invalid_request_error",
			"message": "max_tokens must be greater than 0"
		}
	}`

	var errResp AnthropicErrorResponse
	err := json.Unmarshal([]byte(raw), &errResp)
	require.NoError(t, err)

	assert.Equal(t, "error", errResp.Type)
	assert.Equal(t, "invalid_request_error", errResp.Error.Type)
	assert.Equal(t, "max_tokens must be greater than 0", errResp.Error.Message)
}

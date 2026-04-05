package dto

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// OpenAIChatRequest JSON parsing
// ---------------------------------------------------------------------------

func TestOpenAIChatRequest_ParseStringContent(t *testing.T) {
	raw := `{
		"model": "gpt-4",
		"messages": [{"role":"user","content":"hello"}],
		"max_tokens": 100
	}`
	var req OpenAIChatRequest
	err := json.Unmarshal([]byte(raw), &req)
	require.NoError(t, err)

	assert.Equal(t, "gpt-4", req.Model)
	assert.Len(t, req.Messages, 1)
	assert.Equal(t, "user", req.Messages[0].Role)

	// Content is json.RawMessage; when it is a plain string the raw bytes are `"hello"`
	var content string
	err = json.Unmarshal(req.Messages[0].Content, &content)
	require.NoError(t, err)
	assert.Equal(t, "hello", content)
	assert.Equal(t, 100, req.MaxTokens)
}

func TestOpenAIChatRequest_ParseArrayContent(t *testing.T) {
	raw := `{
		"model": "gpt-4",
		"messages": [{"role":"user","content":[{"type":"text","text":"hi"},{"type":"image_url","image_url":{"url":"http://x.png"}}]}]
	}`
	var req OpenAIChatRequest
	err := json.Unmarshal([]byte(raw), &req)
	require.NoError(t, err)

	// Content should survive as json.RawMessage (array)
	var parts []map[string]interface{}
	err = json.Unmarshal(req.Messages[0].Content, &parts)
	require.NoError(t, err)
	assert.Len(t, parts, 2)
	assert.Equal(t, "text", parts[0]["type"])
}

func TestOpenAIChatRequest_ParseOptionalFields(t *testing.T) {
	temp := 0.7
	topP := 0.9
	raw := `{
		"model": "gpt-4",
		"messages": [{"role":"user","content":"hi"}],
		"temperature": 0.7,
		"top_p": 0.9,
		"stream": true,
		"stop": ["END"]
	}`
	var req OpenAIChatRequest
	err := json.Unmarshal([]byte(raw), &req)
	require.NoError(t, err)

	require.NotNil(t, req.Temperature)
	assert.InDelta(t, temp, *req.Temperature, 0.001)
	require.NotNil(t, req.TopP)
	assert.InDelta(t, topP, *req.TopP, 0.001)
	assert.True(t, req.Stream)

	// Stop can be string or []string, stored as json.RawMessage
	assert.NotNil(t, req.Stop)
}

func TestOpenAIChatRequest_ParseStopAsString(t *testing.T) {
	raw := `{
		"model": "gpt-4",
		"messages": [{"role":"user","content":"hi"}],
		"stop": "END"
	}`
	var req OpenAIChatRequest
	err := json.Unmarshal([]byte(raw), &req)
	require.NoError(t, err)
	assert.NotNil(t, req.Stop)

	var s string
	err = json.Unmarshal(req.Stop, &s)
	require.NoError(t, err)
	assert.Equal(t, "END", s)
}

func TestOpenAIChatRequest_IgnoresUnknownFields(t *testing.T) {
	raw := `{
		"model": "gpt-4",
		"messages": [{"role":"user","content":"hi"}],
		"frequency_penalty": 0.5,
		"presence_penalty": 0.3,
		"seed": 42
	}`
	var req OpenAIChatRequest
	err := json.Unmarshal([]byte(raw), &req)
	require.NoError(t, err)
	assert.Equal(t, "gpt-4", req.Model)
}

// ---------------------------------------------------------------------------
// OpenAIChatResponse JSON serialization
// ---------------------------------------------------------------------------

func TestOpenAIChatResponse_Serialize(t *testing.T) {
	resp := OpenAIChatResponse{
		ID:      "chatcmpl-abc123",
		Object:  "chat.completion",
		Created: 1700000000,
		Model:   "gpt-4",
		Choices: []OpenAIChoice{
			{
				Index: 0,
				Message: OpenAIRespMessage{
					Role:    "assistant",
					Content: "Hello!",
				},
				FinishReason: "stop",
			},
		},
		Usage: OpenAIUsage{
			PromptTokens:     10,
			CompletionTokens: 5,
			TotalTokens:      15,
		},
	}

	data, err := json.Marshal(resp)
	require.NoError(t, err)

	var parsed map[string]interface{}
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	assert.Equal(t, "chatcmpl-abc123", parsed["id"])
	assert.Equal(t, "chat.completion", parsed["object"])
	assert.Equal(t, "gpt-4", parsed["model"])

	choices := parsed["choices"].([]interface{})
	assert.Len(t, choices, 1)

	choice := choices[0].(map[string]interface{})
	assert.Equal(t, float64(0), choice["index"])
	assert.Equal(t, "stop", choice["finish_reason"])

	msg := choice["message"].(map[string]interface{})
	assert.Equal(t, "assistant", msg["role"])
	assert.Equal(t, "Hello!", msg["content"])

	usage := parsed["usage"].(map[string]interface{})
	assert.Equal(t, float64(10), usage["prompt_tokens"])
	assert.Equal(t, float64(5), usage["completion_tokens"])
	assert.Equal(t, float64(15), usage["total_tokens"])
}

// ---------------------------------------------------------------------------
// OpenAIErrorResponse serialization
// ---------------------------------------------------------------------------

func TestOpenAIErrorResponse_Serialize(t *testing.T) {
	errResp := OpenAIErrorResponse{
		Error: OpenAIErrorDetail{
			Message: "invalid model",
			Type:    "invalid_request_error",
			Code:    "model_not_found",
		},
	}

	data, err := json.Marshal(errResp)
	require.NoError(t, err)

	var parsed map[string]interface{}
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	errObj := parsed["error"].(map[string]interface{})
	assert.Equal(t, "invalid model", errObj["message"])
	assert.Equal(t, "invalid_request_error", errObj["type"])
	assert.Equal(t, "model_not_found", errObj["code"])
}

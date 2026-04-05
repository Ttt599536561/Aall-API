package relay

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// OpenAIAdapter.Name
// ---------------------------------------------------------------------------

func TestOpenAIAdapter_Name(t *testing.T) {
	a := &OpenAIAdapter{}
	assert.Equal(t, "openai", a.Name())
}

// ---------------------------------------------------------------------------
// OpenAIAdapter.BuildHeaders
// ---------------------------------------------------------------------------

func TestOpenAIAdapter_BuildHeaders(t *testing.T) {
	a := &OpenAIAdapter{}
	headers := a.BuildHeaders("sk-test-key-123")

	assert.Equal(t, "Bearer sk-test-key-123", headers["Authorization"])
	assert.Equal(t, "application/json", headers["content-type"])
	assert.Empty(t, headers["x-api-key"])
	assert.Empty(t, headers["anthropic-version"])
}

// ---------------------------------------------------------------------------
// OpenAIAdapter.BuildRequest
// ---------------------------------------------------------------------------

func TestOpenAIAdapter_BuildRequest_Path(t *testing.T) {
	a := &OpenAIAdapter{}
	req := &ChatRequest{
		Model: "gpt-4",
		Messages: []Message{
			{Role: "user", Content: json.RawMessage(`"hello"`)},
		},
		MaxTokens: 100,
	}

	path, _, err := a.BuildRequest(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, "/v1/chat/completions", path)
}

func TestOpenAIAdapter_BuildRequest_Body(t *testing.T) {
	a := &OpenAIAdapter{}
	temp := 0.7
	req := &ChatRequest{
		Model: "gpt-4",
		Messages: []Message{
			{Role: "system", Content: json.RawMessage(`"You are helpful."`)},
			{Role: "user", Content: json.RawMessage(`"Hello"`)},
		},
		MaxTokens:   200,
		Temperature: &temp,
	}

	_, body, err := a.BuildRequest(context.Background(), req)
	require.NoError(t, err)

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(body, &parsed))

	assert.Equal(t, "gpt-4", parsed["model"])
	assert.Equal(t, float64(200), parsed["max_tokens"])
	assert.InDelta(t, 0.7, parsed["temperature"], 0.001)

	messages := parsed["messages"].([]interface{})
	assert.Len(t, messages, 2)

	msg0 := messages[0].(map[string]interface{})
	assert.Equal(t, "system", msg0["role"])
}

func TestOpenAIAdapter_BuildRequest_ContentPassthrough(t *testing.T) {
	a := &OpenAIAdapter{}
	req := &ChatRequest{
		Model: "gpt-4",
		Messages: []Message{
			{Role: "user", Content: json.RawMessage(`[{"type":"text","text":"hi"}]`)},
		},
		MaxTokens: 100,
	}

	_, body, err := a.BuildRequest(context.Background(), req)
	require.NoError(t, err)

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(body, &parsed))

	messages := parsed["messages"].([]interface{})
	msg := messages[0].(map[string]interface{})
	_, isArray := msg["content"].([]interface{})
	assert.True(t, isArray, "content should remain as array for OpenAI")
}

// ---------------------------------------------------------------------------
// OpenAIAdapter.ParseResponse — success
// ---------------------------------------------------------------------------

func TestOpenAIAdapter_ParseResponse_Success(t *testing.T) {
	a := &OpenAIAdapter{}
	body := `{
		"id": "chatcmpl-abc",
		"object": "chat.completion",
		"created": 1700000000,
		"model": "gpt-4",
		"choices": [{
			"index": 0,
			"message": {"role": "assistant", "content": "Hi there!"},
			"finish_reason": "stop"
		}],
		"usage": {
			"prompt_tokens": 10,
			"completion_tokens": 3,
			"total_tokens": 13
		}
	}`

	resp, err := a.ParseResponse(context.Background(), 200, []byte(body))
	require.NoError(t, err)

	assert.Equal(t, "chatcmpl-abc", resp.ID)
	assert.Equal(t, "gpt-4", resp.Model)
	assert.Equal(t, "Hi there!", resp.Content)
	assert.Equal(t, "stop", resp.FinishReason)
	assert.Equal(t, 10, resp.PromptTokens)
	assert.Equal(t, 3, resp.CompletionTokens)
	assert.Equal(t, 13, resp.TotalTokens)
}

// ---------------------------------------------------------------------------
// OpenAIAdapter.ParseResponse — upstream error
// ---------------------------------------------------------------------------

func TestOpenAIAdapter_ParseResponse_UpstreamError(t *testing.T) {
	a := &OpenAIAdapter{}
	body := `{
		"error": {
			"message": "The model does not exist",
			"type": "invalid_request_error",
			"code": "model_not_found"
		}
	}`

	resp, err := a.ParseResponse(context.Background(), 404, []byte(body))
	assert.Nil(t, resp)
	require.Error(t, err)

	ue, ok := err.(*UpstreamError)
	require.True(t, ok, "should return *UpstreamError")
	assert.Equal(t, 404, ue.StatusCode)
	assert.Contains(t, ue.Message, "model does not exist")
}

func TestOpenAIAdapter_ParseResponse_EmptyChoices(t *testing.T) {
	a := &OpenAIAdapter{}
	body := `{
		"id": "chatcmpl-abc",
		"object": "chat.completion",
		"model": "gpt-4",
		"choices": [],
		"usage": {"prompt_tokens": 5, "completion_tokens": 0, "total_tokens": 5}
	}`

	resp, err := a.ParseResponse(context.Background(), 200, []byte(body))
	if err == nil {
		assert.Equal(t, "", resp.Content)
	}
}

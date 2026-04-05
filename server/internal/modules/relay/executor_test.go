package relay

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/example/aall-api/server/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Mock Sender
// ---------------------------------------------------------------------------

type mockSender struct {
	// calls tracks each Send invocation's URL for verification
	calls []string
	// responses is a queue of responses to return in order
	responses []*UpstreamResponse
	// errors is a queue of errors to return in order
	errors []error
	// callIndex tracks the current position in the queue
	callIndex int
}

func (m *mockSender) Send(ctx context.Context, req *UpstreamRequest) (*UpstreamResponse, error) {
	m.calls = append(m.calls, req.URL)
	idx := m.callIndex
	m.callIndex++

	if idx < len(m.errors) && m.errors[idx] != nil {
		return nil, m.errors[idx]
	}
	if idx < len(m.responses) {
		return m.responses[idx], nil
	}
	return nil, fmt.Errorf("mock sender: no more responses configured")
}

// ---------------------------------------------------------------------------
// Mock ProviderAdapter
// ---------------------------------------------------------------------------

type mockAdapter struct {
	name string
}

func (a *mockAdapter) Name() string { return a.name }

func (a *mockAdapter) BuildHeaders(apiKey string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + apiKey}
}

func (a *mockAdapter) BuildRequest(ctx context.Context, req *ChatRequest) (string, []byte, error) {
	body, _ := json.Marshal(map[string]interface{}{
		"model":    req.Model,
		"messages": req.Messages,
	})
	return "/v1/chat/completions", body, nil
}

func (a *mockAdapter) ParseResponse(ctx context.Context, statusCode int, body []byte) (*ChatResponse, error) {
	if statusCode >= 400 {
		return nil, &UpstreamError{StatusCode: statusCode, Body: body, Message: "upstream error"}
	}
	return &ChatResponse{
		ID:               "test-id",
		Model:            "gpt-4",
		Content:          "Hello!",
		FinishReason:     "stop",
		PromptTokens:     10,
		CompletionTokens: 5,
		TotalTokens:      15,
	}, nil
}

// ---------------------------------------------------------------------------
// Mock ModelResolver for executor tests (no DB needed)
// ---------------------------------------------------------------------------

type mockResolver struct {
	channels []model.Channel
}

func (m *mockResolver) Resolve(modelName string) ([]model.Channel, error) {
	var matched []model.Channel
	for _, ch := range m.channels {
		if ch.Status != model.ChannelStatusHealthy {
			continue
		}
		for _, name := range strings.Split(ch.SupportedModels, ",") {
			if strings.TrimSpace(name) == modelName {
				matched = append(matched, ch)
				break
			}
		}
	}
	if len(matched) == 0 {
		return nil, &RelayError{
			StatusCode: 404,
			Type:       "invalid_request_error",
			Code:       "model_not_found",
			Message:    "model '" + modelName + "' is not available on any healthy channel",
		}
	}
	return matched, nil
}

// ---------------------------------------------------------------------------
// Helper: create executor with mock resolver and mock sender
// ---------------------------------------------------------------------------

func setupExecutorTest(t *testing.T, sender *mockSender, channels []model.Channel) *RelayExecutor {
	t.Helper()

	router := &mockResolver{channels: channels}
	selector := NewChannelSelector()

	registry := &mockRegistry{adapters: map[string]ProviderAdapter{
		"openai": &mockAdapter{name: "openai"},
	}}

	keyResolver := &passthroughKeyResolver{}

	return NewRelayExecutor(router, selector, sender, registry, keyResolver)
}

// passthroughKeyResolver returns APIKeys field as-is (for backward compat in tests).
type passthroughKeyResolver struct{}

func (r *passthroughKeyResolver) SelectKey(ch model.Channel) (string, error) {
	return ch.APIKeys, nil
}

// mockRegistry for testing
type mockRegistry struct {
	adapters map[string]ProviderAdapter
}

func (r *mockRegistry) Get(name string) (ProviderAdapter, error) {
	a, ok := r.adapters[name]
	if !ok {
		return nil, fmt.Errorf("unknown provider: %s", name)
	}
	return a, nil
}

func okResponse() *UpstreamResponse {
	body, _ := json.Marshal(map[string]interface{}{
		"id": "chatcmpl-test", "model": "gpt-4",
		"choices": []map[string]interface{}{
			{"index": 0, "message": map[string]string{"role": "assistant", "content": "Hello!"}, "finish_reason": "stop"},
		},
		"usage": map[string]int{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
	})
	return &UpstreamResponse{StatusCode: 200, Body: body, ContentType: "application/json"}
}

func errorResponse(statusCode int) *UpstreamResponse {
	body, _ := json.Marshal(map[string]interface{}{
		"error": map[string]string{"message": fmt.Sprintf("error %d", statusCode), "type": "server_error"},
	})
	return &UpstreamResponse{StatusCode: statusCode, Body: body, ContentType: "application/json"}
}

func chatRequest() *ChatRequest {
	return &ChatRequest{
		Model: "gpt-4",
		Messages: []Message{
			{Role: "user", Content: json.RawMessage(`"Hello"`)},
		},
		MaxTokens: 100,
	}
}

// ---------------------------------------------------------------------------
// Success: first attempt succeeds
// ---------------------------------------------------------------------------

func TestExecutor_Success_FirstAttempt(t *testing.T) {
	sender := &mockSender{
		responses: []*UpstreamResponse{okResponse()},
		errors:    []error{nil},
	}

	executor := setupExecutorTest(t, sender, []model.Channel{
		{Name: "ch1", Provider: "openai", BaseURL: "https://api.openai.com", SupportedModels: "gpt-4", Weight: 1, Status: model.ChannelStatusHealthy},
	})

	resp, err := executor.Execute(context.Background(), chatRequest())
	require.NoError(t, err)
	assert.Equal(t, "Hello!", resp.Content)
	assert.Equal(t, "stop", resp.FinishReason)
	assert.Len(t, sender.calls, 1)
}

// ---------------------------------------------------------------------------
// 5xx retry: first fails, same channel retry succeeds
// ---------------------------------------------------------------------------

func TestExecutor_5xx_RetrySameChannelSucceeds(t *testing.T) {
	sender := &mockSender{
		responses: []*UpstreamResponse{errorResponse(500), okResponse()},
		errors:    []error{nil, nil},
	}

	executor := setupExecutorTest(t, sender, []model.Channel{
		{Name: "ch1", Provider: "openai", BaseURL: "https://api.openai.com", SupportedModels: "gpt-4", Weight: 1, Status: model.ChannelStatusHealthy},
	})

	resp, err := executor.Execute(context.Background(), chatRequest())
	require.NoError(t, err)
	assert.Equal(t, "Hello!", resp.Content)
	assert.Len(t, sender.calls, 2) // 1 fail + 1 retry
}

// ---------------------------------------------------------------------------
// 5xx switch: both attempts on same channel fail, fallback succeeds
// ---------------------------------------------------------------------------

func TestExecutor_5xx_SwitchToFallbackSucceeds(t *testing.T) {
	sender := &mockSender{
		responses: []*UpstreamResponse{
			errorResponse(500), // ch1 attempt 1
			errorResponse(500), // ch1 retry
			okResponse(),       // ch2 attempt
		},
		errors: []error{nil, nil, nil},
	}

	executor := setupExecutorTest(t, sender, []model.Channel{
		{Name: "ch1", Provider: "openai", BaseURL: "https://a.com", SupportedModels: "gpt-4", Weight: 2, Status: model.ChannelStatusHealthy},
		{Name: "ch2", Provider: "openai", BaseURL: "https://b.com", SupportedModels: "gpt-4", Weight: 1, Status: model.ChannelStatusHealthy},
	})

	resp, err := executor.Execute(context.Background(), chatRequest())
	require.NoError(t, err)
	assert.Equal(t, "Hello!", resp.Content)
	assert.Len(t, sender.calls, 3) // 2 on ch1 + 1 on ch2
}

// ---------------------------------------------------------------------------
// 429 switch only: no same-channel retry, directly switch
// ---------------------------------------------------------------------------

func TestExecutor_429_SwitchOnly_NoRetry(t *testing.T) {
	sender := &mockSender{
		responses: []*UpstreamResponse{
			errorResponse(429), // ch1 → 429, should NOT retry same channel
			okResponse(),       // ch2 → success
		},
		errors: []error{nil, nil},
	}

	executor := setupExecutorTest(t, sender, []model.Channel{
		{Name: "ch1", Provider: "openai", BaseURL: "https://a.com", SupportedModels: "gpt-4", Weight: 2, Status: model.ChannelStatusHealthy},
		{Name: "ch2", Provider: "openai", BaseURL: "https://b.com", SupportedModels: "gpt-4", Weight: 1, Status: model.ChannelStatusHealthy},
	})

	resp, err := executor.Execute(context.Background(), chatRequest())
	require.NoError(t, err)
	assert.Equal(t, "Hello!", resp.Content)
	// Only 2 calls: ch1 once (no retry) + ch2 once
	assert.Len(t, sender.calls, 2)
}

// ---------------------------------------------------------------------------
// 400 return immediately: no retry, no switch
// ---------------------------------------------------------------------------

func TestExecutor_400_ReturnImmediately(t *testing.T) {
	sender := &mockSender{
		responses: []*UpstreamResponse{errorResponse(400)},
		errors:    []error{nil},
	}

	executor := setupExecutorTest(t, sender, []model.Channel{
		{Name: "ch1", Provider: "openai", BaseURL: "https://a.com", SupportedModels: "gpt-4", Weight: 1, Status: model.ChannelStatusHealthy},
		{Name: "ch2", Provider: "openai", BaseURL: "https://b.com", SupportedModels: "gpt-4", Weight: 1, Status: model.ChannelStatusHealthy},
	})

	resp, err := executor.Execute(context.Background(), chatRequest())
	assert.Nil(t, resp)
	require.Error(t, err)

	re, ok := err.(*RelayError)
	require.True(t, ok)
	assert.Equal(t, 400, re.StatusCode)

	// Only 1 call: no retry, no switch
	assert.Len(t, sender.calls, 1)
}

// ---------------------------------------------------------------------------
// All channels fail → 502 all_channels_failed
// ---------------------------------------------------------------------------

func TestExecutor_AllChannelsFail(t *testing.T) {
	sender := &mockSender{
		responses: []*UpstreamResponse{
			errorResponse(500), // ch1 attempt 1
			errorResponse(500), // ch1 retry
			errorResponse(500), // ch2 attempt
			errorResponse(500), // ch2 retry (if applicable)
		},
		errors: []error{nil, nil, nil, nil},
	}

	executor := setupExecutorTest(t, sender, []model.Channel{
		{Name: "ch1", Provider: "openai", BaseURL: "https://a.com", SupportedModels: "gpt-4", Weight: 1, Status: model.ChannelStatusHealthy},
		{Name: "ch2", Provider: "openai", BaseURL: "https://b.com", SupportedModels: "gpt-4", Weight: 1, Status: model.ChannelStatusHealthy},
	})

	resp, err := executor.Execute(context.Background(), chatRequest())
	assert.Nil(t, resp)
	require.Error(t, err)

	re, ok := err.(*RelayError)
	require.True(t, ok)
	assert.Equal(t, 502, re.StatusCode)
	assert.Equal(t, "all_channels_failed", re.Code)
}

// ---------------------------------------------------------------------------
// model_not_found → 404
// ---------------------------------------------------------------------------

func TestExecutor_ModelNotFound(t *testing.T) {
	sender := &mockSender{}

	executor := setupExecutorTest(t, sender, []model.Channel{
		{Name: "ch1", Provider: "openai", BaseURL: "https://a.com", SupportedModels: "gpt-4o", Weight: 1, Status: model.ChannelStatusHealthy},
	})

	req := chatRequest()
	req.Model = "nonexistent-model"

	resp, err := executor.Execute(context.Background(), req)
	assert.Nil(t, resp)
	require.Error(t, err)

	re, ok := err.(*RelayError)
	require.True(t, ok)
	assert.Equal(t, 404, re.StatusCode)
	assert.Equal(t, "model_not_found", re.Code)

	// No upstream calls should be made
	assert.Empty(t, sender.calls)
}

// ---------------------------------------------------------------------------
// Network error → retry then switch
// ---------------------------------------------------------------------------

func TestExecutor_NetworkError_RetryThenSwitch(t *testing.T) {
	sender := &mockSender{
		responses: []*UpstreamResponse{nil, nil, okResponse()},
		errors: []error{
			fmt.Errorf("dial tcp: connection refused"), // ch1 attempt 1
			fmt.Errorf("dial tcp: connection refused"), // ch1 retry
			nil, // ch2 success
		},
	}

	executor := setupExecutorTest(t, sender, []model.Channel{
		{Name: "ch1", Provider: "openai", BaseURL: "https://a.com", SupportedModels: "gpt-4", Weight: 2, Status: model.ChannelStatusHealthy},
		{Name: "ch2", Provider: "openai", BaseURL: "https://b.com", SupportedModels: "gpt-4", Weight: 1, Status: model.ChannelStatusHealthy},
	})

	resp, err := executor.Execute(context.Background(), chatRequest())
	require.NoError(t, err)
	assert.Equal(t, "Hello!", resp.Content)
	assert.Len(t, sender.calls, 3)
}

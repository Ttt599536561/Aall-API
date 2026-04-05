package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/example/aall-api/server/internal/modules/relay/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Mock RelayExecutor for handler tests
// ---------------------------------------------------------------------------

type mockExecutor struct {
	resp *ChatResponse
	err  error
}

func (m *mockExecutor) Execute(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	return m.resp, m.err
}

// ---------------------------------------------------------------------------
// Helper: create handler with mock executor
// ---------------------------------------------------------------------------

func setupHandlerTest(t *testing.T, exec *mockExecutor) (*Handler, *gin.Engine) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	// db is nil — tests don't exercise the updateLastUsedAt path
	handler := NewHandler(nil, exec)

	engine := gin.New()
	engine.POST("/v1/chat/completions", handler.ChatCompletions)
	return handler, engine
}

func doRequest(engine *gin.Engine, body interface{}) *httptest.ResponseRecorder {
	data, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}

// ---------------------------------------------------------------------------
// Normal request → 200 + OpenAI format response
// ---------------------------------------------------------------------------

func TestHandler_Success(t *testing.T) {
	exec := &mockExecutor{
		resp: &ChatResponse{
			ID: "chatcmpl-test", Model: "gpt-4",
			Content: "Hello!", FinishReason: "stop",
			PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15,
		},
	}
	_, engine := setupHandlerTest(t, exec)

	body := map[string]interface{}{
		"model":    "gpt-4",
		"messages": []map[string]string{{"role": "user", "content": "hi"}},
	}
	w := doRequest(engine, body)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp dto.OpenAIChatResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))

	assert.Equal(t, "chat.completion", resp.Object)
	assert.Equal(t, "gpt-4", resp.Model)
	assert.Len(t, resp.Choices, 1)
	assert.Equal(t, "Hello!", resp.Choices[0].Message.Content)
	assert.Equal(t, "stop", resp.Choices[0].FinishReason)
	assert.Equal(t, 10, resp.Usage.PromptTokens)
	assert.Equal(t, 5, resp.Usage.CompletionTokens)
	assert.Equal(t, 15, resp.Usage.TotalTokens)
}

// ---------------------------------------------------------------------------
// stream: true → 400 streaming_not_supported
// ---------------------------------------------------------------------------

func TestHandler_StreamNotSupported(t *testing.T) {
	exec := &mockExecutor{}
	_, engine := setupHandlerTest(t, exec)

	body := map[string]interface{}{
		"model":    "gpt-4",
		"messages": []map[string]string{{"role": "user", "content": "hi"}},
		"stream":   true,
	}
	w := doRequest(engine, body)

	assert.Equal(t, http.StatusBadRequest, w.Code)

	var errResp dto.OpenAIErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &errResp))
	assert.Equal(t, "streaming_not_supported", errResp.Error.Code)
	assert.Equal(t, "invalid_request_error", errResp.Error.Type)
}

// ---------------------------------------------------------------------------
// Empty model → 400 model_required
// ---------------------------------------------------------------------------

func TestHandler_EmptyModel(t *testing.T) {
	exec := &mockExecutor{}
	_, engine := setupHandlerTest(t, exec)

	body := map[string]interface{}{
		"messages": []map[string]string{{"role": "user", "content": "hi"}},
	}
	w := doRequest(engine, body)

	assert.Equal(t, http.StatusBadRequest, w.Code)

	var errResp dto.OpenAIErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &errResp))
	assert.Equal(t, "model_required", errResp.Error.Code)
}

// ---------------------------------------------------------------------------
// Invalid JSON body → 400 invalid_body
// ---------------------------------------------------------------------------

func TestHandler_InvalidJSON(t *testing.T) {
	exec := &mockExecutor{}
	_, engine := setupHandlerTest(t, exec)

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader([]byte("not json")))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)

	var errResp dto.OpenAIErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &errResp))
	assert.Equal(t, "invalid_body", errResp.Error.Code)
}

// ---------------------------------------------------------------------------
// Executor returns RelayError → corresponding HTTP status + OpenAI error
// ---------------------------------------------------------------------------

func TestHandler_ExecutorRelayError(t *testing.T) {
	tests := []struct {
		name       string
		relayErr   *RelayError
		expectCode int
	}{
		{
			name: "model_not_found",
			relayErr: &RelayError{
				StatusCode: 404, Type: "invalid_request_error",
				Code: "model_not_found", Message: "model not found",
			},
			expectCode: 404,
		},
		{
			name: "all_channels_failed",
			relayErr: &RelayError{
				StatusCode: 502, Type: "server_error",
				Code: "all_channels_failed", Message: "all channels failed",
			},
			expectCode: 502,
		},
		{
			name: "upstream_error_429",
			relayErr: &RelayError{
				StatusCode: 429, Type: "upstream_error",
				Code: "upstream_error", Message: "rate limited",
			},
			expectCode: 429,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exec := &mockExecutor{err: tt.relayErr}
			_, engine := setupHandlerTest(t, exec)

			body := map[string]interface{}{
				"model":    "gpt-4",
				"messages": []map[string]string{{"role": "user", "content": "hi"}},
			}
			w := doRequest(engine, body)

			assert.Equal(t, tt.expectCode, w.Code)

			var errResp dto.OpenAIErrorResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &errResp))
			assert.Equal(t, tt.relayErr.Code, errResp.Error.Code)
			assert.Equal(t, tt.relayErr.Type, errResp.Error.Type)
			assert.Equal(t, tt.relayErr.Message, errResp.Error.Message)
		})
	}
}

// ---------------------------------------------------------------------------
// Executor returns generic error → 500 internal_error
// ---------------------------------------------------------------------------

func TestHandler_ExecutorGenericError(t *testing.T) {
	exec := &mockExecutor{err: assert.AnError}
	_, engine := setupHandlerTest(t, exec)

	body := map[string]interface{}{
		"model":    "gpt-4",
		"messages": []map[string]string{{"role": "user", "content": "hi"}},
	}
	w := doRequest(engine, body)

	assert.Equal(t, http.StatusInternalServerError, w.Code)

	var errResp dto.OpenAIErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &errResp))
	assert.Equal(t, "internal_error", errResp.Error.Code)
	assert.Equal(t, "server_error", errResp.Error.Type)
}

package channels

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/example/aall-api/server/internal/model"
	"github.com/example/aall-api/server/internal/security"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testerEncKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return key
}

func testerEncryptKeys(t *testing.T, keys []string, encKey []byte) string {
	t.Helper()
	data, err := json.Marshal(keys)
	require.NoError(t, err)
	encrypted, err := security.EncryptString(string(data), encKey)
	require.NoError(t, err)
	return encrypted
}

// ---------------------------------------------------------------------------
// Test — upstream returns 200
// ---------------------------------------------------------------------------

func TestChannelTester_Success(t *testing.T) {
	// Mock upstream server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id":    "chatcmpl-test",
			"model": "gpt-4o",
			"choices": []map[string]interface{}{
				{"message": map[string]string{"role": "assistant", "content": "Hi"}, "finish_reason": "stop"},
			},
		})
	}))
	defer server.Close()

	encKey := testerEncKey(t)
	tester := NewChannelTester(encKey)

	ch := &model.Channel{
		Provider:        "openai",
		BaseURL:         server.URL,
		APIKeys:         testerEncryptKeys(t, []string{"sk-test-key1234567"}, encKey),
		SupportedModels: "gpt-4o,gpt-3.5-turbo",
		Status:          model.StatusActive,
	}

	result := tester.Test(ch)
	assert.True(t, result.Success)
	assert.Greater(t, result.LatencyMs, int64(0))
	assert.Empty(t, result.Error)
}

// ---------------------------------------------------------------------------
// Test — upstream returns error
// ---------------------------------------------------------------------------

func TestChannelTester_UpstreamError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"error": map[string]string{"message": "invalid api key"},
		})
	}))
	defer server.Close()

	encKey := testerEncKey(t)
	tester := NewChannelTester(encKey)

	ch := &model.Channel{
		Provider:        "openai",
		BaseURL:         server.URL,
		APIKeys:         testerEncryptKeys(t, []string{"sk-invalid-key123"}, encKey),
		SupportedModels: "gpt-4o",
		Status:          model.StatusActive,
	}

	result := tester.Test(ch)
	assert.False(t, result.Success)
	assert.NotEmpty(t, result.Error)
}

// ---------------------------------------------------------------------------
// Test — network error (unreachable host)
// ---------------------------------------------------------------------------

func TestChannelTester_NetworkError(t *testing.T) {
	encKey := testerEncKey(t)
	tester := NewChannelTester(encKey)

	ch := &model.Channel{
		Provider:        "openai",
		BaseURL:         "http://127.0.0.1:1", // unreachable port
		APIKeys:         testerEncryptKeys(t, []string{"sk-test-key1234567"}, encKey),
		SupportedModels: "gpt-4o",
		Status:          model.StatusActive,
	}

	result := tester.Test(ch)
	assert.False(t, result.Success)
	assert.NotEmpty(t, result.Error)
}

// ---------------------------------------------------------------------------
// Test — decryption failure
// ---------------------------------------------------------------------------

func TestChannelTester_DecryptionError(t *testing.T) {
	encKey := testerEncKey(t)
	wrongKey := testerEncKey(t)
	tester := NewChannelTester(wrongKey)

	ch := &model.Channel{
		Provider:        "openai",
		BaseURL:         "https://api.openai.com",
		APIKeys:         testerEncryptKeys(t, []string{"sk-test-key1234567"}, encKey),
		SupportedModels: "gpt-4o",
		Status:          model.StatusActive,
	}

	result := tester.Test(ch)
	assert.False(t, result.Success)
	assert.Contains(t, result.Error, "decrypt")
}

// ---------------------------------------------------------------------------
// Test — anthropic provider uses correct path
// ---------------------------------------------------------------------------

func TestChannelTester_AnthropicPath(t *testing.T) {
	var receivedPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id":    "msg-test",
			"model": "claude-sonnet-4-20250514",
			"content": []map[string]interface{}{
				{"type": "text", "text": "Hi"},
			},
		})
	}))
	defer server.Close()

	encKey := testerEncKey(t)
	tester := NewChannelTester(encKey)

	ch := &model.Channel{
		Provider:        "anthropic",
		BaseURL:         server.URL,
		APIKeys:         testerEncryptKeys(t, []string{"sk-ant-key1234567"}, encKey),
		SupportedModels: "claude-sonnet-4-20250514",
		Status:          model.StatusActive,
	}

	result := tester.Test(ch)
	assert.True(t, result.Success)
	assert.Equal(t, "/v1/messages", receivedPath)
}

// ---------------------------------------------------------------------------
// Test — no models configured
// ---------------------------------------------------------------------------

func TestChannelTester_NoModels(t *testing.T) {
	encKey := testerEncKey(t)
	tester := NewChannelTester(encKey)

	ch := &model.Channel{
		Provider:        "openai",
		BaseURL:         "https://api.openai.com",
		APIKeys:         testerEncryptKeys(t, []string{"sk-test-key1234567"}, encKey),
		SupportedModels: "",
		Status:          model.StatusActive,
	}

	result := tester.Test(ch)
	assert.False(t, result.Success)
	assert.Contains(t, result.Error, "no models")
}

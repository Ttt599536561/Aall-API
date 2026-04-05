package channels

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/example/aall-api/server/internal/model"
	"github.com/example/aall-api/server/internal/security"
)

// TestResult holds the outcome of a channel connectivity test.
type TestResult struct {
	Success   bool   `json:"success"`
	LatencyMs int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
}

// ChannelTester sends a minimal request to verify channel API key validity.
type ChannelTester struct {
	encryptionKey []byte
	httpClient    *http.Client
}

func NewChannelTester(encryptionKey []byte) *ChannelTester {
	return &ChannelTester{
		encryptionKey: encryptionKey,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Test sends a minimal chat request to the channel and returns the result.
func (t *ChannelTester) Test(channel *model.Channel) TestResult {
	// Decrypt keys
	keys, err := t.decryptKeys(channel.APIKeys)
	if err != nil {
		return TestResult{Success: false, Error: fmt.Sprintf("failed to decrypt API keys: %v", err)}
	}
	if len(keys) == 0 {
		return TestResult{Success: false, Error: "no API keys configured"}
	}

	// Get first model
	firstModel := getFirstModel(channel.SupportedModels)
	if firstModel == "" {
		return TestResult{Success: false, Error: "no models configured"}
	}

	// Build request based on provider
	reqURL, body, headers := t.buildTestRequest(channel.Provider, channel.BaseURL, keys[0], firstModel)

	req, err := http.NewRequest("POST", reqURL, bytes.NewReader(body))
	if err != nil {
		return TestResult{Success: false, Error: fmt.Sprintf("failed to create request: %v", err)}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	start := time.Now()
	resp, err := t.httpClient.Do(req)
	latency := time.Since(start).Milliseconds()

	if err != nil {
		return TestResult{Success: false, LatencyMs: latency, Error: fmt.Sprintf("request failed: %v", err)}
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	if resp.StatusCode >= 400 {
		return TestResult{
			Success:   false,
			LatencyMs: latency,
			Error:     fmt.Sprintf("upstream returned HTTP %d", resp.StatusCode),
		}
	}

	return TestResult{Success: true, LatencyMs: latency}
}

func (t *ChannelTester) decryptKeys(encrypted string) ([]string, error) {
	if encrypted == "" {
		return nil, nil
	}
	decrypted, err := security.DecryptString(encrypted, t.encryptionKey)
	if err != nil {
		return nil, err
	}
	var keys []string
	if err := json.Unmarshal([]byte(decrypted), &keys); err != nil {
		return nil, err
	}
	return keys, nil
}

func (t *ChannelTester) buildTestRequest(provider, baseURL, apiKey, modelName string) (string, []byte, map[string]string) {
	baseURL = strings.TrimRight(baseURL, "/")
	headers := map[string]string{"Content-Type": "application/json"}

	switch provider {
	case model.ProviderAnthropic:
		headers["x-api-key"] = apiKey
		headers["anthropic-version"] = "2023-06-01"
		body, _ := json.Marshal(map[string]interface{}{
			"model":      modelName,
			"max_tokens": 5,
			"messages":   []map[string]string{{"role": "user", "content": "Hi"}},
		})
		return baseURL + "/v1/messages", body, headers

	case model.ProviderGemini:
		body, _ := json.Marshal(map[string]interface{}{
			"contents": []map[string]interface{}{
				{"parts": []map[string]string{{"text": "Hi"}}},
			},
		})
		return baseURL + "/v1beta/models/" + modelName + ":generateContent?key=" + apiKey, body, headers

	default:
		// OpenAI-compatible format: openai, deepseek, glm, qwen, kimi, minimax
		headers["Authorization"] = "Bearer " + apiKey
		body, _ := json.Marshal(map[string]interface{}{
			"model":      modelName,
			"max_tokens": 5,
			"messages":   []map[string]string{{"role": "user", "content": "Hi"}},
		})
		return baseURL + "/v1/chat/completions", body, headers
	}
}

func getFirstModel(supportedModels string) string {
	if strings.TrimSpace(supportedModels) == "" {
		return ""
	}
	parts := strings.SplitN(supportedModels, ",", 2)
	return strings.TrimSpace(parts[0])
}

package relay

import (
	"context"
	"encoding/json"
)

// ---------------------------------------------------------------------------
// Internal representations (provider-agnostic)
// ---------------------------------------------------------------------------

type ChatRequest struct {
	Model       string
	Messages    []Message
	MaxTokens   int
	Temperature *float64
	TopP        *float64
	Stop        []string
}

type Message struct {
	Role    string
	Content json.RawMessage
}

// ContentAsText extracts plain text from Content.
// Handles both "hello" (string) and [{"type":"text","text":"hello"}] (array) formats.
func (m *Message) ContentAsText() string {
	if m.Content == nil {
		return ""
	}

	// Try as string first
	var s string
	if err := json.Unmarshal(m.Content, &s); err == nil {
		return s
	}

	// Try as []ContentPart
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(m.Content, &parts); err == nil {
		var text string
		for _, p := range parts {
			if p.Type == "text" {
				text += p.Text
			}
		}
		return text
	}

	return ""
}

type ChatResponse struct {
	ID               string
	Model            string
	Content          string
	FinishReason     string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

// ---------------------------------------------------------------------------
// Provider adapter interface
// ---------------------------------------------------------------------------

type ProviderAdapter interface {
	Name() string
	BuildHeaders(apiKey string) map[string]string
	BuildRequest(ctx context.Context, req *ChatRequest) (path string, body []byte, err error)
	ParseResponse(ctx context.Context, statusCode int, body []byte) (*ChatResponse, error)
}

// ---------------------------------------------------------------------------
// Executor interface (used by handler, enables mocking in tests)
// ---------------------------------------------------------------------------

type Executor interface {
	Execute(ctx context.Context, req *ChatRequest) (*ChatResponse, error)
}

// ---------------------------------------------------------------------------
// Provider registry interface (enables mocking in tests)
// ---------------------------------------------------------------------------

type ProviderRegistryLookup interface {
	Get(name string) (ProviderAdapter, error)
}

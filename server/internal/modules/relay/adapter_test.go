package relay

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
)

// ---------------------------------------------------------------------------
// Message.ContentAsText()
// ---------------------------------------------------------------------------

func TestContentAsText_StringContent(t *testing.T) {
	m := Message{
		Role:    "user",
		Content: json.RawMessage(`"hello world"`),
	}
	assert.Equal(t, "hello world", m.ContentAsText())
}

func TestContentAsText_ArraySingleTextPart(t *testing.T) {
	m := Message{
		Role:    "user",
		Content: json.RawMessage(`[{"type":"text","text":"hello"}]`),
	}
	assert.Equal(t, "hello", m.ContentAsText())
}

func TestContentAsText_ArrayMultipleTextParts(t *testing.T) {
	m := Message{
		Role:    "user",
		Content: json.RawMessage(`[{"type":"text","text":"Hello "},{"type":"text","text":"world!"}]`),
	}
	assert.Equal(t, "Hello world!", m.ContentAsText())
}

func TestContentAsText_ArrayMixedParts(t *testing.T) {
	// image_url parts should be skipped, only text parts extracted
	m := Message{
		Role:    "user",
		Content: json.RawMessage(`[{"type":"text","text":"describe this"},{"type":"image_url","image_url":{"url":"http://x.png"}}]`),
	}
	assert.Equal(t, "describe this", m.ContentAsText())
}

func TestContentAsText_EmptyString(t *testing.T) {
	m := Message{
		Role:    "user",
		Content: json.RawMessage(`""`),
	}
	assert.Equal(t, "", m.ContentAsText())
}

func TestContentAsText_EmptyArray(t *testing.T) {
	m := Message{
		Role:    "user",
		Content: json.RawMessage(`[]`),
	}
	assert.Equal(t, "", m.ContentAsText())
}

func TestContentAsText_NilContent(t *testing.T) {
	m := Message{
		Role:    "user",
		Content: nil,
	}
	assert.Equal(t, "", m.ContentAsText())
}

func TestContentAsText_InvalidJSON(t *testing.T) {
	m := Message{
		Role:    "user",
		Content: json.RawMessage(`not valid json`),
	}
	assert.Equal(t, "", m.ContentAsText())
}

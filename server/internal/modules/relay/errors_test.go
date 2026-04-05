package relay

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

// ---------------------------------------------------------------------------
// ClassifyError
// ---------------------------------------------------------------------------

func TestClassifyError_5xx_RetryThenSwitch(t *testing.T) {
	tests := []int{500, 502, 503, 504}
	for _, code := range tests {
		t.Run(fmt.Sprintf("status_%d", code), func(t *testing.T) {
			err := &UpstreamError{StatusCode: code, Message: "server error"}
			assert.Equal(t, ActionRetryThenSwitch, ClassifyError(err))
		})
	}
}

func TestClassifyError_NetworkError_RetryThenSwitch(t *testing.T) {
	err := fmt.Errorf("dial tcp: connection refused")
	assert.Equal(t, ActionRetryThenSwitch, ClassifyError(err))
}

func TestClassifyError_429_SwitchOnly(t *testing.T) {
	err := &UpstreamError{StatusCode: 429, Message: "rate limited"}
	assert.Equal(t, ActionSwitchOnly, ClassifyError(err))
}

func TestClassifyError_4xx_ReturnImmediately(t *testing.T) {
	tests := []struct {
		code int
		name string
	}{
		{400, "bad_request"},
		{401, "unauthorized"},
		{403, "forbidden"},
		{404, "not_found"},
		{422, "unprocessable_entity"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := &UpstreamError{StatusCode: tt.code, Message: tt.name}
			assert.Equal(t, ActionReturnImmediately, ClassifyError(err))
		})
	}
}

// ---------------------------------------------------------------------------
// RelayError implements error interface
// ---------------------------------------------------------------------------

func TestRelayError_ErrorString(t *testing.T) {
	err := &RelayError{
		StatusCode: 404,
		Type:       "invalid_request_error",
		Code:       "model_not_found",
		Message:    "model 'gpt-5' is not available",
	}
	s := err.Error()
	assert.Contains(t, s, "404")
	assert.Contains(t, s, "model_not_found")
}

func TestUpstreamError_ErrorString(t *testing.T) {
	err := &UpstreamError{
		StatusCode: 502,
		Message:    "bad gateway",
	}
	s := err.Error()
	assert.Contains(t, s, "502")
	assert.Contains(t, s, "bad gateway")
}

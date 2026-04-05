package relay

import "fmt"

// ---------------------------------------------------------------------------
// RelayError — returned to client in OpenAI-compatible format
// ---------------------------------------------------------------------------

type RelayError struct {
	StatusCode int
	Type       string
	Code       string
	Message    string
}

func (e *RelayError) Error() string {
	return fmt.Sprintf("[%d] %s: %s", e.StatusCode, e.Code, e.Message)
}

// ---------------------------------------------------------------------------
// UpstreamError — received from upstream provider
// ---------------------------------------------------------------------------

type UpstreamError struct {
	StatusCode int
	Body       []byte
	Message    string
}

func (e *UpstreamError) Error() string {
	return fmt.Sprintf("upstream returned %d: %s", e.StatusCode, e.Message)
}

// ---------------------------------------------------------------------------
// Error classification for retry logic
// ---------------------------------------------------------------------------

type ErrorAction int

const (
	ActionRetryThenSwitch   ErrorAction = iota // 5xx, timeout, network → retry same channel, then switch
	ActionSwitchOnly                            // 429 → skip same-channel retry, switch directly
	ActionReturnImmediately                     // 4xx (except 429) → return to client
)

func ClassifyError(err error) ErrorAction {
	if ue, ok := err.(*UpstreamError); ok {
		switch {
		case ue.StatusCode == 429:
			return ActionSwitchOnly
		case ue.StatusCode >= 400 && ue.StatusCode < 500:
			return ActionReturnImmediately
		default:
			return ActionRetryThenSwitch
		}
	}
	// Network errors, timeouts, etc.
	return ActionRetryThenSwitch
}

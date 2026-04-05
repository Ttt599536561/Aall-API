package relay

import (
	"context"

	"github.com/example/aall-api/server/internal/model"
)

type RelayExecutor struct {
	router      ModelResolver
	selector    *ChannelSelector
	sender      Sender
	registry    ProviderRegistryLookup
	keyResolver KeyResolver
}

func NewRelayExecutor(router ModelResolver, selector *ChannelSelector, sender Sender, registry ProviderRegistryLookup, keyResolver KeyResolver) *RelayExecutor {
	return &RelayExecutor{
		router:      router,
		selector:    selector,
		sender:      sender,
		registry:    registry,
		keyResolver: keyResolver,
	}
}

func (e *RelayExecutor) Execute(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	// 1. Find channels for this model
	channels, err := e.router.Resolve(req.Model)
	if err != nil {
		return nil, err
	}

	// 2. Weighted round-robin selection
	selected, fallbacks := e.selector.Select(channels)

	// 3. Try primary channel
	resp, err := e.tryChannel(ctx, selected, req)
	if err == nil {
		return resp, nil
	}

	action := ClassifyError(err)

	// 4. Unrecoverable → return immediately
	if action == ActionReturnImmediately {
		return nil, e.toRelayError(err)
	}

	// 5. Retryable → retry same channel once (skip for 429)
	if action == ActionRetryThenSwitch {
		resp, err = e.tryChannel(ctx, selected, req)
		if err == nil {
			return resp, nil
		}
	}

	// 6. Try fallback channels
	for _, fb := range fallbacks {
		resp, err = e.tryChannel(ctx, fb, req)
		if err == nil {
			return resp, nil
		}
		if ClassifyError(err) == ActionReturnImmediately {
			return nil, e.toRelayError(err)
		}
	}

	// 7. All failed
	return nil, &RelayError{
		StatusCode: 502,
		Type:       "server_error",
		Code:       "all_channels_failed",
		Message:    "all available channels failed to process the request",
	}
}

func (e *RelayExecutor) tryChannel(ctx context.Context, ch model.Channel, req *ChatRequest) (*ChatResponse, error) {
	adapter, err := e.registry.Get(ch.Provider)
	if err != nil {
		// Unknown provider is a configuration error — return immediately, don't retry
		return nil, &UpstreamError{StatusCode: 400, Message: "unsupported provider: " + ch.Provider}
	}

	// Select API key via round-robin
	apiKey, err := e.keyResolver.SelectKey(ch)
	if err != nil {
		// Key decryption/config error — return immediately
		return nil, &UpstreamError{StatusCode: 500, Message: "channel configuration error"}
	}

	path, body, err := adapter.BuildRequest(ctx, req)
	if err != nil {
		return nil, err
	}

	headers := adapter.BuildHeaders(apiKey)
	upstreamReq := &UpstreamRequest{
		URL:     ch.BaseURL + path,
		Body:    body,
		Headers: headers,
	}

	upstreamResp, err := e.sender.Send(ctx, upstreamReq)
	if err != nil {
		return nil, err // network error / timeout
	}

	// Let the adapter's ParseResponse handle both success and error status codes.
	return adapter.ParseResponse(ctx, upstreamResp.StatusCode, upstreamResp.Body)
}

func (e *RelayExecutor) toRelayError(err error) *RelayError {
	if ue, ok := err.(*UpstreamError); ok {
		return &RelayError{
			StatusCode: ue.StatusCode,
			Type:       "upstream_error",
			Code:       "upstream_error",
			Message:    ue.Message,
		}
	}
	return &RelayError{
		StatusCode: 500,
		Type:       "server_error",
		Code:       "internal_error",
		Message:    err.Error(),
	}
}

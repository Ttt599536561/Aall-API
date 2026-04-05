package relay

import (
	"context"
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

// ---------------------------------------------------------------------------
// Sender interface
// ---------------------------------------------------------------------------

type Sender interface {
	Send(ctx context.Context, req *UpstreamRequest) (*UpstreamResponse, error)
}

type UpstreamRequest struct {
	URL     string
	Body    []byte
	Headers map[string]string
}

type UpstreamResponse struct {
	StatusCode  int
	Body        []byte
	ContentType string
}

// ---------------------------------------------------------------------------
// HTTPSender implementation
// ---------------------------------------------------------------------------

type HTTPSender struct {
	client *http.Client
}

func NewHTTPSender() *HTTPSender {
	return &HTTPSender{
		client: &http.Client{
			Timeout: 120 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     90 * time.Second,
				DialContext: (&net.Dialer{
					Timeout:   10 * time.Second,
					KeepAlive: 30 * time.Second,
				}).DialContext,
			},
		},
	}
}

func (s *HTTPSender) Send(ctx context.Context, req *UpstreamRequest) (*UpstreamResponse, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, req.URL, bytes.NewReader(req.Body))
	if err != nil {
		return nil, fmt.Errorf("build upstream request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	for k, v := range req.Headers {
		httpReq.Header.Set(k, v)
	}

	resp, err := s.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("upstream request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("read upstream response: %w", err)
	}

	return &UpstreamResponse{
		StatusCode:  resp.StatusCode,
		Body:        body,
		ContentType: resp.Header.Get("Content-Type"),
	}, nil
}

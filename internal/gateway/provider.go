package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
)

const (
	maxReplyBytes   = 10 << 20
	completeTimeout = 60 * time.Second
)

// Message is one chat message.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Request is the supported subset of an OpenAI chat completion request.
type Request struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Stream   bool      `json:"stream,omitempty"`
}

// Provider sends a chat request to a model.
type Provider interface {
	// Complete returns the whole reply as OpenAI chat completion JSON.
	Complete(ctx context.Context, req Request) (json.RawMessage, error)
	// Stream returns the reply as server-sent events. The caller closes it.
	// Cancelling ctx stops the request.
	Stream(ctx context.Context, req Request) (io.ReadCloser, error)
}

// HTTPProvider calls an OpenAI-style /v1/chat/completions endpoint without
// authentication, which is enough for the mock provider.
type HTTPProvider struct {
	url    string
	client *http.Client
}

// NewHTTPProvider returns a Provider for the server at baseURL.
func NewHTTPProvider(baseURL string, client *http.Client) *HTTPProvider {
	return &HTTPProvider{
		url:    strings.TrimRight(baseURL, "/") + "/v1/chat/completions",
		client: client,
	}
}

// Complete implements Provider.
func (p *HTTPProvider) Complete(ctx context.Context, r Request) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, completeTimeout)
	defer cancel()
	resp, err := p.send(ctx, r)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	reply, err := io.ReadAll(io.LimitReader(resp.Body, maxReplyBytes))
	if err != nil {
		return nil, fmt.Errorf("read provider reply: %w", err)
	}
	if !json.Valid(reply) {
		return nil, errors.New("provider returned invalid JSON")
	}
	return reply, nil
}

// Stream implements Provider.
func (p *HTTPProvider) Stream(ctx context.Context, r Request) (io.ReadCloser, error) {
	resp, err := p.send(ctx, r)
	if err != nil {
		return nil, err
	}
	if t, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); t != "text/event-stream" {
		resp.Body.Close()
		return nil, errors.New("provider did not return an event stream")
	}
	return resp.Body, nil
}

// send posts r and returns the response if its status is 200.
func (p *HTTPProvider) send(ctx context.Context, r Request) (*http.Response, error) {
	body, err := json.Marshal(r)
	if err != nil {
		return nil, fmt.Errorf("encode provider request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build provider request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call provider: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("provider returned status %d", resp.StatusCode)
	}
	return resp, nil
}

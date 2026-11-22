package alert

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"project-sentinel/internal/cleanup"
	"time"
)

// WebhookSink dispatches alerts as JSON payloads to a configured HTTP webhook URL.
type WebhookSink struct {
	url        string
	httpClient *http.Client
	timeout    time.Duration
}

// WebhookOption configures a WebhookSink.
type WebhookOption func(*WebhookSink)

// WithHTTPClient overrides the HTTP client used for webhook requests.
func WithHTTPClient(client *http.Client) WebhookOption {
	return func(w *WebhookSink) {
		if client != nil {
			w.httpClient = client
		}
	}
}

// WithWebhookTimeout overrides the request timeout for webhook dispatches.
func WithWebhookTimeout(timeout time.Duration) WebhookOption {
	return func(w *WebhookSink) {
		if timeout > 0 {
			w.timeout = timeout
		}
	}
}

// NewWebhookSink creates a new WebhookSink for the given target URL.
func NewWebhookSink(targetURL string, opts ...WebhookOption) *WebhookSink {
	sink := &WebhookSink{
		url: targetURL,
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
		timeout: 5 * time.Second,
	}
	for _, opt := range opts {
		opt(sink)
	}
	if sink.timeout > 0 && sink.httpClient != nil {
		sink.httpClient.Timeout = sink.timeout
	}
	return sink
}

// URL returns the configured target URL.
func (w *WebhookSink) URL() string {
	return w.url
}

// Send serializes the alert to JSON and executes an HTTP POST to the target URL.
func (w *WebhookSink) Send(ctx context.Context, alert Alert) error {
	if w.url == "" {
		return errors.New("webhook url is required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	payload, err := json.Marshal(alert)
	if err != nil {
		return fmt.Errorf("marshal webhook payload: %w", err)
	}

	timeout := w.timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, w.url, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create webhook request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Project-Sentinel-AlertDispatcher/1.0")

	resp, err := w.httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("dispatch webhook to %q: %w", w.url, err)
	}
	defer cleanup.Close(resp.Body)
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook endpoint %q responded with HTTP %d", w.url, resp.StatusCode)
	}
	return nil
}

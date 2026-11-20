// Package explain summarizes recorded evidence downstream of detection.
package explain

import (
	"context"
	"errors"
	"time"

	"project-sentinel/internal/core"
)

// Result identifies generated text and its provenance. It never changes risk or review status.
type Result struct {
	ChangeID           string `json:"changeId"`
	Text               string `json:"text"`
	Source             string `json:"source"`
	Model              string `json:"model,omitempty"`
	Fallback           bool   `json:"fallback"`
	FallbackReason     string `json:"fallbackReason,omitempty"`
	ProviderHTTPStatus int    `json:"providerHttpStatus,omitempty"`
	BaselineAvailable  bool   `json:"baselineAvailable"`
}

// Explainer accepts a recorded finding and an optional current baseline snapshot.
type Explainer interface {
	Explain(context.Context, core.BehavioralChange, *core.BaselineSnapshot) (Result, error)
}

// Config holds settings used to initialize this package's service.
type Config struct {
	APIKey   string
	Endpoint string // Full HTTP chat-completions URL; no provider chosen by default.
	Model    string
	Timeout  time.Duration
}

// Service coordinates this package's runtime operations and state.
type Service struct{ provider Explainer }

// New initializes this package's service with the supplied dependencies.
func New(cfg Config) (*Service, error) {
	s := &Service{}
	if cfg.APIKey != "" {
		provider, err := NewLLM(cfg)
		if err != nil {
			return nil, err
		}
		s.provider = provider
	}
	return s, nil
}

// Explain uses templates without a key. Provider failures fall back locally;
// cancellation of the caller's request is propagated rather than masked.
func (s *Service) Explain(ctx context.Context, c core.BehavioralChange, b *core.BaselineSnapshot) (Result, error) {
	local, err := (Template{}).Explain(ctx, c, b)
	if err != nil {
		return Result{}, err
	}
	if s.provider == nil || len(c.Evidence) == 0 {
		return local, nil
	}
	result, err := s.provider.Explain(ctx, c, b)
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	if err == nil {
		return result, nil
	}
	local.Fallback = true
	local.FallbackReason = "provider_unavailable"
	var providerErr *providerError
	if errors.As(err, &providerErr) {
		local.FallbackReason = providerErr.reason
		local.ProviderHTTPStatus = providerErr.status
	}
	if errors.Is(err, context.DeadlineExceeded) {
		local.FallbackReason = "provider_timeout"
	}
	return local, nil
}

// providerError exposes only controlled categories/status codes, never response bodies or URLs.
type providerError struct {
	reason string
	status int
}

func (e *providerError) Error() string { return e.reason }
func providerFailure(reason string, status int) error {
	return &providerError{reason: reason, status: status}
}

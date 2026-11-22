package health

import (
	"context"
	"time"

	"project-sentinel/internal/config"
)

// Report contains a service health or evaluation result snapshot.
type Report struct {
	Service string
	Ready   bool
	Message string
	Checked time.Time
}

// Checker evaluates whether the Sentinel process has enough config to start.
type Checker struct {
	config config.Config
}

// NewChecker creates a health checker from runtime configuration.
func NewChecker(cfg config.Config) Checker {
	return Checker{config: cfg}
}

// Check returns a point-in-time readiness report, respecting context cancellation.
func (c Checker) Check(ctx context.Context) Report {
	select {
	case <-ctx.Done():
		return Report{
			Service: c.config.ServiceName,
			Ready:   false,
			Message: ctx.Err().Error(),
			Checked: time.Now().UTC(),
		}
	default:
	}

	if c.config.ServiceName == "" {
		return Report{
			Service: c.config.ServiceName,
			Ready:   false,
			Message: "service name is required",
			Checked: time.Now().UTC(),
		}
	}

	return Report{
		Service: c.config.ServiceName,
		Ready:   true,
		Message: "startup checks passed",
		Checked: time.Now().UTC(),
	}
}

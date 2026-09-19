package collect

import (
	"context"
	"errors"

	"project-sentinel/internal/core"
)

// ErrNoObservations is returned when a collection pass produces no metadata.
var ErrNoObservations = errors.New("no observations collected")

// Collector normalizes a network metadata source into core observations.
type Collector interface {
	Collect(ctx context.Context) ([]core.Observation, error)
}

// CollectorFunc adapts a function into a Collector.
type CollectorFunc func(ctx context.Context) ([]core.Observation, error)

// Collect calls the wrapped collection function.
func (f CollectorFunc) Collect(ctx context.Context) ([]core.Observation, error) {
	return f(ctx)
}

// ValidateObservations verifies that a collection batch is non-empty and usable.
func ValidateObservations(observations []core.Observation) error {
	if len(observations) == 0 {
		return ErrNoObservations
	}

	for _, observation := range observations {
		if err := observation.Validate(); err != nil {
			return err
		}
	}
	return nil
}

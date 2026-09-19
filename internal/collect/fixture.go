package collect

import (
	"context"

	"project-sentinel/internal/core"
)

// FixtureCollector replays predefined observations for deterministic development.
type FixtureCollector struct {
	observations []core.Observation
}

// NewFixtureCollector creates a collector for imported fixture data.
func NewFixtureCollector(observations []core.Observation) FixtureCollector {
	copied := append([]core.Observation(nil), observations...)
	return FixtureCollector{observations: copied}
}

// Collect returns a validated copy of the configured observations.
func (c FixtureCollector) Collect(ctx context.Context) ([]core.Observation, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	observations := append([]core.Observation(nil), c.observations...)
	if err := ValidateObservations(observations); err != nil {
		return nil, err
	}
	return observations, nil
}

// Package ingest persists observations collected from a metadata source.
package ingest

import (
	"context"
	"errors"

	"project-sentinel/internal/collect"
	"project-sentinel/internal/core"
)

// Service runs one collection pass and stores the validated observations.
type Service struct {
	collector collect.Collector
	store     core.ObservationStore
}

// New creates an ingestion service from its collection and storage dependencies.
func New(collector collect.Collector, store core.ObservationStore) (*Service, error) {
	if collector == nil {
		return nil, errors.New("collector is required")
	}
	if store == nil {
		return nil, errors.New("observation store is required")
	}
	return &Service{collector: collector, store: store}, nil
}

// Ingest collects observations, validates them, saves the batch, and returns an
// independent copy of what was stored.
func (s *Service) Ingest(ctx context.Context) ([]core.Observation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	observations, err := s.collector.Collect(ctx)
	if err != nil {
		return nil, err
	}
	if err := collect.ValidateObservations(observations); err != nil {
		return nil, err
	}
	save := s.store.SaveObservations
	switch s.collector.(type) {
	case *collect.PacketCollector, *collect.FlowLogCollector:
		if imports, ok := s.store.(core.ImportObservationStore); ok {
			save = imports.SaveImportedObservations
		}
	}
	if err := save(ctx, observations); err != nil {
		return nil, err
	}
	return append([]core.Observation(nil), observations...), nil
}

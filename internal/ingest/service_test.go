package ingest

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/collect"
	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
)

func TestServiceIngestsCollectorOutput(t *testing.T) {
	ctx := context.Background()
	observations := []core.Observation{ingestObservation(time.Date(2026, 9, 22, 9, 0, 0, 0, time.UTC))}
	observationStore := store.NewObservationMemoryStore()
	service, err := New(collect.NewFixtureCollector(observations), observationStore)
	if err != nil {
		t.Fatal(err)
	}
	got, err := service.Ingest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got[0].DeviceID = "changed"
	stored, err := observationStore.ListObservations(ctx, "laptop-a", observations[0].ObservedAt.Add(-time.Minute), observations[0].ObservedAt.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 1 || stored[0].DeviceID != "laptop-a" {
		t.Fatalf("stored observations = %+v", stored)
	}
}

func TestServiceIngestsFlowLogCollectorOutput(t *testing.T) {
	ctx := context.Background()
	jsonFlows := `{"deviceId":"workstation","destination":"api.github.com","protocol":"https","bytes":4096,"connections":1,"timestamp":"2026-09-22T10:00:00Z"}`
	flowCollector := collect.NewFlowLogCollectorFromReader(strings.NewReader(jsonFlows))
	obsStore := store.NewObservationMemoryStore()

	service, err := New(flowCollector, obsStore)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}

	stored, err := service.Ingest(ctx)
	if err != nil {
		t.Fatalf("Ingest failed: %v", err)
	}

	if len(stored) != 1 || stored[0].DeviceID != "workstation" || stored[0].Destination != "api.github.com" {
		t.Fatalf("unexpected stored observations: %+v", stored)
	}
}

func TestServiceRejectsMissingDependencies(t *testing.T) {
	validCollector := collect.NewFixtureCollector([]core.Observation{ingestObservation(time.Now())})
	validStore := store.NewObservationMemoryStore()
	if _, err := New(nil, validStore); err == nil {
		t.Fatal("accepted nil collector")
	}
	if _, err := New(validCollector, nil); err == nil {
		t.Fatal("accepted nil store")
	}
}

func TestServiceDoesNotStoreInvalidCollectorOutput(t *testing.T) {
	ctx := context.Background()
	observationStore := store.NewObservationMemoryStore()
	service, err := New(collect.CollectorFunc(func(context.Context) ([]core.Observation, error) {
		return []core.Observation{{DeviceID: "missing required fields"}}, nil
	}), observationStore)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Ingest(ctx); err == nil {
		t.Fatal("accepted invalid collector output")
	}
	stored, err := observationStore.ListObservations(ctx, "missing required fields", time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 0 {
		t.Fatal("invalid observations were stored")
	}
}

func TestServiceRespectsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service, err := New(collect.NewFixtureCollector([]core.Observation{ingestObservation(time.Now())}), store.NewObservationMemoryStore())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Ingest(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func ingestObservation(observedAt time.Time) core.Observation {
	return core.Observation{
		DeviceID:    "laptop-a",
		Destination: "example.com",
		Protocol:    "https",
		Bytes:       1024,
		Connections: 2,
		ObservedAt:  observedAt,
	}
}

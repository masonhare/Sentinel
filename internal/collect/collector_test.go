package collect

import (
	"context"
	"errors"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func TestFixtureCollectorReturnsValidatedCopy(t *testing.T) {
	observations := []core.Observation{newObservation(time.Now())}
	collector := NewFixtureCollector(observations)

	collected, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect returned error: %v", err)
	}

	if len(collected) != 1 {
		t.Fatalf("expected 1 observation, got %d", len(collected))
	}
	if collected[0].DeviceID != "laptop-a" {
		t.Fatalf("expected laptop-a, got %q", collected[0].DeviceID)
	}

	collected[0].DeviceID = "changed"
	second, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect returned error: %v", err)
	}
	if second[0].DeviceID != "laptop-a" {
		t.Fatalf("collector exposed internal observation slice")
	}
}

func TestFixtureCollectorRejectsEmptyBatch(t *testing.T) {
	_, err := NewFixtureCollector(nil).Collect(context.Background())
	if !errors.Is(err, ErrNoObservations) {
		t.Fatalf("expected ErrNoObservations, got %v", err)
	}
}

func TestFixtureCollectorRespectsContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := NewFixtureCollector([]core.Observation{newObservation(time.Now())}).Collect(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestCollectorFunc(t *testing.T) {
	expected := []core.Observation{newObservation(time.Now())}
	collector := CollectorFunc(func(ctx context.Context) ([]core.Observation, error) {
		return expected, nil
	})

	collected, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect returned error: %v", err)
	}
	if len(collected) != 1 {
		t.Fatalf("expected 1 observation, got %d", len(collected))
	}
}

func newObservation(observedAt time.Time) core.Observation {
	return core.Observation{
		DeviceID:    "laptop-a",
		Destination: "example.com",
		Protocol:    "tcp",
		Bytes:       2048,
		Connections: 3,
		ObservedAt:  observedAt,
	}
}

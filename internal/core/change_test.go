package core

import (
	"testing"
	"time"
)

func TestNewBehavioralChangeDefaultsToDetected(t *testing.T) {
	now := time.Date(2026, 9, 14, 12, 0, 0, 0, time.UTC)
	evidence := []Observation{newObservation(now)}

	change, err := NewBehavioralChange(" chg-1 ", " laptop-a ", " unusual destination ", RiskHigh, evidence, now)
	if err != nil {
		t.Fatalf("NewBehavioralChange returned error: %v", err)
	}

	if change.ID != "chg-1" {
		t.Fatalf("expected trimmed id, got %q", change.ID)
	}
	if change.DeviceID != "laptop-a" {
		t.Fatalf("expected trimmed device id, got %q", change.DeviceID)
	}
	if change.Status != StatusDetected {
		t.Fatalf("expected status %q, got %q", StatusDetected, change.Status)
	}
}

func TestBehavioralChangeValidationRejectsInvalidRisk(t *testing.T) {
	_, err := NewBehavioralChange("chg-1", "laptop-a", "unusual destination", RiskLevel("urgent"), []Observation{newObservation(time.Now())}, time.Now())
	if err == nil {
		t.Fatal("expected invalid risk error")
	}
}

func TestBehavioralChangeRequiresEvidence(t *testing.T) {
	_, err := NewBehavioralChange("chg-1", "laptop-a", "unusual destination", RiskMedium, nil, time.Now())
	if err == nil {
		t.Fatal("expected missing evidence error")
	}
}

func newObservation(observedAt time.Time) Observation {
	return Observation{
		DeviceID:    "laptop-a",
		Destination: "example.com",
		Protocol:    "tcp",
		Bytes:       2048,
		Connections: 3,
		ObservedAt:  observedAt,
	}
}

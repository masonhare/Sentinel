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
	if change.NotificationStatus != NotificationNone {
		t.Fatalf("expected default notification status %q, got %q", NotificationNone, change.NotificationStatus)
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

func TestBehavioralChangeNotificationStatusValidation(t *testing.T) {
	now := time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC)
	base := BehavioralChange{
		ID: "chg-1", DeviceID: "laptop-a", Summary: "unusual destination",
		Risk: RiskMedium, Status: StatusDetected,
		Evidence: []Observation{newObservation(now)}, CreatedAt: now, UpdatedAt: now,
	}

	validStatuses := []NotificationStatus{
		"",
		NotificationNone,
		NotificationQueued,
		NotificationDelivered,
		NotificationSuppressedCooldown,
		NotificationFailed,
	}
	for _, st := range validStatuses {
		c := base
		c.NotificationStatus = st
		if err := c.Validate(); err != nil {
			t.Errorf("expected valid notification status %q, got: %v", st, err)
		}
	}

	invalidStatuses := []NotificationStatus{"sent", "unknown", "in_progress", "retry"}
	for _, st := range invalidStatuses {
		c := base
		c.NotificationStatus = st
		if err := c.Validate(); err == nil {
			t.Errorf("expected invalid notification status error for %q", st)
		}
	}
}

func TestBehavioralChangeValidateRequiredText(t *testing.T) {
	now := time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC)
	base := BehavioralChange{
		ID: "chg-1", DeviceID: "laptop-a", Summary: "unusual destination",
		Risk: RiskMedium, Status: StatusDetected,
		Evidence: []Observation{newObservation(now)}, CreatedAt: now, UpdatedAt: now,
	}
	fields := []struct {
		name string
		set  func(*BehavioralChange, string)
	}{
		{"ID", func(c *BehavioralChange, value string) { c.ID = value }},
		{"DeviceID", func(c *BehavioralChange, value string) { c.DeviceID = value }},
		{"Summary", func(c *BehavioralChange, value string) { c.Summary = value }},
	}
	for _, field := range fields {
		t.Run(field.name, func(t *testing.T) {
			for _, value := range []string{"", "   ", "\t", "\n", " \t\r\n "} {
				change := base
				field.set(&change, value)
				if err := change.Validate(); err == nil {
					t.Errorf("Validate accepted %s = %q", field.name, value)
				}
			}
		})
	}
	t.Run("valid values preserved", func(t *testing.T) {
		change := base
		change.ID = " chg-1 "
		change.DeviceID = " laptop-a\t"
		change.Summary = " unusual destination\n"
		before := change
		if err := change.Validate(); err != nil {
			t.Fatalf("Validate rejected nonblank values: %v", err)
		}
		if change.ID != before.ID || change.DeviceID != before.DeviceID || change.Summary != before.Summary {
			t.Fatal("Validate modified required text fields")
		}
	})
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

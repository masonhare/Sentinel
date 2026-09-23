package core

import (
	"reflect"
	"testing"
	"time"
)

func exampleBaseline() BaselineSnapshot {
	start := time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)
	return BaselineSnapshot{
		DeviceID: "laptop-a", LearnedFrom: start, LearnedUntil: start.Add(24 * time.Hour),
		BuiltAt: start.Add(24 * time.Hour), MeasurementWindow: time.Hour,
		NormalDestinations: []string{"mail.example.net", "updates.example.net"},
		NormalVolume:       ByteRange{Min: 1000, Max: 7000000},
		NormalActivity:     []DailyActivityWindow{{Start: 8 * time.Hour, End: 22 * time.Hour}},
		NormalConnections:  ConnectionRange{Min: 0, Max: 40},
	}
}

func TestBaselineSnapshotValid(t *testing.T) {
	b := exampleBaseline()
	before := exampleBaseline()
	if err := b.Validate(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(b, before) {
		t.Fatal("Validate modified the baseline")
	}
	// Zero traffic and exact (equal min/max) ranges are legitimate.
	b.NormalVolume = ByteRange{}
	b.NormalConnections = ConnectionRange{Min: 5, Max: 5}
	b.NormalDestinations = nil
	b.NormalActivity = []DailyActivityWindow{
		{Start: 22 * time.Hour, End: 24 * time.Hour},
		{Start: 0, End: 2 * time.Hour},
	}
	if err := b.Validate(); err != nil {
		t.Fatal(err)
	}
	b.NormalActivity = nil
	if err := b.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestBaselineSnapshotRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name string
		edit func(*BaselineSnapshot)
	}{
		{"blank device", func(b *BaselineSnapshot) { b.DeviceID = " \t\n" }},
		{"missing history start", func(b *BaselineSnapshot) { b.LearnedFrom = time.Time{} }},
		{"missing history end", func(b *BaselineSnapshot) { b.LearnedUntil = time.Time{} }},
		{"equal history endpoints", func(b *BaselineSnapshot) { b.LearnedUntil = b.LearnedFrom }},
		{"reversed history", func(b *BaselineSnapshot) { b.LearnedUntil = b.LearnedFrom.Add(-time.Hour) }},
		{"missing creation time", func(b *BaselineSnapshot) { b.BuiltAt = time.Time{} }},
		{"zero measurement window", func(b *BaselineSnapshot) { b.MeasurementWindow = 0 }},
		{"negative measurement window", func(b *BaselineSnapshot) { b.MeasurementWindow = -time.Hour }},
		{"negative volume", func(b *BaselineSnapshot) { b.NormalVolume.Min = -1 }},
		{"reversed volume", func(b *BaselineSnapshot) { b.NormalVolume.Max = 999 }},
		{"negative connections", func(b *BaselineSnapshot) { b.NormalConnections.Min = -1 }},
		{"reversed connections", func(b *BaselineSnapshot) { b.NormalConnections = ConnectionRange{Min: 5, Max: 4} }},
		{"blank destination", func(b *BaselineSnapshot) { b.NormalDestinations = []string{" "} }},
		{"duplicate destination", func(b *BaselineSnapshot) { b.NormalDestinations = []string{"host", "host"} }},
		{"negative activity start", func(b *BaselineSnapshot) { b.NormalActivity[0].Start = -time.Second }},
		{"activity beyond day", func(b *BaselineSnapshot) { b.NormalActivity[0].End = 24*time.Hour + time.Second }},
		{"empty activity interval", func(b *BaselineSnapshot) { b.NormalActivity[0].End = b.NormalActivity[0].Start }},
		{"unsplit overnight interval", func(b *BaselineSnapshot) {
			b.NormalActivity[0] = DailyActivityWindow{Start: 22 * time.Hour, End: 2 * time.Hour}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := exampleBaseline()
			tt.edit(&b)
			if err := b.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

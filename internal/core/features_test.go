package core

import (
	"reflect"
	"testing"
	"time"
)

func exampleFeatures() DeviceFeatures {
	start := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	return DeviceFeatures{
		DeviceID: "laptop-a", WindowStart: start, WindowEnd: start.Add(time.Hour),
		ActivityWindows: []ActivityWindow{{Start: start, End: start.Add(10 * time.Minute)}},
		Destinations:    []string{"updates.example.net", "mail.example.net"},
		Protocols:       []string{"https"}, TotalBytes: 7000000, TotalConnections: 40,
	}
}

func TestDeviceFeaturesValidSummary(t *testing.T) {
	f := exampleFeatures()
	before := exampleFeatures()
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
	rate, err := f.ConnectionsPerSecond()
	if err != nil || rate != 40.0/3600.0 {
		t.Fatalf("rate = %v, error = %v; want 40/3600 connections per second", rate, err)
	}
	if !reflect.DeepEqual(f, before) {
		t.Fatal("validation or rate calculation modified features")
	}
}

func TestDeviceFeaturesRejectInvalidValues(t *testing.T) {
	tests := []struct {
		name string
		edit func(*DeviceFeatures)
	}{
		{"blank device", func(f *DeviceFeatures) { f.DeviceID = " \t\n" }},
		{"missing start", func(f *DeviceFeatures) { f.WindowStart = time.Time{} }},
		{"missing end", func(f *DeviceFeatures) { f.WindowEnd = time.Time{} }},
		{"zero duration", func(f *DeviceFeatures) { f.WindowEnd = f.WindowStart }},
		{"reversed duration", func(f *DeviceFeatures) { f.WindowEnd = f.WindowStart.Add(-time.Hour) }},
		{"negative bytes", func(f *DeviceFeatures) { f.TotalBytes = -1 }},
		{"negative connections", func(f *DeviceFeatures) { f.TotalConnections = -1 }},
		{"blank destination", func(f *DeviceFeatures) { f.Destinations = []string{" "} }},
		{"duplicate destination", func(f *DeviceFeatures) { f.Destinations = []string{"host", "host"} }},
		{"blank protocol", func(f *DeviceFeatures) { f.Protocols = []string{"\t"} }},
		{"duplicate protocol", func(f *DeviceFeatures) { f.Protocols = []string{"https", "https"} }},
		{"missing activity start", func(f *DeviceFeatures) { f.ActivityWindows[0].Start = time.Time{} }},
		{"missing activity end", func(f *DeviceFeatures) { f.ActivityWindows[0].End = time.Time{} }},
		{"reversed activity", func(f *DeviceFeatures) { f.ActivityWindows[0].End = f.WindowStart.Add(-time.Second) }},
		{"activity before window", func(f *DeviceFeatures) { f.ActivityWindows[0].Start = f.WindowStart.Add(-time.Second) }},
		{"activity at excluded end", func(f *DeviceFeatures) { f.ActivityWindows[0].End = f.WindowEnd }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := exampleFeatures()
			tt.edit(&f)
			if err := f.Validate(); err == nil {
				t.Error("expected validation error")
			}
			if _, err := f.ConnectionsPerSecond(); err == nil {
				t.Error("expected rate calculation to reject invalid features")
			}
		})
	}
}

func TestDeviceFeaturesIdleAndActivityBoundaries(t *testing.T) {
	f := exampleFeatures()
	f.ActivityWindows, f.Destinations, f.Protocols = nil, nil, nil
	f.TotalBytes, f.TotalConnections = 0, 0
	if rate, err := f.ConnectionsPerSecond(); err != nil || rate != 0 {
		t.Fatalf("idle device rate = %v, error = %v", rate, err)
	}
	// A single observation can occur at the inclusive start, or just before end.
	f.ActivityWindows = []ActivityWindow{
		{Start: f.WindowStart, End: f.WindowStart},
		{Start: f.WindowEnd.Add(-time.Nanosecond), End: f.WindowEnd.Add(-time.Nanosecond)},
	}
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
	// Equivalent instants in another time zone remain valid.
	f.WindowEnd = f.WindowEnd.In(time.FixedZone("offset", 2*60*60))
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
}

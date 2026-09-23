package baseline

import (
	"math"
	"reflect"
	"testing"
	"time"

	"project-sentinel/internal/collect"
	"project-sentinel/internal/core"
)

var testStart = time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)

func TestBuildFromNormalFixtures(t *testing.T) {
	observations := collect.NormalEvaluationScenario().Observations
	features, err := ExtractFeatures(observations, testStart, testStart.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(features) != 3 {
		t.Fatalf("got %d devices, want 3", len(features))
	}
	laptop := features[1]
	if laptop.DeviceID != "laptop-a" || laptop.TotalBytes != 7000000 || laptop.TotalConnections != 40 {
		t.Fatalf("incorrect laptop totals: %+v", laptop)
	}
	if !reflect.DeepEqual(laptop.Protocols, []string{"https"}) || len(laptop.ActivityWindows) != 2 {
		t.Fatalf("incorrect laptop protocols/activity: %+v", laptop)
	}
	snapshots, err := Build(features, testStart.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	wantBytes := []int64{12500000, 7000000, 900000}
	wantConnections := []int{8, 40, 4}
	for i, snapshot := range snapshots {
		if err := snapshot.Validate(); err != nil {
			t.Fatal(err)
		}
		if snapshot.NormalVolume != (core.ByteRange{Min: wantBytes[i], Max: wantBytes[i]}) ||
			snapshot.NormalConnections != (core.ConnectionRange{Min: wantConnections[i], Max: wantConnections[i]}) {
			t.Fatalf("incorrect baseline: %+v", snapshot)
		}
		if !reflect.DeepEqual(snapshot.NormalActivity, []core.DailyActivityWindow{{Start: 9 * time.Hour, End: 10 * time.Hour}}) {
			t.Fatalf("unexpected activity: %+v", snapshot.NormalActivity)
		}
	}
	if !reflect.DeepEqual(snapshots[1].NormalDestinations, []string{"mail.example.net", "updates.example.net"}) {
		t.Fatal("destinations were not combined and sorted")
	}
	// Returned snapshots must not share destination slices with input features.
	snapshots[1].NormalDestinations[0] = "modified"
	if features[1].Destinations[0] == "modified" {
		t.Fatal("builder exposed input slice")
	}
	// Reversing raw input must not change extracted features.
	for i, j := 0, len(observations)-1; i < j; i, j = i+1, j-1 {
		observations[i], observations[j] = observations[j], observations[i]
	}
	again, err := ExtractFeatures(observations, testStart, testStart.Add(time.Hour))
	if err != nil || !reflect.DeepEqual(features, again) {
		t.Fatal("feature output depends on input order", err)
	}
}

func feature(start time.Time, bytes int64, connections int) core.DeviceFeatures {
	return core.DeviceFeatures{DeviceID: "device", WindowStart: start, WindowEnd: start.Add(time.Hour),
		TotalBytes: bytes, TotalConnections: connections, Destinations: []string{"host"}, Protocols: []string{"https"},
		ActivityWindows: []core.ActivityWindow{{Start: start, End: start}},
	}
}

func TestBuildMultipleWindows(t *testing.T) {
	first := feature(testStart, 100, 2)
	last := feature(testStart.Add(48*time.Hour), 500, 8)
	last.Destinations = []string{"other", "host"}
	input := []core.DeviceFeatures{last, first}
	got, err := Build(input, last.WindowEnd)
	if err != nil {
		t.Fatal(err)
	}
	b := got[0]
	if b.NormalVolume != (core.ByteRange{Min: 100, Max: 500}) || b.NormalConnections != (core.ConnectionRange{Min: 2, Max: 8}) {
		t.Fatalf("incorrect ranges (history gaps must not add zeros): %+v", b)
	}
	if !b.LearnedFrom.Equal(first.WindowStart) || !b.LearnedUntil.Equal(last.WindowEnd) || b.MeasurementWindow != time.Hour {
		t.Fatalf("incorrect history: %+v", b)
	}
	if !reflect.DeepEqual(b.NormalDestinations, []string{"host", "other"}) {
		t.Fatal(b.NormalDestinations)
	}
	reversed, err := Build([]core.DeviceFeatures{first, last}, last.WindowEnd)
	if err != nil || !reflect.DeepEqual(got, reversed) {
		t.Fatal("baseline depends on input order", err)
	}
	if !input[0].WindowStart.Equal(last.WindowStart) || input[0].Destinations[0] != "other" {
		t.Fatal("builder mutated input")
	}
	// Explicit zero-traffic features do contribute zero minima.
	idle := feature(testStart.Add(time.Hour), 0, 0)
	idle.ActivityWindows, idle.Destinations, idle.Protocols = nil, nil, nil
	got, err = Build([]core.DeviceFeatures{first, idle}, idle.WindowEnd)
	if err != nil || got[0].NormalVolume.Min != 0 || got[0].NormalConnections.Min != 0 {
		t.Fatal("idle window lost", err)
	}
}

func TestBuildActivityUTCAndMidnight(t *testing.T) {
	start := time.Date(2026, 9, 21, 23, 30, 0, 0, time.UTC)
	f := feature(start, 1, 1)
	f.ActivityWindows[0].End = start.Add(30 * time.Minute) // inclusive midnight endpoint
	f.ActivityWindows[0].Start = start.In(time.FixedZone("offset", 2*60*60))
	got, err := Build([]core.DeviceFeatures{f}, f.WindowEnd)
	if err != nil {
		t.Fatal(err)
	}
	want := []core.DailyActivityWindow{{Start: 0, End: time.Hour}, {Start: 23 * time.Hour, End: 24 * time.Hour}}
	if !reflect.DeepEqual(got[0].NormalActivity, want) {
		t.Fatalf("got %+v, want %+v", got[0].NormalActivity, want)
	}
	f.WindowEnd = start.Add(48 * time.Hour)
	f.ActivityWindows[0].End = start.Add(24 * time.Hour)
	got, err = Build([]core.DeviceFeatures{f}, f.WindowEnd)
	if err != nil || !reflect.DeepEqual(got[0].NormalActivity, []core.DailyActivityWindow{{Start: 0, End: 24 * time.Hour}}) {
		t.Fatal("full-day activity not represented", got, err)
	}
}

func TestBuildRejectsInvalidInput(t *testing.T) {
	f := feature(testStart, 1, 1)
	invalid := f
	invalid.TotalBytes = -1
	unequal := feature(testStart.Add(time.Hour), 1, 1)
	unequal.WindowEnd = unequal.WindowEnd.Add(time.Hour)
	overlap := feature(testStart.Add(30*time.Minute), 1, 1)
	for name, input := range map[string][]core.DeviceFeatures{
		"empty": nil, "invalid": {invalid}, "unequal durations": {f, unequal}, "duplicate": {f, f}, "overlap": {f, overlap},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Build(input, testStart); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}
	if _, err := Build([]core.DeviceFeatures{f}, time.Time{}); err == nil {
		t.Fatal("accepted missing creation time")
	}
}

func TestExtractFeaturesBoundariesAndOverflow(t *testing.T) {
	base := core.Observation{DeviceID: "device", Destination: "host", Protocol: "https", Bytes: 1, Connections: 1, ObservedAt: testStart}
	for _, instant := range []time.Time{testStart, testStart.Add(time.Hour - time.Nanosecond)} {
		o := base
		o.ObservedAt = instant
		if _, err := ExtractFeatures([]core.Observation{o}, testStart, testStart.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	for name, edit := range map[string]func(*core.Observation){
		"before":              func(o *core.Observation) { o.ObservedAt = testStart.Add(-time.Nanosecond) },
		"end":                 func(o *core.Observation) { o.ObservedAt = testStart.Add(time.Hour) },
		"invalid":             func(o *core.Observation) { o.Bytes = -1 },
		"byte overflow":       func(o *core.Observation) { o.Bytes = math.MaxInt64 },
		"connection overflow": func(o *core.Observation) { o.Connections = math.MaxInt },
	} {
		t.Run(name, func(t *testing.T) {
			o := base
			edit(&o)
			if _, err := ExtractFeatures([]core.Observation{base, o}, testStart, testStart.Add(time.Hour)); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}
	if _, err := ExtractFeatures(nil, testStart, testStart); err == nil {
		t.Fatal("accepted zero duration")
	}
	if _, err := ExtractFeatures(nil, time.Time{}, testStart); err == nil {
		t.Fatal("accepted missing start")
	}
	if got, err := ExtractFeatures(nil, testStart, testStart.Add(time.Hour)); err != nil || len(got) != 0 {
		t.Fatal("empty input", got, err)
	}
}

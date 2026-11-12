package detect

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/baseline"
	"project-sentinel/internal/collect"
	"project-sentinel/internal/core"
)

type memoryReader map[string]core.BaselineSnapshot

func (m memoryReader) GetCurrent(ctx context.Context, id string) (core.BaselineSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return core.BaselineSnapshot{}, err
	}
	b, ok := m[id]
	if !ok {
		return core.BaselineSnapshot{}, fmt.Errorf("lookup: %w", core.ErrBaselineNotFound)
	}
	return b, nil
}

type errorReader struct{ err error }

func (r errorReader) GetCurrent(context.Context, string) (core.BaselineSnapshot, error) {
	return core.BaselineSnapshot{}, r.err
}

func fixtureDetector(t *testing.T) (*Detector, memoryReader) {
	t.Helper()
	start := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	f, err := baseline.ExtractFeatures(collect.NormalEvaluationScenario().Observations, start, start.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	snapshots, err := baseline.Build(f, start.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	reader := memoryReader{}
	for _, b := range snapshots {
		reader[b.DeviceID] = b
	}
	d, err := New(reader, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	return d, reader
}

func TestDetectorNormalAndChangedFixtures(t *testing.T) {
	d, _ := fixtureDetector(t)
	ctx := context.Background()
	start := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	now := start.Add(48 * time.Hour)
	changes, err := d.Detect(ctx, collect.NormalEvaluationScenario().Observations, start, start.Add(time.Hour), now)
	if err != nil || len(changes) != 0 {
		t.Fatalf("normal produced %v, %v", changes, err)
	}
	for _, scenario := range collect.ChangedEvaluationScenarios() {
		t.Run(scenario.Name, func(t *testing.T) {
			window := scenario.Observations[0].ObservedAt.Truncate(time.Hour)
			got, err := d.Detect(ctx, scenario.Observations, window, window.Add(time.Hour), now)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || !strings.HasPrefix(got[0].ID, scenario.Name+"-") {
				t.Fatalf("unexpected findings: %+v", got)
			}
			if err := got[0].Validate(); err != nil {
				t.Fatal(err)
			}
			expectedRisk := core.RiskLow
			if scenario.Name == "volume-spike" {
				expectedRisk = core.RiskMedium
			}
			if got[0].Status != core.StatusDetected || got[0].Risk != expectedRisk || !reflect.DeepEqual(got[0].Evidence, scenario.Observations) {
				t.Fatal("incorrect change fields", got[0])
			}
			again, err := d.Detect(ctx, scenario.Observations, window, window.Add(time.Hour), now)
			if err != nil || !reflect.DeepEqual(got, again) {
				t.Fatal("non-repeatable result", err)
			}
			got[0].Evidence[0].Bytes = -1
			if scenario.Observations[0].Bytes < 0 {
				t.Fatal("output aliases input")
			}
		})
	}
}

func TestDetectorVolumeThreshold(t *testing.T) {
	for _, tc := range []struct {
		name           string
		maximum, bytes int64
		want           bool
	}{
		{"below", 100, 299, false}, {"equal", 100, 300, false}, {"above", 100, 301, true},
		{"idle", 0, 0, false}, {"traffic after zero baseline", 0, 1, true},
		{"overflow", math.MaxInt64, math.MaxInt64, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, reader := fixtureDetector(t)
			o := collect.NormalEvaluationScenario().Observations[0]
			o.Bytes = tc.bytes
			b := reader[o.DeviceID]
			b.NormalVolume = core.ByteRange{Min: 0, Max: tc.maximum}
			reader[o.DeviceID] = b
			start := o.ObservedAt.Truncate(time.Hour)
			got, err := d.Detect(context.Background(), []core.Observation{o}, start, start.Add(time.Hour), start)
			if err != nil {
				t.Fatal(err)
			}
			if (len(got) == 1) != tc.want || len(got) > 1 {
				t.Fatalf("findings: %+v", got)
			}
		})
	}
}

func TestDetectorTimingAndEvidence(t *testing.T) {
	d, reader := fixtureDetector(t)
	obs := collect.NormalEvaluationScenario().Observations[:2]
	start := obs[0].ObservedAt
	b := reader[obs[0].DeviceID]
	b.NormalActivity = []core.DailyActivityWindow{{Start: 9 * time.Hour, End: 9*time.Hour + 10*time.Minute}}
	reader[b.DeviceID] = b
	// First instant is inclusive, second is exactly at the excluded end.
	obs[1].ObservedAt = obs[1].ObservedAt.In(time.FixedZone("offset", 2*60*60))
	got, err := d.Detect(context.Background(), obs, start, start.Add(time.Hour), start)
	if err != nil || len(got) != 1 || len(got[0].Evidence) != 1 || got[0].Evidence[0].Destination != obs[1].Destination {
		t.Fatal("incorrect timing evidence", got, err)
	}
	// Two new destinations and a spike can coexist, each with appropriate evidence.
	obs[0].Destination, obs[1].Destination = "new-a", "new-b"
	obs[0].Bytes = 100000000
	got, err = d.Detect(context.Background(), obs, start, start.Add(time.Hour), start)
	if err != nil || len(got) != 4 {
		t.Fatal("expected two destinations, volume, timing", got, err)
	}
	if len(got[0].Evidence) != 1 || len(got[1].Evidence) != 1 || len(got[2].Evidence) != 2 {
		t.Fatal("incorrect evidence selection")
	}
	again, err := d.Detect(context.Background(), []core.Observation{obs[1], obs[0]}, start, start.Add(time.Hour), start)
	if err != nil || !reflect.DeepEqual(got, again) {
		t.Fatal("input order changed findings", err)
	}
	ids := map[string]bool{}
	for _, change := range got {
		if ids[change.ID] {
			t.Fatal("duplicate IDs")
		}
		ids[change.ID] = true
	}
}

func TestDetectorErrors(t *testing.T) {
	if _, err := New(nil, DefaultConfig()); err == nil {
		t.Fatal("accepted nil reader")
	}
	if _, err := New(memoryReader{}, Config{}); err == nil {
		t.Fatal("accepted zero multiplier")
	}
	d, reader := fixtureDetector(t)
	obs := collect.NormalEvaluationScenario().Observations
	start := obs[0].ObservedAt
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := d.Detect(ctx, obs, start, start.Add(time.Hour), start); !errors.Is(err, context.Canceled) || got != nil {
		t.Fatal("cancellation", err)
	}
	if _, err := d.Detect(context.Background(), obs, start, start.Add(time.Hour), time.Time{}); err == nil {
		t.Fatal("accepted zero detection time")
	}
	if _, err := d.Detect(context.Background(), obs, start, start.Add(2*time.Hour), start); err == nil {
		t.Fatal("accepted duration mismatch")
	}
	failure := errors.New("database unavailable")
	failing, _ := New(errorReader{failure}, DefaultConfig())
	if got, err := failing.Detect(context.Background(), obs, start, start.Add(time.Hour), start); !errors.Is(err, failure) || got != nil {
		t.Fatal("storage failure misclassified", got, err)
	}
	b := reader[obs[0].DeviceID]
	b.DeviceID = "wrong-device"
	reader[obs[0].DeviceID] = b
	if got, err := d.Detect(context.Background(), obs, start, start.Add(time.Hour), start); err == nil || got != nil {
		t.Fatal("accepted incorrect baseline")
	}
	b.DeviceID = obs[0].DeviceID
	b.NormalVolume.Min = -1
	reader[b.DeviceID] = b
	if _, err := d.Detect(context.Background(), obs, start, start.Add(time.Hour), start); err == nil {
		t.Fatal("accepted invalid baseline")
	}
	obs[0].Bytes = -1
	if _, err := d.Detect(context.Background(), obs, start, start.Add(time.Hour), start); err == nil {
		t.Fatal("accepted invalid observation")
	}
	if got, err := d.Detect(context.Background(), nil, start, start.Add(time.Hour), start); err != nil || len(got) != 0 {
		t.Fatal("empty window", got, err)
	}
}

// Package evaluate reports detector performance on controlled fixtures.
package evaluate

// go run ./cmd/evaluate to see report

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"project-sentinel/internal/baseline"
	"project-sentinel/internal/collect"
	"project-sentinel/internal/core"
	"project-sentinel/internal/detect"
)

// Finding identifies a rule and device, and a destination when applicable.
type Finding struct {
	Rule        string `json:"rule"`
	DeviceID    string `json:"deviceId"`
	Destination string `json:"destination,omitempty"`
}

// Metrics contains measured evaluation or synchronization counters.
type Metrics struct {
	ExpectedChanges int `json:"expectedChanges"`
	DetectedChanges int `json:"detectedChanges"`
	TruePositives   int `json:"truePositives"`
	FalsePositives  int `json:"falsePositives"`
	FalseNegatives  int `json:"falseNegatives"`
}

// ScenarioResult contains measured results for one evaluation scenario.
type ScenarioResult struct {
	Name               string    `json:"name"`
	Expected           []Finding `json:"expected"`
	Detected           []Finding `json:"detected"`
	Metrics            Metrics   `json:"metrics"`
	DetectionLatencyNS int64     `json:"detectionLatencyNs"`
}

// Report contains a service health or evaluation result snapshot.
type Report struct {
	Scenarios         []ScenarioResult `json:"scenarios"`
	Totals            Metrics          `json:"totals"`
	LatencyDefinition string           `json:"latencyDefinition"`
}

// Score matches findings one-to-one, independent of order. Extra or duplicate
// detections are false positives; unmatched expectations are false negatives.
func Score(expected, detected []Finding) Metrics {
	m := Metrics{ExpectedChanges: len(expected), DetectedChanges: len(detected)}
	remaining := make(map[Finding]int)
	for _, f := range expected {
		remaining[f]++
	}
	for _, f := range detected {
		if remaining[f] > 0 {
			remaining[f]--
			m.TruePositives++
		} else {
			m.FalsePositives++
		}
	}
	m.FalseNegatives = m.ExpectedChanges - m.TruePositives
	return m
}

// fixtureReader keeps evaluation independent of a database. Its snapshots are
// trained once and never updated during evaluation.
type fixtureReader map[string]core.BaselineSnapshot

func (r fixtureReader) GetCurrent(ctx context.Context, id string) (core.BaselineSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return core.BaselineSnapshot{}, err
	}
	b, ok := r[id]
	if !ok {
		return core.BaselineSnapshot{}, core.ErrBaselineNotFound
	}
	b.NormalDestinations = append([]string(nil), b.NormalDestinations...)
	b.NormalActivity = append([]core.DailyActivityWindow(nil), b.NormalActivity...)
	return b, nil
}

// Run trains on normal fixtures and evaluates the five canonical scenarios on
// the following day. Detection timestamps are fixed; execution durations vary.
func Run(ctx context.Context) (Report, error) {
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	normal := collect.NormalEvaluationScenario()
	start := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	features, err := baseline.ExtractFeatures(normal.Observations, start, start.Add(time.Hour))
	if err != nil {
		return Report{}, err
	}
	snapshots, err := baseline.Build(features, start.Add(time.Hour))
	if err != nil {
		return Report{}, err
	}
	reader := fixtureReader{}
	for _, snapshot := range snapshots {
		reader[snapshot.DeviceID] = snapshot
	}
	detector, err := detect.New(reader, detect.DefaultConfig())
	if err != nil {
		return Report{}, err
	}
	// Ground truth is explicit, never inferred from the detector's findings.
	expectations := map[string][]Finding{
		"normal-network":  {},
		"new-device":      {{Rule: "new-device", DeviceID: "unknown-phone"}},
		"volume-spike":    {{Rule: "volume-spike", DeviceID: "laptop-a"}},
		"new-destination": {{Rule: "new-destination", DeviceID: "camera-front", Destination: "storage.unrecognized.example"}},
		"unusual-timing":  {{Rule: "unusual-timing", DeviceID: "printer-office"}},
	}
	report := Report{LatencyDefinition: "Detector execution time in nanoseconds per scenario, including feature extraction and in-memory baseline lookup; excludes training and report output. Not live event-to-alert latency."}
	scenarios := append([]collect.EvaluationScenario{normal}, collect.ChangedEvaluationScenarios()...)
	seen := make(map[string]bool)
	for _, scenario := range scenarios {
		expected, ok := expectations[scenario.Name]
		if !ok || seen[scenario.Name] {
			return Report{}, fmt.Errorf("unexpected or duplicate scenario %q", scenario.Name)
		}
		seen[scenario.Name] = true
		if len(scenario.Observations) == 0 {
			return Report{}, fmt.Errorf("empty scenario %q", scenario.Name)
		}
		observations := append([]core.Observation(nil), scenario.Observations...)
		for i := range observations {
			observations[i].ObservedAt = observations[i].ObservedAt.Add(24 * time.Hour)
		}
		window := observations[0].ObservedAt.Truncate(time.Hour)
		began := time.Now()
		changes, err := detector.Detect(ctx, observations, window, window.Add(time.Hour), window.Add(time.Hour))
		elapsed := time.Since(began)
		if err != nil {
			return Report{}, fmt.Errorf("scenario %q: %w", scenario.Name, err)
		}
		detected := make([]Finding, 0, len(changes))
		for _, change := range changes {
			if err := change.Validate(); err != nil {
				return Report{}, err
			}
			f := Finding{Rule: "unknown", DeviceID: change.DeviceID}
			// The current model exposes the detector rule through its ID prefix.
			for _, rule := range []string{"new-device", "new-destination", "volume-spike", "unusual-timing"} {
				if strings.HasPrefix(change.ID, rule+"-") {
					f.Rule = rule
					break
				}
			}
			if f.Rule == "new-destination" {
				f.Destination = change.Evidence[0].Destination
			}
			detected = append(detected, f)
		}
		m := Score(expected, detected)
		report.Scenarios = append(report.Scenarios, ScenarioResult{
			Name: scenario.Name, Expected: expected, Detected: detected,
			Metrics: m, DetectionLatencyNS: elapsed.Nanoseconds(),
		})
		report.Totals.ExpectedChanges += m.ExpectedChanges
		report.Totals.DetectedChanges += m.DetectedChanges
		report.Totals.TruePositives += m.TruePositives
		report.Totals.FalsePositives += m.FalsePositives
		report.Totals.FalseNegatives += m.FalseNegatives
	}
	if len(seen) != len(expectations) {
		return Report{}, fmt.Errorf("missing evaluation scenarios")
	}
	return report, nil
}

// WriteJSON writes the report and propagates output errors to the caller.
func (r Report) WriteJSON(w io.Writer) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(r)
}

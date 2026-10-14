package evaluate

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestGenerateMultiDaySimulation(t *testing.T) {
	cfg := DefaultMultiDayConfig()
	cfg.BaselineDays = 3
	cfg.EvaluationDays = 1

	sim, err := GenerateMultiDaySimulation(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(sim.BaselineObservations) == 0 {
		t.Fatal("expected non-empty baseline observations")
	}
	if len(sim.EvaluationObservations) == 0 {
		t.Fatal("expected non-empty evaluation observations")
	}
	if len(sim.AllObservations) != len(sim.BaselineObservations)+len(sim.EvaluationObservations) {
		t.Fatal("all observations slice count mismatch")
	}
	if len(sim.KnownDevices) != len(DefaultProfiles()) {
		t.Fatalf("expected %d known devices, got %d", len(DefaultProfiles()), len(sim.KnownDevices))
	}
	if len(sim.AllExpectedFindings) != 4 {
		t.Fatalf("expected 4 controlled anomalies, got %d", len(sim.AllExpectedFindings))
	}

	// Verify all observations are strictly sorted or within window
	baselineEnd := cfg.StartDate.Add(time.Duration(cfg.BaselineDays) * 24 * time.Hour)
	for i, obs := range sim.BaselineObservations {
		if obs.ObservedAt.Before(cfg.StartDate) || !obs.ObservedAt.Before(baselineEnd) {
			t.Fatalf("baseline observation %d (%s) outside baseline bounds [%s, %s)",
				i, obs.ObservedAt, cfg.StartDate, baselineEnd)
		}
	}
	for i, obs := range sim.EvaluationObservations {
		if obs.ObservedAt.Before(baselineEnd) {
			t.Fatalf("evaluation observation %d (%s) before evaluation start %s",
				i, obs.ObservedAt, baselineEnd)
		}
	}
}

func TestRunMultiDayEvaluation(t *testing.T) {
	cfg := DefaultMultiDayConfig()
	cfg.BaselineDays = 7
	cfg.EvaluationDays = 1

	sim, err := GenerateMultiDaySimulation(cfg)
	if err != nil {
		t.Fatal(err)
	}

	res, err := RunMultiDayEvaluation(context.Background(), sim)
	if err != nil {
		t.Fatalf("RunMultiDayEvaluation failed: %v", err)
	}

	if res.BaselineDays != 7 {
		t.Errorf("got baseline days %d, want 7", res.BaselineDays)
	}
	if res.MonitoredDevices != len(sim.KnownDevices) {
		t.Errorf("got monitored devices %d, want %d", res.MonitoredDevices, len(sim.KnownDevices))
	}
	if res.DeviceIdentificationAccuracy != 1.0 {
		t.Errorf("got device identification accuracy %.2f, want 1.0", res.DeviceIdentificationAccuracy)
	}
	if res.ExpectedAnomalies != 4 {
		t.Errorf("got expected anomalies %d, want 4", res.ExpectedAnomalies)
	}
	if res.DetectedAnomalies != 4 {
		t.Errorf("got detected anomalies %d, want 4", res.DetectedAnomalies)
	}
	if res.Metrics.TruePositives != 4 {
		t.Errorf("got TP %d, want 4", res.Metrics.TruePositives)
	}
	if res.Metrics.FalsePositives != 0 {
		t.Errorf("got FP %d, want 0", res.Metrics.FalsePositives)
	}
	if res.Metrics.FalseNegatives != 0 {
		t.Errorf("got FN %d, want 0", res.Metrics.FalseNegatives)
	}
	if res.Precision != 1.0 {
		t.Errorf("got precision %.2f, want 1.0", res.Precision)
	}
	if res.Recall != 1.0 {
		t.Errorf("got recall %.2f, want 1.0", res.Recall)
	}
	if res.DetectionAccuracy != 1.0 {
		t.Errorf("got accuracy %.2f, want 1.0", res.DetectionAccuracy)
	}
	if res.AverageWindowLatencyNS <= 0 {
		t.Error("expected positive average window latency")
	}
	if res.BaselineTrainingTimeNS <= 0 {
		t.Error("expected positive training time")
	}
}

func TestBaselineDriftHandling(t *testing.T) {
	// Enable high natural drift (10%) across 7 baseline days
	cfg := DefaultMultiDayConfig()
	cfg.BaselineDays = 7
	cfg.EnableDrift = true
	cfg.DriftRatio = 0.10

	sim, err := GenerateMultiDaySimulation(cfg)
	if err != nil {
		t.Fatal(err)
	}

	res, err := RunMultiDayEvaluation(context.Background(), sim)
	if err != nil {
		t.Fatal(err)
	}

	// Baseline learned across 7 days should absorb benign 10% drift without false alarms
	if res.Metrics.FalsePositives != 0 {
		t.Fatalf("expected 0 false positives with drift handling, got %d", res.Metrics.FalsePositives)
	}
	if res.Metrics.TruePositives != 4 {
		t.Fatalf("expected all 4 true anomalies detected under drift, got %d", res.Metrics.TruePositives)
	}
}

func TestBenchmarkRepeatability(t *testing.T) {
	cfg := DefaultMultiDayConfig()
	cfg.BaselineDays = 3
	cfg.Seed = 1337

	sim1, err := GenerateMultiDaySimulation(cfg)
	if err != nil {
		t.Fatal(err)
	}

	sim2, err := GenerateMultiDaySimulation(cfg)
	if err != nil {
		t.Fatal(err)
	}

	if len(sim1.BaselineObservations) != len(sim2.BaselineObservations) {
		t.Fatal("non-repeatable baseline observation count")
	}
	if len(sim1.EvaluationObservations) != len(sim2.EvaluationObservations) {
		t.Fatal("non-repeatable evaluation observation count")
	}

	for i := range sim1.BaselineObservations {
		o1 := sim1.BaselineObservations[i]
		o2 := sim2.BaselineObservations[i]
		if o1.DeviceID != o2.DeviceID || o1.Bytes != o2.Bytes || o1.Connections != o2.Connections || !o1.ObservedAt.Equal(o2.ObservedAt) {
			t.Fatalf("observation %d mismatch between runs with identical seed", i)
		}
	}
}

func TestRunScalingBenchmark(t *testing.T) {
	cfg := DefaultMultiDayConfig()
	daysList := []int{1, 3, 7}

	res, err := RunScalingBenchmark(context.Background(), daysList, cfg)
	if err != nil {
		t.Fatalf("RunScalingBenchmark failed: %v", err)
	}

	if len(res.ScalePoints) != len(daysList) {
		t.Fatalf("expected %d scale points, got %d", len(daysList), len(res.ScalePoints))
	}

	lastObsCount := 0
	for i, pt := range res.ScalePoints {
		if pt.Days != daysList[i] {
			t.Errorf("point %d has days %d, want %d", i, pt.Days, daysList[i])
		}
		if pt.ObservationCount <= lastObsCount {
			t.Errorf("point %d: observation count %d should exceed previous %d", i, pt.ObservationCount, lastObsCount)
		}
		lastObsCount = pt.ObservationCount

		if pt.DetectionAccuracy != 1.0 {
			t.Errorf("point %d: detection accuracy %.2f, want 1.0", i, pt.DetectionAccuracy)
		}
		if pt.FalsePositiveRate != 0.0 {
			t.Errorf("point %d: false positive rate %.2f, want 0.0", i, pt.FalsePositiveRate)
		}
	}
}

func TestMultiDayContextCancellation(t *testing.T) {
	cfg := DefaultMultiDayConfig()
	sim, err := GenerateMultiDaySimulation(cfg)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = RunMultiDayEvaluation(ctx, sim)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	_, err = RunScalingBenchmark(ctx, []int{1, 3}, cfg)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

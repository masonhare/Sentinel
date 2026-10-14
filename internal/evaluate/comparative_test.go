package evaluate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestEvaluateConventionalMonitoring(t *testing.T) {
	cfg := DefaultMultiDayConfig()
	cfg.BaselineDays = 3
	cfg.EvaluationDays = 1

	sim, err := GenerateMultiDaySimulation(cfg)
	if err != nil {
		t.Fatal(err)
	}

	convCfg := DefaultConventionalConfig()
	metrics, findings := EvaluateConventionalMonitoring(sim, convCfg)

	if metrics.TotalEvaluatedWindows == 0 {
		t.Fatal("expected evaluated windows > 0")
	}
	if len(findings) != metrics.AlertsGenerated {
		t.Fatalf("findings count %d != alerts generated %d", len(findings), metrics.AlertsGenerated)
	}

	// Conventional monitoring should generate false alarms from high-bandwidth routine NAS backups
	if metrics.BenignHighBandwidthFalseAlarms == 0 {
		t.Fatal("expected conventional monitor to produce false alarms on high-volume NAS backups")
	}
	if metrics.FalsePositives == 0 {
		t.Fatal("expected conventional monitor false positives > 0")
	}

	// Conventional monitoring should miss stealthy deviations (camera new destination, 3 AM printer)
	if metrics.MissedStealthyAnomalies == 0 {
		t.Fatal("expected conventional monitor to miss stealthy deviations")
	}

	// Precision of raw threshold monitoring should be significantly impaired by noise
	if metrics.Precision >= 0.8 {
		t.Errorf("conventional precision unexpectedly high: %.2f", metrics.Precision)
	}
}

func TestRunComparativeExperiment(t *testing.T) {
	cfg := DefaultMultiDayConfig()
	cfg.BaselineDays = 7
	cfg.EvaluationDays = 1

	convCfg := DefaultConventionalConfig()

	report, err := RunComparativeExperiment(context.Background(), cfg, convCfg)
	if err != nil {
		t.Fatalf("RunComparativeExperiment failed: %v", err)
	}

	if report.ResearchQuestion == "" {
		t.Error("missing research question")
	}
	if report.Conclusion == "" {
		t.Error("missing conclusion")
	}

	// Empirical verification of core thesis:
	// Behavioral precision must be 100% (0 false alarms), conventional must be lower
	if report.Behavioral.Precision != 1.0 {
		t.Errorf("behavioral precision %.2f, want 1.0", report.Behavioral.Precision)
	}
	if report.Conventional.Precision >= 1.0 {
		t.Errorf("conventional precision unexpectedly perfect: %.2f", report.Conventional.Precision)
	}

	// Behavioral recall must catch 100% of injected anomalies, conventional must miss stealthy ones
	if report.Behavioral.Recall != 1.0 {
		t.Errorf("behavioral recall %.2f, want 1.0", report.Behavioral.Recall)
	}
	if report.Conventional.Recall >= 1.0 {
		t.Errorf("conventional recall unexpectedly caught everything: %.2f", report.Conventional.Recall)
	}

	// False positive suppression must be 100%
	if report.Comparison.FalsePositiveReductionPercent != 100.0 {
		t.Errorf("got FP reduction %.1f%%, want 100%%", report.Comparison.FalsePositiveReductionPercent)
	}

	// Signal to noise improvement should be substantial (> 1.0)
	if report.Comparison.SignalToNoiseImprovementRatio <= 1.0 {
		t.Errorf("got SNR improvement ratio %.2f, want > 1.0", report.Comparison.SignalToNoiseImprovementRatio)
	}

	// Scale benchmark points should be present
	if len(report.ScaleBenchmark.ScalePoints) == 0 {
		t.Error("missing scale benchmark points")
	}

	// Format text check
	text := report.FormatSummaryText()
	if !strings.Contains(text, "PROJECT SENTINEL: MULTI-DAY BEHAVIORAL EVALUATION") {
		t.Error("summary text missing expected title")
	}
	if !strings.Contains(text, "Raw/Current Monitor") {
		t.Error("summary text missing comparison table")
	}
	if !strings.Contains(text, "HISTORICAL DATA SCALING PERFORMANCE") {
		t.Error("summary text missing scaling table")
	}
}

func TestComparativeReportSerialization(t *testing.T) {
	cfg := DefaultMultiDayConfig()
	cfg.BaselineDays = 2

	convCfg := DefaultConventionalConfig()
	report, err := RunComparativeExperiment(context.Background(), cfg, convCfg)
	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := report.WriteJSON(&buf); err != nil {
		t.Fatalf("failed serializing report to JSON: %v", err)
	}

	var decoded ComparativeReport
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("failed deserializing report from JSON: %v", err)
	}

	if decoded.ResearchQuestion != report.ResearchQuestion {
		t.Errorf("research question mismatch: %q != %q", decoded.ResearchQuestion, report.ResearchQuestion)
	}
	if decoded.Behavioral.TruePositives != report.Behavioral.TruePositives {
		t.Errorf("behavioral TP mismatch: %d != %d", decoded.Behavioral.TruePositives, report.Behavioral.TruePositives)
	}
}

func TestComparativeExperimentCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	cfg := DefaultMultiDayConfig()
	convCfg := DefaultConventionalConfig()

	_, err := RunComparativeExperiment(ctx, cfg, convCfg)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

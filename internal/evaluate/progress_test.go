package evaluate

import (
	"context"
	"testing"
	"time"
)

func TestComparativeProgressReportsRealPhases(t *testing.T) {
	cfg := DefaultMultiDayConfig()
	cfg.BaselineDays = 1
	cfg.EvaluationDays = 1
	started := map[string]bool{}
	finished := map[string]bool{}
	report, err := RunComparativeExperimentWithProgress(context.Background(), cfg, DefaultConventionalConfig(), func(phase string, elapsed time.Duration, done bool) {
		if done {
			if !started[phase] || elapsed < 0 {
				t.Error("invalid phase completion", phase, elapsed)
			}
			finished[phase] = true
		} else {
			started[phase] = true
		}
	})
	if err != nil || report == nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"Generating simulated workloads", "Training behavioral baselines", "Evaluating controlled behavior", "Evaluating conventional monitoring", "Measuring scaling across 1, 7, 14 and 30 simulated days", "Scoring comparison"} {
		if !finished[phase] {
			t.Error("phase not reported", phase)
		}
	}
}

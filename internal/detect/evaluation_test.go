package detect

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/collect"
	"project-sentinel/internal/core"
)

// run test with: go test ./internal/detect -run TestFixtureEvaluation -v

// Evaluate later replays rather than detecting on the training timestamps.
// These are controlled regression scenarios, not independently sampled traffic.
func TestFixtureEvaluation(t *testing.T) {
	normal := collect.NormalEvaluationScenario()
	expectedDevices := map[string]string{
		"new-device":      "unknown-phone",
		"volume-spike":    "laptop-a",
		"new-destination": "camera-front",
		"unusual-timing":  "printer-office",
	}
	scenarios := append([]collect.EvaluationScenario{normal}, collect.ChangedEvaluationScenarios()...)
	if len(scenarios) != 5 {
		t.Fatalf("expected normal and four changed scenarios, got %d", len(scenarios))
	}
	seen := make(map[string]bool)
	for _, scenario := range scenarios {
		if seen[scenario.Name] {
			t.Fatalf("duplicate scenario %q", scenario.Name)
		}
		seen[scenario.Name] = true
		t.Run(scenario.Name, func(t *testing.T) {
			device, changed := expectedDevices[scenario.Name]
			if !changed && scenario.Name != "normal-network" {
				t.Fatalf("unlabeled scenario %q", scenario.Name)
			}
			for _, mixed := range []bool{false, true} {
				if mixed && (!changed || scenario.Name == "unusual-timing") {
					continue // Daytime background traffic is not normal at 02:00.
				}
				name := "isolated"
				if mixed {
					name = "with-normal-devices"
				}
				t.Run(name, func(t *testing.T) {
					observations := append([]core.Observation(nil), scenario.Observations...)
					for i := range observations {
						observations[i].ObservedAt = observations[i].ObservedAt.Add(24 * time.Hour)
					}
					expectedEvidence := append([]core.Observation(nil), observations...)
					if mixed && changed {
						// Replay other known devices in the same hour. At 02:00,
						// that activity would itself be unusual, so only the printer
						// timing scenario runs without daytime background activity.
						if scenario.Name != "unusual-timing" {
							for _, o := range normal.Observations {
								if o.DeviceID == device {
									continue
								}
								o.ObservedAt = o.ObservedAt.Add(24 * time.Hour)
								observations = append(observations, o)
							}
						}
					}
					start := observations[0].ObservedAt.Truncate(time.Hour)
					end := start.Add(time.Hour)
					original := append([]core.Observation(nil), observations...)
					var previous []core.BehavioralChange
					for run := 0; run < 2; run++ {
						// A fresh trained reader on each run detects state leakage;
						// reversed input checks ordering independence.
						detector, _ := fixtureDetector(t)
						input := append([]core.Observation(nil), observations...)
						if run == 1 {
							slices.Reverse(input)
						}
						before := append([]core.Observation(nil), input...)
						got, err := detector.Detect(context.Background(), input, start, end, end)
						if err != nil {
							t.Fatal(err)
						}
						if !reflect.DeepEqual(input, before) {
							t.Fatal("detector modified observations")
						}
						if !changed {
							if len(got) != 0 {
								t.Fatalf("normal activity produced findings: %+v", got)
							}
						} else {
							if len(got) != 1 {
								t.Fatalf("expected one %s finding, got %+v", scenario.Name, got)
							}
							finding := got[0]
							if !strings.HasPrefix(finding.ID, scenario.Name+"-") || finding.DeviceID != device {
								t.Fatalf("wrong rule or device: %+v", finding)
							}
							if err := finding.Validate(); err != nil {
								t.Fatal(err)
							}
							expectedRisk := core.RiskLow
							if scenario.Name == "volume-spike" {
								expectedRisk = core.RiskMedium
							}
							if finding.Status != core.StatusDetected || finding.Risk != expectedRisk {
								t.Fatalf("unexpected status/risk: %+v", finding)
							}
							if !reflect.DeepEqual(finding.Evidence, expectedEvidence) {
								t.Fatalf("wrong evidence: %+v; want %+v", finding.Evidence, expectedEvidence)
							}
							if !finding.CreatedAt.Equal(end) || !finding.UpdatedAt.Equal(end) {
								t.Fatal("unexpected finding timestamps")
							}
						}
						if run == 1 && !reflect.DeepEqual(got, previous) {
							t.Fatal("fresh run with reversed input changed results")
						}
						previous = got
					}
					if !reflect.DeepEqual(observations, original) {
						t.Fatal("evaluation modified fixture input")
					}
				})
			}
		})
	}
	for name := range expectedDevices {
		if !seen[name] {
			t.Errorf("missing scenario %q", name)
		}
	}
}

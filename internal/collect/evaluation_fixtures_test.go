package collect

import "testing"

func TestEvaluationScenariosAreValid(t *testing.T) {
	scenarios := append([]EvaluationScenario{NormalEvaluationScenario()}, ChangedEvaluationScenarios()...)

	for _, scenario := range scenarios {
		t.Run(scenario.Name, func(t *testing.T) {
			if scenario.Name == "" {
				t.Fatal("scenario name is required")
			}
			if scenario.Description == "" {
				t.Fatal("scenario description is required")
			}
			if err := ValidateObservations(scenario.Observations); err != nil {
				t.Fatalf("scenario observations are invalid: %v", err)
			}
		})
	}
}

func TestChangedEvaluationScenariosCoverExpectedChangeTypes(t *testing.T) {
	scenarios := ChangedEvaluationScenarios()
	want := map[string]bool{
		"new-device":      false,
		"volume-spike":    false,
		"new-destination": false,
		"unusual-timing":  false,
	}

	for _, scenario := range scenarios {
		if _, ok := want[scenario.Name]; ok {
			want[scenario.Name] = true
		}
	}

	for name, found := range want {
		if !found {
			t.Errorf("missing scenario %q", name)
		}
	}
}

func TestEvaluationScenariosReturnIndependentObservationSlices(t *testing.T) {
	normal := NormalEvaluationScenario()
	normal.Observations[0].DeviceID = "modified"

	next := NormalEvaluationScenario()
	if next.Observations[0].DeviceID == "modified" {
		t.Fatal("normal scenario exposed shared observations")
	}

	changed := ChangedEvaluationScenarios()
	changed[0].Observations[0].DeviceID = "modified"

	nextChanged := ChangedEvaluationScenarios()
	if nextChanged[0].Observations[0].DeviceID == "modified" {
		t.Fatal("changed scenarios exposed shared observations")
	}
}

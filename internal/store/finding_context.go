package store

import (
	"encoding/json"
	"project-sentinel/internal/core"
)

// Legacy evidence arrays remain readable; new findings can carry the immutable
// detection baseline in the same column without a destructive schema migration.
func encodeFindingEvidence(c core.BehavioralChange) ([]byte, error) {
	if c.DetectedBaseline == nil && c.RiskAssessment == nil {
		return json.Marshal(c.Evidence)
	}
	return json.Marshal(struct {
		Evidence       []core.Observation
		Baseline       *core.BaselineSnapshot
		RiskAssessment *core.RiskAssessment
	}{c.Evidence, c.DetectedBaseline, c.RiskAssessment})
}

func decodeFindingEvidence(payload string, c *core.BehavioralChange) error {
	var raw json.RawMessage
	if err := json.Unmarshal([]byte(payload), &raw); err != nil {
		return err
	}
	if len(raw) > 0 && raw[0] == '[' {
		return json.Unmarshal(raw, &c.Evidence)
	}
	var record struct {
		Evidence       []core.Observation
		Baseline       *core.BaselineSnapshot
		RiskAssessment *core.RiskAssessment
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		return err
	}
	c.Evidence, c.DetectedBaseline, c.RiskAssessment = record.Evidence, record.Baseline, record.RiskAssessment
	return nil
}

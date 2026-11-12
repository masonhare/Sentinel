package detect

import (
	"fmt"
	"project-sentinel/internal/core"
	"strings"
	"time"
)

// assessRisk is a deterministic triage policy, not a maliciousness classifier.
// Novelty alone never establishes urgency. Correlated extreme volume, novel
// destinations and off-hours activity are required for critical triage.
func assessRisk(c core.BehavioralChange, window []core.Observation) (core.RiskLevel, *core.RiskAssessment) {
	a := &core.RiskAssessment{Policy: "behavioral-risk-v1", Factors: []string{}}
	level := core.RiskLow
	a.Reason = "Isolated behavioral novelty; review without assuming an attack."
	b := c.DetectedBaseline
	if b == nil {
		a.Factors = append(a.Factors, "No approved baseline; confidence in deviation severity is limited.")
		return level, a
	}
	var total int64
	novel, offHours := false, false
	known := map[string]bool{}
	for _, v := range b.NormalDestinations {
		known[v] = true
	}
	for _, o := range window {
		total += o.Bytes
		novel = novel || !known[o.Destination]
		t := o.ObservedAt.UTC()
		offset := time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute + time.Duration(t.Second())*time.Second
		allowed := false
		for _, w := range b.NormalActivity {
			allowed = allowed || (offset >= w.Start && offset < w.End)
		}
		offHours = offHours || !allowed
	}
	ratio := float64(0)
	if b.NormalVolume.Max > 0 {
		ratio = float64(total) / float64(b.NormalVolume.Max)
	}
	a.Factors = append(a.Factors, fmt.Sprintf("Window bytes=%d; approved upper bytes=%d; ratio=%.2f; observations=%d.", total, b.NormalVolume.Max, ratio, len(window)))
	if novel {
		a.Factors = append(a.Factors, "Destination absent from approved baseline.")
	}
	if offHours && b.TimingReady {
		a.Factors = append(a.Factors, "Activity outside an established approved schedule.")
	}
	if strings.HasPrefix(c.ID, "volume-spike-") || (novel && offHours && b.TimingReady) {
		level = core.RiskMedium
		a.Reason = "Volume deviation or correlated destination and schedule changes require review."
	}
	if ratio >= 10 && total >= 10_000_000 && len(window) >= 2 {
		level = core.RiskHigh
		a.Reason = "Substantial absolute traffic and at least tenfold approved volume warrant prompt investigation."
	}
	if ratio >= 50 && total >= 100_000_000 && len(window) >= 5 && novel && offHours && b.TimingReady {
		level = core.RiskCritical
		a.Reason = "Extreme traffic, novel destination and established off-hours activity coincide; immediate triage is warranted, not proof of compromise."
	}
	return level, a
}

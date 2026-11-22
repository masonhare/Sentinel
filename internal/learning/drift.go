package learning

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"project-sentinel/internal/core"
	"reflect"
	"time"
)

// DriftProposal records a proposed baseline update supported by observations.
// A proposal describes observed persistence, never a determination of safety.
type DriftProposal struct {
	ID         string                `json:"id"`
	DeviceID   string                `json:"deviceId"`
	Base       core.BaselineSnapshot `json:"base"`
	Candidate  core.BaselineSnapshot `json:"candidate"`
	Reasons    []string              `json:"reasons"`
	Status     string                `json:"status"`
	CreatedAt  time.Time             `json:"createdAt"`
	ResolvedAt time.Time             `json:"resolvedAt,omitempty"`
}

// RunDrift evaluates persistent drift until the context ends.
func (s *Service) RunDrift(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for {
		// The next pass retries storage errors. Historical query work has a deadline.
		scan, cancel := context.WithTimeout(ctx, 2*time.Minute)
		err := s.AnalyzeDrift(scan, time.Now().UTC())
		cancel()
		if err != nil && ctx.Err() == nil {
			report, stop := context.WithTimeout(ctx, 5*time.Second)
			s.mu.Lock()
			next := clone(s.state)
			next.DriftError = "Drift scan could not complete; it will retry in 15 minutes."
			_ = s.persist(report, next, nil)
			s.mu.Unlock()
			stop()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func driftChanges(base core.BaselineSnapshot, hours []core.BaselineSnapshot) []string {
	reasons := []string{}
	persistent := func(values []string, get func(core.BaselineSnapshot) []string) []string {
		result := []string{}
		for _, v := range values {
			found := true
			for _, h := range hours {
				present := false
				for _, x := range get(h) {
					present = present || x == v
				}
				found = found && present
			}
			if found {
				result = append(result, v)
			}
		}
		return result
	}
	additions := func(old, current []string) []string {
		r := []string{}
		for _, v := range current {
			exists := false
			for _, x := range old {
				exists = exists || x == v
			}
			if !exists {
				r = append(r, v)
			}
		}
		return r
	}
	if len(hours) != 3 || base.MeasurementWindow <= 0 {
		return reasons
	}
	for _, h := range hours {
		if h.SampleWindows < 54 || h.ActiveWindows < 5 {
			return reasons
		}
	}
	for _, v := range persistent(additions(base.NormalDestinations, hours[0].NormalDestinations), func(b core.BaselineSnapshot) []string { return b.NormalDestinations }) {
		reasons = append(reasons, "Destination observed in all three hours: "+v)
	}
	for _, v := range persistent(additions(base.NormalProtocols, hours[0].NormalProtocols), func(b core.BaselineSnapshot) []string { return b.NormalProtocols }) {
		reasons = append(reasons, "Protocol observed in all three hours: "+v)
	}
	if base.NormalVolume.Max > 0 {
		old := float64(base.NormalVolume.Max) / base.MeasurementWindow.Seconds()
		higher, lower := true, true
		for _, h := range hours {
			rate := float64(h.NormalVolume.Max) / h.MeasurementWindow.Seconds()
			higher = higher && rate >= old*1.5
			lower = lower && rate <= old/1.5
		}
		if higher || lower {
			reasons = append(reasons, "Active-window P95 byte rate rose at least 50% or fell at least 33% in all three hours")
		}
	}
	return reasons
}

// AnalyzeDrift reuses the covered-window learner, leaving active learning intact.
func (s *Service) AnalyzeDrift(ctx context.Context, now time.Time) error {
	s.mu.Lock()
	state := clone(s.state)
	s.mu.Unlock()
	if state.Session != nil && state.Session.Phase == "learning" {
		return nil
	}
	end := now.UTC().Add(-10 * time.Second).Truncate(time.Hour)
	start := end.Add(-3 * time.Hour)
	if start.Before(state.ResetAt) {
		return nil
	}
	byHour := make([]map[string]core.BaselineSnapshot, 3)
	for i := 0; i < 3; i++ {
		sample := clone(state)
		a := start.Add(time.Duration(i) * time.Hour)
		sample.Session = &Session{ID: "drift", Start: a, End: a.Add(time.Hour).Add(10 * time.Second), Mode: "standard"}
		profiles, err := s.build(ctx, sample, now)
		if err != nil {
			return err
		}
		byHour[i] = map[string]core.BaselineSnapshot{}
		for _, p := range profiles {
			if p.Eligible {
				byHour[i][p.DeviceID] = p.Snapshot
			}
		}
	}
	sample := clone(state)
	sample.Session = &Session{ID: "drift", Start: start, End: end.Add(10 * time.Second), Mode: "standard"}
	profiles, err := s.build(ctx, sample, now)
	if err != nil {
		return err
	}
	proposals := []DriftProposal{}
	for _, p := range profiles {
		if !p.Eligible {
			continue
		}
		base, err := s.baselines.GetCurrent(ctx, p.DeviceID)
		if errors.Is(err, core.ErrBaselineNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		// Require new evidence after the baseline's training/approval period.
		if start.Before(base.BuiltAt) || start.Before(base.LearnedUntil) {
			continue
		}
		hours := []core.BaselineSnapshot{byHour[0][p.DeviceID], byHour[1][p.DeviceID], byHour[2][p.DeviceID]}
		reasons := driftChanges(base, hours)
		if len(reasons) == 0 {
			continue
		}
		// Three hours cannot relearn a weekly schedule: retain the approved timing.
		p.Snapshot.NormalActivity = clone(base.NormalActivity)
		p.Snapshot.TimingReady = base.TimingReady
		raw, _ := json.Marshal(struct {
			Base    core.BaselineSnapshot
			Reasons []string
			Day     time.Time
		}{base, reasons, end.Truncate(24 * time.Hour)})
		hash := sha256.Sum256(raw)
		id := fmt.Sprintf("drift-%x", hash[:12])
		proposals = append(proposals, DriftProposal{ID: id, DeviceID: p.DeviceID, Base: base, Candidate: p.Snapshot, Reasons: reasons, Status: "pending", CreatedAt: now.UTC()})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.state.ResetAt.Equal(state.ResetAt) || !reflect.DeepEqual(s.state.Aliases, state.Aliases) || (s.state.Session != nil && s.state.Session.Phase == "learning") {
		return ErrConflict
	}
	next := clone(s.state)
	for _, p := range proposals {
		current, err := s.baselines.GetCurrent(ctx, p.DeviceID)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(current, p.Base) {
			continue
		}
		exists := false
		for _, old := range next.Drift {
			exists = exists || old.ID == p.ID || (old.DeviceID == p.DeviceID && old.Status == "pending")
		}
		if !exists {
			next.Drift = append(next.Drift, p)
		}
	}
	next.DriftCheckedAt = now.UTC()
	next.DriftError = ""
	return s.persist(ctx, next, nil)
}

// ResolveDrift approves or dismisses a proposed persistent behavior change.
func (s *Service) ResolveDrift(ctx context.Context, id string, approve bool, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Session != nil && s.state.Session.Phase == "learning" {
		return ErrConflict
	}
	next := clone(s.state)
	for i := range next.Drift {
		p := &next.Drift[i]
		if p.ID != id {
			continue
		}
		if p.Status != "pending" || !s.inScope(p.DeviceID) || canonical(s.state, p.DeviceID) != p.DeviceID {
			return ErrConflict
		}
		var baseline *core.BaselineSnapshot
		if approve {
			current, err := s.baselines.GetCurrent(ctx, p.DeviceID)
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(current, p.Base) {
				return fmt.Errorf("%w: baseline changed; dismiss this stale proposal", ErrConflict)
			}
			if now.Sub(p.CreatedAt) > 24*time.Hour {
				return fmt.Errorf("%w: proposal expired; dismiss it and wait for a fresh scan", ErrConflict)
			}
			p.Candidate.Version = p.ID
			p.Candidate.BuiltAt = now.UTC()
			p.Status = "approved"
			baseline = &p.Candidate
			next.Versions = append(next.Versions, Version{clone(p.Candidate), now.UTC(), p.ID})
		} else {
			p.Status = "dismissed"
		}
		p.ResolvedAt = now.UTC()
		return s.persist(ctx, next, baseline)
	}
	return invalid("drift proposal not found")
}

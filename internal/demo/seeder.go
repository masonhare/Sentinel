// Package demo generates explicitly synthetic, isolated defense data.
package demo

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"project-sentinel/internal/cleanup"
	"project-sentinel/internal/discovery"
	"project-sentinel/internal/learning"
	"time"

	"project-sentinel/internal/config"
	"project-sentinel/internal/core"
	"project-sentinel/internal/detect"
	"project-sentinel/internal/store"
)

// NewPath creates a fresh demo directory; no existing database is reused.
func NewPath() (string, error) {
	if err := os.MkdirAll(filepath.Join(".sentinel", "demo", "legacy"), 0700); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(filepath.Join(".sentinel", "demo", "legacy"), "demo-defense-")
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "demo.db"), nil
}

// SafeConfig isolates capture, storage and notification delivery. Explicit AI
// settings are preserved for user-triggered explanations of synthetic evidence.
func SafeConfig(original config.Config, database string) config.Config {
	if original.StaticDir == "" {
		original.StaticDir = filepath.Join("frontend", "dist")
	}
	timeout := original.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return config.Config{DemoMode: true, ServiceName: "sentinel", Environment: "simulation", Port: original.Port,
		Timeout: timeout, LLMAPIKey: original.LLMAPIKey, LLMEndpoint: original.LLMEndpoint, LLMModel: original.LLMModel, LLMTimeout: original.LLMTimeout,
		DatabasePath: database, CollectorSource: config.SourceNone,
		RetentionDays: 30, RetentionInterval: 24 * time.Hour, StaticDir: original.StaticDir, CORSOrigins: []string{"http://localhost:5173", "http://127.0.0.1:5173"}}
}

// Seed refuses any existing path. For a fixed now, dataset contents and finding IDs
// are deterministic. Timestamps follow the presentation date, not a stale fixture date.
func Seed(ctx context.Context, path string, now time.Time) (err error) {
	if now.IsZero() {
		return fmt.Errorf("demo reference time is required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("demo requires a new database path: %w", err)
	}
	if err = f.Close(); err != nil {
		return err
	}
	obs, err := store.OpenSQLiteObservationStore(ctx, path)
	if err != nil {
		return err
	}
	defer cleanup.Close(obs)
	bases, err := store.OpenSQLiteBaselineStore(ctx, path)
	if err != nil {
		return err
	}
	defer cleanup.Close(bases)
	changes, err := store.OpenSQLiteChangeStore(ctx, path)
	if err != nil {
		return err
	}
	defer cleanup.Close(changes)
	now = now.UTC().Truncate(time.Second)
	start := now.Truncate(time.Hour).Add(-8 * time.Hour)
	devices := []string{}
	for _, spec := range catalog {
		if spec.ID != "10.77.0.18" {
			devices = append(devices, spec.ID)
		}
	}
	state := learning.State{Session: &learning.Session{ID: "demo-training", Start: start.Add(-7 * 24 * time.Hour), End: start, Mode: "synthetic-demo", Phase: "monitoring"}, Identities: map[string]learning.Identity{}, Aliases: map[string]string{}}
	var normal []core.Observation
	for _, id := range devices {
		spec := specFor(id)
		activity := []core.DailyActivityWindow{{Start: 0, End: 24 * time.Hour}}
		if id == "10.77.0.11" {
			hour := time.Duration(start.Add(3*time.Hour).Hour()) * time.Hour
			activity = nil
			if hour > 0 {
				activity = append(activity, core.DailyActivityWindow{Start: 0, End: hour})
			}
			if hour+time.Hour < 24*time.Hour {
				activity = append(activity, core.DailyActivityWindow{Start: hour + time.Hour, End: 24 * time.Hour})
			}
		}
		b := core.BaselineSnapshot{DeviceID: id, Version: "baseline-v1", Quality: "synthetic-demo", TimingReady: true,
			SampleWindows: 168, ActiveWindows: 168, MedianBytes: 800, P95Bytes: 1000, MADBytes: 100,
			LearnedFrom: start.Add(-7 * 24 * time.Hour), LearnedUntil: start, BuiltAt: start, MeasurementWindow: time.Hour,
			NormalDestinations: []string{"updates.example.test", "dns.example.test", "telemetry.example.test"}, NormalProtocols: []string{"https", "dns", spec.Protocol}, NormalDomains: []string{"updates.example.test", "telemetry.example.test"},
			NormalVolume: core.ByteRange{Min: 0, Max: 1000}, NormalConnections: core.ConnectionRange{Min: 0, Max: 10}, NormalActivity: activity}
		if id == "10.77.0.11" {
			b.ActiveWindows = 161
		}
		old := b
		old.Version = "baseline-v0-" + id
		old.NormalVolume.Max = 900
		old.P95Bytes = 900
		old.BuiltAt = start.Add(-24 * time.Hour)
		old.LearnedUntil = old.BuiltAt
		state.Versions = append(state.Versions, learning.Version{Snapshot: old, ApprovedAt: old.BuiltAt, SessionID: "baseline-v0-training"}, learning.Version{Snapshot: b, ApprovedAt: b.BuiltAt, SessionID: "demo-training"})
		state.Candidates = append(state.Candidates, learning.Profile{DeviceID: id, Snapshot: b, Eligible: true, Approved: true, Reason: "SIMULATED pre-approved training profile"})
		if id == "10.77.0.12" {
			candidate := b
			candidate.Version = "baseline-v2-sensor"
			candidate.NormalDestinations = append(append([]string{}, b.NormalDestinations...), "new-telemetry.example.test")
			candidate.NormalVolume.Max = 1500
			candidate.P95Bytes = 1500
			candidate.SampleWindows = 3
			candidate.ActiveWindows = 3
			candidate.LearnedFrom = now.Add(-3 * time.Hour)
			candidate.LearnedUntil = now
			candidate.BuiltAt = now
			state.Drift = append(state.Drift, learning.DriftProposal{ID: "baseline-v2-sensor", DeviceID: id, Base: b, Candidate: candidate, Status: "pending", CreatedAt: now, Reasons: []string{"SIMULATED persistent destination/volume example, authored for reviewing approval; not an actual capture-coverage measurement"}})
		}
		if err = bases.Save(ctx, b); err != nil {
			return err
		}
		// Representative historical samples are illustrative, not proof of real coverage.
		for h := 168; h > 0; h-- {
			at := start.Add(-time.Duration(h) * time.Hour)
			allowed := false
			for _, w := range activity {
				offset := at.Sub(at.Truncate(24 * time.Hour))
				if offset >= w.Start && offset < w.End {
					allowed = true
				}
			}
			if allowed {
				total := int64(600 + (h%5)*100)
				normal = append(normal,
					core.Observation{DeviceID: id, Destination: "updates.example.test", Protocol: "https", Bytes: total - 200, Connections: 2, ObservedAt: at},
					core.Observation{DeviceID: id, Destination: "dns.example.test", Protocol: "dns", Bytes: 100, Connections: 1, ObservedAt: at.Add(time.Minute)},
					core.Observation{DeviceID: id, Destination: "telemetry.example.test", Protocol: spec.Protocol, Bytes: 100, Connections: 1, ObservedAt: at.Add(2 * time.Minute)})
			}
		}
	}
	if err = obs.SaveObservations(ctx, normal); err != nil {
		return err
	}
	events := []core.Observation{
		{DeviceID: "10.77.0.18", Destination: "updates.example.test", Protocol: "https", Bytes: 500, Connections: 1},
		{DeviceID: "10.77.0.10", Destination: "unexpected.example.test", Protocol: "https", Bytes: 500, Connections: 1},
		{DeviceID: "10.77.0.13", Destination: "updates.example.test", Protocol: "https", Bytes: 5000, Connections: 2},
		{DeviceID: "10.77.0.11", Destination: "updates.example.test", Protocol: "https", Bytes: 500, Connections: 1},
	}
	detector, err := detect.New(bases, detect.DefaultConfig())
	if err != nil {
		return err
	}
	for i, event := range events {
		at := start.Add(time.Duration(i) * time.Hour)
		event.ObservedAt = at.Add(10 * time.Minute)
		if err = obs.SaveObservations(ctx, []core.Observation{event}); err != nil {
			return err
		}
		found, e := detector.Detect(ctx, []core.Observation{event}, at, at.Add(time.Hour), now)
		if e != nil {
			return e
		}
		if len(found) != 1 {
			return fmt.Errorf("demo scenario %d generated %d findings, expected one", i, len(found))
		}
		c := found[0]
		c.Notes = "SIMULATED: generated evidence, not a real security incident. Notification status is simulated; no webhook was sent."
		c.ReviewedBy = "Network analyst"
		c.NotesUpdatedAt = now
		c.UpdatedAt = now
		if i == 0 {
			c.Status = core.StatusReviewing
		}
		if i == 1 {
			c.Status = core.StatusExplained
		}
		if i == 3 {
			c.Status = core.StatusDismissed
		}
		c.NotificationStatus = []core.NotificationStatus{core.NotificationNone, core.NotificationDelivered, core.NotificationFailed, core.NotificationSuppressedCooldown}[i]
		if i > 0 {
			c.NotifiedAt = now
		}
		if i == 2 {
			c.NotificationError = "SIMULATED delivery failure; no request sent"
		}
		if err = changes.Save(ctx, c); err != nil {
			return err
		}
		for day := 1; day <= 2; day++ {
			historical := event
			historical.ObservedAt = event.ObservedAt.Add(-time.Duration(day) * 24 * time.Hour)
			if err = obs.SaveObservations(ctx, []core.Observation{historical}); err != nil {
				return err
			}
			pastStart := at.Add(-time.Duration(day) * 24 * time.Hour)
			earlier, e := detector.Detect(ctx, []core.Observation{historical}, pastStart, pastStart.Add(time.Hour), pastStart.Add(time.Hour))
			if e != nil {
				return e
			}
			if len(earlier) != 1 {
				return fmt.Errorf("historical demo scenario produced %d findings", len(earlier))
			}
			sample := earlier[0]
			sample.Risk = []core.RiskLevel{core.RiskHigh, core.RiskCritical, core.RiskMedium, core.RiskLow}[i]
			sample.Status = []core.ChangeStatus{core.StatusDetected, core.StatusReviewing, core.StatusExplained, core.StatusDismissed}[(i+day)%4]
			sample.Notes = c.Notes + " Historical scenario. Severity is illustrative scenario metadata; severity is not a live policy result."
			sample.ReviewedBy = "Network analyst"
			sample.NotesUpdatedAt = now
			sample.UpdatedAt = now
			sample.NotificationStatus = c.NotificationStatus
			sample.NotifiedAt = c.NotifiedAt
			sample.NotificationError = c.NotificationError
			if err = changes.Save(ctx, sample); err != nil {
				return err
			}
		}
	}
	var recent []core.Observation
	for i, id := range devices {
		recent = append(recent, core.Observation{DeviceID: id, Destination: "updates.example.test", Protocol: "https", Bytes: int64(300 + i*100), Connections: 1, ObservedAt: now.Add(-time.Minute)})
	}
	if err = obs.SaveObservations(ctx, recent); err != nil {
		return err
	}
	for i, id := range append(devices, "10.77.0.18") {
		spec := specFor(id)
		category := spec.Category
		checked := now.Add(-time.Minute)
		evidence := identityEvidence(i, checked)
		identity := learning.Identity{IP: id, Name: evidence.Name, NameSource: evidence.Source,
			DeviceType: category, MACs: []string{evidence.MAC}, Checked: checked, DiscoveredAt: checked,
			PresenceCheckedAt: checked, LastTrafficAt: checked, LastSeen: checked, Ports: evidence.Ports, Fingerprint: evidence.Fingerprint}
		if id == "10.77.0.11" {
			identity.Ports = []int{631}
			identity.Fingerprint.Services = []discovery.Service{{Port: 631, Protocol: "tcp", Name: "ipp", Product: "Simulated printer", Method: "simulated"}}
			identity.LastTrafficAt = now.Add(-time.Hour)
			identity.DiscoveredAt = now.Add(-time.Hour)
			identity.PresenceMisses = 3
		}
		if id == "10.77.0.12" {
			identity.LastTrafficAt = now.Add(-time.Hour)
			identity.DiscoveredAt = now.Add(-time.Hour)
		}
		state.Identities[id] = identity
		state.DNS = append(state.DNS, learning.DNSBinding{ClientIP: id, Address: "192.0.2.10", Name: "updates.example.test", Seen: checked, Expires: now.Add(time.Hour)})
	}
	// Initialize the existing versioned learning repository, then persist authored
	// demo state without fabricating a capture heartbeat or coverage intervals.
	live, e := learning.New(ctx, path, obs, bases)
	if e != nil {
		return e
	}
	if e = live.Close(); e != nil {
		return e
	}
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return e
	}
	defer cleanup.Close(db)
	payload, e := json.Marshal(state)
	if e != nil {
		return e
	}
	_, err = db.ExecContext(ctx, `INSERT INTO live_learning_state(id,payload) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload`, string(payload))
	return err
}

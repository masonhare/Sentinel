// Package demo generates explicitly synthetic, isolated demonstration data.
package demo

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"project-sentinel/internal/cleanup"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/detect"
	"project-sentinel/internal/discovery"
	"project-sentinel/internal/learning"
	"project-sentinel/internal/store"
)

// clinicDeviceSpec defines authored demonstration roles for the medical clinic scenario.
type clinicDeviceSpec struct {
	ID           string
	Name         string
	Category     string
	Group        string
	Protocol     string
	Transport    string
	Port         int
	MAC          string
	Manufacturer string
	Model        string
	Services     []discovery.Service
}

var clinicCatalog = []clinicDeviceSpec{
	{
		ID: "10.77.0.10", Name: "ExamRoom1-PC", Category: "Desktop", Group: "Computers",
		Protocol: "https", Transport: "tcp", Port: 445, MAC: "02:00:00:00:01:0a",
		Manufacturer: "Dell", Model: "OptiPlex 7090",
		Services: []discovery.Service{{Port: 445, Protocol: "tcp", Name: "smb", Product: "Windows 11 Workstation", Method: "metadata"}},
	},
	{
		ID: "10.77.0.11", Name: "Reception-IPP-Printer", Category: "Printer", Group: "Printers & scanners",
		Protocol: "ipp", Transport: "tcp", Port: 631, MAC: "02:00:00:00:01:0b",
		Manufacturer: "HP", Model: "LaserJet Pro MFP",
		Services: []discovery.Service{{Port: 631, Protocol: "tcp", Name: "ipp", Product: "HP LaserJet MFP", Method: "metadata"}},
	},
	{
		ID: "10.77.0.12", Name: "VitalSigns-Monitor-01", Category: "IoT sensor", Group: "IoT",
		Protocol: "mqtt", Transport: "tcp", Port: 1883, MAC: "02:00:00:00:01:0c",
		Manufacturer: "Philips Healthcare", Model: "IntelliVue MX40",
		Services: []discovery.Service{{Port: 1883, Protocol: "tcp", Name: "mqtt", Product: "Biomedical Telemetry Hub", Method: "metadata"}},
	},
	{
		ID: "10.77.0.13", Name: "Triage-Nurse-Laptop", Category: "Laptop", Group: "Computers",
		Protocol: "https", Transport: "tcp", Port: 443, MAC: "02:00:00:00:01:0d",
		Manufacturer: "Lenovo", Model: "ThinkPad T14s",
		Services: []discovery.Service{{Port: 443, Protocol: "tcp", Name: "https", Product: "Nurse Charting Terminal", Method: "metadata"}},
	},
	{
		ID: "10.77.0.14", Name: "Staff-Tablet", Category: "Tablet", Group: "Mobile devices",
		Protocol: "quic", Transport: "udp", Port: 443, MAC: "02:00:00:00:01:0e",
		Manufacturer: "Apple", Model: "iPad Air (5th Gen)",
		Services: nil,
	},
	{
		ID: "10.77.0.15", Name: "Clinic-Gateway-Router", Category: "Router", Group: "Network equipment",
		Protocol: "ntp", Transport: "udp", Port: 123, MAC: "02:00:00:00:01:0f",
		Manufacturer: "Cisco Systems", Model: "Catalyst 1000",
		Services: nil,
	},
	{
		ID: "10.77.0.16", Name: "WaitingRoom-SmartTV", Category: "Smart TV", Group: "Media & entertainment",
		Protocol: "ssdp", Transport: "udp", Port: 1900, MAC: "02:00:00:00:01:10",
		Manufacturer: "Samsung", Model: "Crystal UHD TV",
		Services: nil,
	},
	{
		ID: "10.77.0.17", Name: "EHR-Records-NAS", Category: "NAS", Group: "Storage & servers",
		Protocol: "smb", Transport: "tcp", Port: 445, MAC: "02:00:00:00:01:11",
		Manufacturer: "Synology", Model: "DiskStation DS920+",
		Services: []discovery.Service{{Port: 445, Protocol: "tcp", Name: "smb", Product: "Encrypted Clinic Archive", Method: "metadata"}},
	},
	{
		ID: "10.77.0.18", Name: "Unregistered-Guest-Device", Category: "Unknown device", Group: "Unknown",
		Protocol: "udp", Transport: "udp", Port: 9999, MAC: "02:00:00:00:01:12",
		Manufacturer: "Unknown", Model: "",
		Services: nil,
	},
}

func clinicSpecFor(id string) clinicDeviceSpec {
	for _, s := range clinicCatalog {
		if s.ID == id {
			return s
		}
	}
	panic("unknown clinic fixture: " + id)
}

// NewClinicPath creates a fresh clinic demo directory; no existing database is reused.
func NewClinicPath() (string, error) {
	if err := os.MkdirAll(filepath.Join(".sentinel", "demo", "legacy"), 0700); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(filepath.Join(".sentinel", "demo", "legacy"), "demo-clinic-")
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "clinic.db"), nil
}

func clinicIdentityEvidence(spec clinicDeviceSpec, now time.Time) discovery.Evidence {
	f := discovery.Fingerprint{
		Engine:       "native",
		Manufacturer: spec.Manufacturer,
		Model:        spec.Model,
		Services:     spec.Services,
	}
	switch spec.Category {
	case "Desktop":
		f.Advertisements = []discovery.Advertisement{{Service: "_workstation._tcp.local", Model: spec.Model, Manufacturer: spec.Manufacturer}}
	case "Printer":
		f.Advertisements = []discovery.Advertisement{{Service: "_ipp._tcp.local", Model: spec.Model, Manufacturer: spec.Manufacturer}}
	case "IoT sensor":
		f.Advertisements = []discovery.Advertisement{{Service: "_hap._tcp.local", CategoryHint: "10"}}
	case "Laptop":
		f.Advertisements = []discovery.Advertisement{{Service: "_workstation._tcp.local", Model: spec.Model, Manufacturer: spec.Manufacturer}}
	case "Tablet":
		f.Model = "iPad13,16"
	case "Router":
		f.DeviceType = "urn:schemas-upnp-org:device:InternetGatewayDevice:1"
	case "Smart TV":
		f.Advertisements = []discovery.Advertisement{{Service: "_hap._tcp.local", CategoryHint: "31"}}
	case "NAS":
		f.Advertisements = []discovery.Advertisement{{Service: "_smb._tcp.local"}}
	}
	ports := []int{}
	if spec.Port > 0 {
		ports = append(ports, spec.Port)
	}
	return discovery.Evidence{
		IP:              spec.ID,
		Name:            spec.Name,
		Source:          "multicast-dns",
		MAC:             spec.MAC,
		Checked:         now,
		PresenceChecked: true,
		Reachable:       true,
		Ports:           ports,
		Fingerprint:     f,
	}
}

// SeedClinic creates an isolated SQLite database representing the Medical Clinic
// IT Administrator (Alex) scenario. Refuses any existing path.
func SeedClinic(ctx context.Context, path string, now time.Time) (err error) {
	if now.IsZero() {
		return fmt.Errorf("demo reference time is required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("clinic demo requires a new database path: %w", err)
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
	// Anchor reference timeframe:
	// start is 8 hours prior to now.
	start := now.Truncate(time.Hour).Add(-8 * time.Hour)

	// Devices that have historical baselines (all except the new arrival 10.77.0.18).
	monitoredDevices := []string{}
	for _, spec := range clinicCatalog {
		if spec.ID != "10.77.0.18" {
			monitoredDevices = append(monitoredDevices, spec.ID)
		}
	}

	state := learning.State{
		Session: &learning.Session{
			ID:    "clinic-training",
			Start: start.Add(-7 * 24 * time.Hour),
			End:   start,
			Mode:  "synthetic-clinic",
			Phase: "monitoring",
		},
		Identities: map[string]learning.Identity{},
		Aliases:    map[string]string{},
	}

	var normalHistory []core.Observation

	for _, id := range monitoredDevices {
		spec := clinicSpecFor(id)

		// Clinic regular operational schedule: 08:00 - 18:00 UTC (10 hours daily)
		// Vital signs monitor and router run 24/7.
		var activity []core.DailyActivityWindow
		if id == "10.77.0.12" || id == "10.77.0.15" {
			activity = []core.DailyActivityWindow{{Start: 0, End: 24 * time.Hour}}
		} else {
			activity = []core.DailyActivityWindow{{Start: 8 * time.Hour, End: 18 * time.Hour}}
		}

		destinations := []string{"ehr-cloud.health.test", "dns.clinic.test", "updates.clinic.test"}
		if id == "10.77.0.12" {
			destinations = []string{"telemetry.clinic.test", "dns.clinic.test"}
		} else if id == "10.77.0.17" {
			destinations = []string{"nas-local.clinic.test", "backup-sync.internal.test"}
		}

		b := core.BaselineSnapshot{
			DeviceID:           id,
			Version:            "baseline-v1",
			Quality:            "synthetic-clinic",
			TimingReady:        true,
			SampleWindows:      168,
			ActiveWindows:      70,
			MedianBytes:        850,
			P95Bytes:           1200,
			MADBytes:           150,
			LearnedFrom:        start.Add(-7 * 24 * time.Hour),
			LearnedUntil:       start,
			BuiltAt:            start,
			MeasurementWindow:  time.Hour,
			NormalDestinations: destinations,
			NormalProtocols:    []string{"https", "dns", spec.Protocol},
			NormalDomains:      destinations,
			NormalVolume:       core.ByteRange{Min: 0, Max: 1500},
			NormalConnections:  core.ConnectionRange{Min: 0, Max: 10},
			NormalActivity:     activity,
		}
		if id == "10.77.0.12" || id == "10.77.0.15" {
			b.ActiveWindows = 168
		}

		old := b
		old.Version = "baseline-v0-" + id
		old.NormalVolume.Max = 1200
		old.P95Bytes = 1000
		old.BuiltAt = start.Add(-24 * time.Hour)
		old.LearnedUntil = old.BuiltAt

		state.Versions = append(state.Versions,
			learning.Version{Snapshot: old, ApprovedAt: old.BuiltAt, SessionID: "clinic-v0-training"},
			learning.Version{Snapshot: b, ApprovedAt: b.BuiltAt, SessionID: "clinic-training"},
		)
		state.Candidates = append(state.Candidates,
			learning.Profile{DeviceID: id, Snapshot: b, Eligible: true, Approved: true, Reason: "SIMULATED clinic approved training profile"},
		)

		// Create a realistic reversible drift proposal on ExamRoom1-PC for the vendor backup
		if id == "10.77.0.10" {
			candidate := b
			candidate.Version = "baseline-v2-examroom1"
			candidate.NormalDestinations = append(append([]string{}, b.NormalDestinations...), "backup-vault.healthbackup.test")
			candidate.NormalVolume.Max = 20_000_000
			candidate.P95Bytes = 18_000_000
			candidate.SampleWindows = 3
			candidate.ActiveWindows = 3
			candidate.LearnedFrom = now.Add(-3 * time.Hour)
			candidate.LearnedUntil = now
			candidate.BuiltAt = now
			state.Drift = append(state.Drift, learning.DriftProposal{
				ID:        "baseline-v2-examroom1",
				DeviceID:  id,
				Base:      b,
				Candidate: candidate,
				Status:    "pending",
				CreatedAt: now,
				Reasons: []string{
					"SIMULATED clinic scenario: persistent offsite database backup destination and volume update proposed for operator review",
				},
			})
		}

		if err = bases.Save(ctx, b); err != nil {
			return err
		}

		// Historical observations (across 7 days, during active windows)
		for h := 168; h > 0; h-- {
			at := start.Add(-time.Duration(h) * time.Hour)
			offset := at.Sub(at.Truncate(24 * time.Hour))
			allowed := false
			for _, w := range activity {
				if offset >= w.Start && offset < w.End {
					allowed = true
					break
				}
			}
			if allowed {
				total := int64(700 + (h%5)*100)
				normalHistory = append(normalHistory,
					core.Observation{DeviceID: id, Destination: destinations[0], Protocol: "https", Bytes: total - 200, Connections: 2, ObservedAt: at},
					core.Observation{DeviceID: id, Destination: "dns.clinic.test", Protocol: "dns", Bytes: 100, Connections: 1, ObservedAt: at.Add(time.Minute)},
					core.Observation{DeviceID: id, Destination: destinations[len(destinations)-1], Protocol: spec.Protocol, Bytes: 100, Connections: 1, ObservedAt: at.Add(2 * time.Minute)},
				)
			}
		}
	}

	if err = obs.SaveObservations(ctx, normalHistory); err != nil {
		return err
	}

	// Canonical demo scenarios:
	// 0: 10.77.0.18 -> New device (unregistered guest phone/device on clinical subnet)
	// 1: 10.77.0.12 -> New destination (unprofiled vendor diagnostic endpoint)
	// 2: 10.77.0.10 -> The Central Story Anomaly: 2:00 AM off-hours 15.5 MB transfer to backup-vault.healthbackup.test (Volume Spike + Timing Deviation + New Destination)
	// 3: 10.77.0.11 -> Timing deviation (Reception printer active at midnight)
	events := []core.Observation{
		{DeviceID: "10.77.0.18", Destination: "external-stream.example.test", Protocol: "https", Bytes: 500, Connections: 1},
		{DeviceID: "10.77.0.12", Destination: "telemetry-aux.health.test", Protocol: "mqtt", Bytes: 600, Connections: 1},
		{DeviceID: "10.77.0.10", Destination: "backup-vault.healthbackup.test", Protocol: "https", Bytes: 15_500_000, Connections: 4},
		{DeviceID: "10.77.0.11", Destination: "printer-jobs.internal.test", Protocol: "ipp", Bytes: 800, Connections: 1},
	}

	detector, err := detect.New(bases, detect.DefaultConfig())
	if err != nil {
		return err
	}

	for i, event := range events {
		at := start.Add(time.Duration(i) * time.Hour)
		event.ObservedAt = at.Add(15 * time.Minute)

		if err = obs.SaveObservations(ctx, []core.Observation{event}); err != nil {
			return err
		}
		found, e := detector.Detect(ctx, []core.Observation{event}, at, at.Add(time.Hour), now)
		if e != nil {
			return e
		}
		if len(found) == 0 {
			return fmt.Errorf("clinic scenario %d generated no findings", i)
		}

		// For each detected finding in this scenario window
		for _, c := range found {
			c.UpdatedAt = now

			switch i {
			case 0:
				c.Status = core.StatusDetected
				c.Risk = core.RiskMedium
				c.Notes = "SIMULATED: Unrecognized MAC address on clinical subnet; flagged for quarantine and inspection."
				c.ReviewedBy = ""
				c.NotificationStatus = core.NotificationNone

			case 1:
				c.Status = core.StatusExplained
				c.Risk = core.RiskLow
				c.Notes = "Triage note (Alex - IT Admin): Vendor routine remote sensor telemetry check; confirmed with Biomedical Engineering."
				c.ReviewedBy = "Alex (Clinic IT Admin)"
				c.NotesUpdatedAt = now
				c.NotificationStatus = core.NotificationDelivered
				c.NotifiedAt = now

			case 2:
				// The Central Demo Finding: ExamRoom1-PC off-hours backup
				c.Status = core.StatusReviewing
				c.Risk = core.RiskHigh
				c.Notes = "Triage note (Alex - IT Admin): Verified with EHR cloud vendor: scheduled encrypted offsite database backup. Validated hash and destination backup-vault.healthbackup.test. Baseline update proposed."
				c.ReviewedBy = "Alex (Clinic IT Admin)"
				c.NotesUpdatedAt = now
				c.NotificationStatus = core.NotificationDelivered
				c.NotifiedAt = now

			case 3:
				c.Status = core.StatusDismissed
				c.Risk = core.RiskLow
				c.Notes = "Triage note (Alex - IT Admin): Night shift facilities crew printed maintenance log; benign activity."
				c.ReviewedBy = "Alex (Clinic IT Admin)"
				c.NotesUpdatedAt = now
				c.NotificationStatus = core.NotificationSuppressedCooldown
			}

			if err = changes.Save(ctx, c); err != nil {
				return err
			}
		}

		// Populate 2 historical days of benchmark observations/findings for audit report integrity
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
			for _, sample := range earlier {
				sample.Risk = []core.RiskLevel{core.RiskMedium, core.RiskLow, core.RiskHigh, core.RiskLow}[i]
				sample.Status = []core.ChangeStatus{core.StatusDetected, core.StatusReviewing, core.StatusExplained, core.StatusDismissed}[(i+day)%4]
				sample.Notes = "SIMULATED: Historical clinic audit evidence."
				sample.ReviewedBy = "Alex (Clinic IT Admin)"
				sample.NotesUpdatedAt = now
				sample.UpdatedAt = now
				sample.NotificationStatus = core.NotificationDelivered
				sample.NotifiedAt = now
				if err = changes.Save(ctx, sample); err != nil {
					return err
				}
			}
		}
	}

	// Add recent observations so device inventory shows active traffic and correct bytes
	var recent []core.Observation
	for i, id := range monitoredDevices {
		recent = append(recent, core.Observation{
			DeviceID:    id,
			Destination: "ehr-cloud.health.test",
			Protocol:    "https",
			Bytes:       int64(400 + i*150),
			Connections: 1,
			ObservedAt:  now.Add(-time.Minute),
		})
	}
	if err = obs.SaveObservations(ctx, recent); err != nil {
		return err
	}

	// Save discovery identities and DNS records for all clinic devices
	for _, spec := range clinicCatalog {
		checked := now.Add(-time.Minute)
		evidence := clinicIdentityEvidence(spec, checked)
		identity := learning.Identity{
			IP:                spec.ID,
			Name:              spec.Name,
			NameSource:        evidence.Source,
			DeviceType:        spec.Category,
			MACs:              []string{spec.MAC},
			Checked:           checked,
			DiscoveredAt:      checked,
			PresenceCheckedAt: checked,
			LastTrafficAt:     checked,
			LastSeen:          checked,
			Ports:             evidence.Ports,
			Fingerprint:       evidence.Fingerprint,
		}
		if spec.ID == "10.77.0.11" {
			identity.Ports = []int{631}
			identity.Fingerprint.Services = []discovery.Service{{Port: 631, Protocol: "tcp", Name: "ipp", Product: "HP LaserJet MFP", Method: "simulated"}}
		}
		state.Identities[spec.ID] = identity
		state.DNS = append(state.DNS, learning.DNSBinding{
			ClientIP: spec.ID,
			Address:  "192.0.2.20",
			Name:     "ehr-cloud.health.test",
			Seen:     checked,
			Expires:  now.Add(time.Hour),
		})
	}

	// Persist live learning state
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

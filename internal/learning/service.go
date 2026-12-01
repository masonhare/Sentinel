// Package learning manages explicitly approved live behavioral profiles.
package learning

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"project-sentinel/internal/cleanup"
	"sort"
	"strings"
	"sync"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/discovery"
)

// ErrConflict identifies an action unavailable in the current learning phase.
var ErrConflict = errors.New("learning action is not available in the current phase")

// ErrInsufficient identifies insufficient verified measurement coverage.
var ErrInsufficient = errors.New("not enough complete covered measurement windows; continue learning")

// ErrInvalid identifies an invalid learning request.
var ErrInvalid = errors.New("invalid learning request")

func invalid(message string) error { return fmt.Errorf("%w: %s", ErrInvalid, message) }

// Coverage records measurement intervals with verified collection coverage.
type Coverage struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	RunID string    `json:"runId"`
}

// Session creates an expiring account session and CSRF token.
type Session struct {
	ID    string    `json:"id"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	Mode  string    `json:"mode"`
	Phase string    `json:"phase"`
}

// Profile contains a proposed or approved device traffic profile.
type Profile struct {
	DeviceID string                `json:"deviceId"`
	Snapshot core.BaselineSnapshot `json:"snapshot"`
	Eligible bool                  `json:"eligible"`
	Reason   string                `json:"reason"`
	Approved bool                  `json:"approved"`
}

// Version records a saved traffic-profile version and its approval state.
type Version struct {
	Snapshot   core.BaselineSnapshot `json:"snapshot"`
	ApprovedAt time.Time             `json:"approvedAt"`
	SessionID  string                `json:"sessionId"`
}

// Identity contains the saved device identification profile and its evidence.
type Identity struct {
	IP                string                `json:"ip"`
	MACs              []string              `json:"macs"`
	Name              string                `json:"name,omitempty"`
	NameSource        string                `json:"nameSource,omitempty"`
	Label             string                `json:"label,omitempty"`
	DeviceType        string                `json:"deviceType,omitempty"`
	Ports             []int                 `json:"ports,omitempty"`
	Checked           time.Time             `json:"checked,omitempty"`
	DiscoveredAt      time.Time             `json:"discoveredAt,omitempty"`
	LastTrafficAt     time.Time             `json:"lastTrafficAt,omitempty"`
	PresenceCheckedAt time.Time             `json:"presenceCheckedAt,omitempty"`
	PresenceMisses    int                   `json:"presenceMisses,omitempty"`
	Fingerprint       discovery.Fingerprint `json:"fingerprint,omitempty"`
	LastSeen          time.Time             `json:"lastSeen"`
}

// DNSBinding associates a client's observed DNS answer with its validity interval.
type DNSBinding struct {
	ClientIP string    `json:"clientIp"`
	Address  string    `json:"address"`
	Name     string    `json:"name"`
	Seen     time.Time `json:"seen"`
	Expires  time.Time `json:"expires"`
}

// State contains persisted learning, identity and reset metadata.
type State struct {
	DiscoveryOptions *discovery.Settings `json:"discoverySettings,omitempty"`
	DriftError       string              `json:"driftError,omitempty"`
	Drift            []DriftProposal     `json:"drift"`
	DriftCheckedAt   time.Time           `json:"driftCheckedAt"`
	ResetAt          time.Time           `json:"resetAt,omitempty"`
	Session          *Session            `json:"session"`
	Candidates       []Profile           `json:"candidates"`
	Versions         []Version           `json:"versions"`
	Coverage         []Coverage          `json:"coverage"`
	Identities       map[string]Identity `json:"identities"`
	Aliases          map[string]string   `json:"aliases"`
	DNS              []DNSBinding        `json:"dns"`
}

// Status returns the current receiver state and measured progress.
type Status struct {
	DiscoveryOptions  discovery.Settings     `json:"discoverySettings"`
	DiscoveryNetworks []string               `json:"discoveryNetworks"`
	DriftError        string                 `json:"driftError,omitempty"`
	Drift             []DriftProposal        `json:"drift"`
	DriftCheckedAt    time.Time              `json:"driftCheckedAt"`
	UntrainedDevices  []string               `json:"untrainedDevices"`
	Enabled           bool                   `json:"enabled"`
	Phase             string                 `json:"phase"`
	Session           *Session               `json:"session"`
	Profiles          []Profile              `json:"profiles"`
	Versions          []Version              `json:"versions"`
	CoveredSeconds    float64                `json:"coveredSeconds"`
	CaptureHealthy    bool                   `json:"captureHealthy"`
	Identities        map[string]Identity    `json:"identities"`
	Aliases           map[string]string      `json:"aliases"`
	DNS               []DNSBinding           `json:"dns"`
	Discovery         discovery.EngineStatus `json:"discovery"`
}

// Service coordinates this package's runtime operations and state.
type Service struct {
	localAddress      func(string) bool
	discoveryNetworks func() []*net.IPNet
	mu                sync.Mutex
	state             State
	repo              *repository
	observations      core.ObservationStore
	baselines         core.BaselineStore
	lastHeartbeat     time.Time
	runID             string
	discoveryStatus   discovery.EngineStatus
}

// IsLearning reports whether a learning session is active.
func (s *Service) IsLearning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Session != nil && s.state.Session.Phase == "learning"
}

// SetLANScope sets the monitored interface prefixes before collection begins.
// Configure before starting capture or serving requests. Old records stay stored,
// but only hosts on the selected capture LAN can train or approve live profiles.
func (s *Service) SetLANScope(networks []*net.IPNet) {
	s.localAddress = func(id string) bool { return core.HostOnLAN(id, networks) }
}
func (s *Service) inScope(id string) bool { return s.localAddress == nil || s.localAddress(id) }

// New initializes this package's service with the supplied dependencies.
func New(ctx context.Context, path string, observations core.ObservationStore, baselines core.BaselineStore) (*Service, error) {
	r, err := openRepository(ctx, path)
	if err != nil {
		return nil, err
	}
	state, err := r.load(ctx)
	if err != nil {
		cleanup.Report(r.close())
		return nil, err
	}
	if state.Identities == nil {
		state.Identities = map[string]Identity{}
	}
	if state.Aliases == nil {
		state.Aliases = map[string]string{}
	}
	return &Service{state: state, repo: r, observations: observations, baselines: baselines}, nil
}

// Close releases the receiver's owned resources.
func (s *Service) Close() error { return s.repo.close() }

// DatabaseStats returns connection-pool statistics for the backing database.
func (s *Service) DatabaseStats() sql.DBStats {
	if s == nil || s.repo == nil || s.repo.db == nil {
		return sql.DBStats{}
	}
	return s.repo.db.Stats()
}
func clone[T any](value T) T {
	raw, _ := json.Marshal(value)
	var result T
	_ = json.Unmarshal(raw, &result)
	return result
}
func (s *Service) persist(ctx context.Context, next State, b *core.BaselineSnapshot) error {
	if err := s.repo.save(ctx, next, b, s.baselines); err != nil {
		return err
	}
	s.state = next
	return nil
}

// Heartbeat is emitted by the launcher only while its capture child is alive.
// A restart, changed run ID, or missed heartbeat breaks coverage continuity.
func (s *Service) Heartbeat(ctx context.Context, runID string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if runID == "" || len(runID) > 128 {
		return invalid("invalid capture run identifier")
	}
	now = now.UTC()
	next := clone(s.state)
	if !s.lastHeartbeat.IsZero() && !now.After(s.lastHeartbeat) {
		return invalid("capture clock did not advance")
	}
	if runID == s.runID && !s.lastHeartbeat.IsZero() && now.Sub(s.lastHeartbeat) <= 6*time.Second && len(next.Coverage) > 0 {
		next.Coverage[len(next.Coverage)-1].End = now
	} else {
		next.Coverage = append(next.Coverage, Coverage{now, now, runID})
	}
	// Keep a month of raw coverage; frozen profile metadata remains in versions.
	cut := now.Add(-30 * 24 * time.Hour)
	kept := next.Coverage[:0]
	for _, c := range next.Coverage {
		if c.End.After(cut) {
			kept = append(kept, c)
		}
	}
	next.Coverage = kept
	if err := s.persist(ctx, next, nil); err != nil {
		return err
	}
	s.lastHeartbeat = now
	s.runID = runID
	return nil
}

// Start begins a learning session with the requested mode and start time.
func (s *Service) Start(ctx context.Context, mode string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if mode != "demo" && mode != "standard" {
		return invalid("mode must be demo or standard")
	}
	if s.state.Session != nil && s.state.Session.Phase == "learning" {
		return ErrConflict
	}
	if s.lastHeartbeat.IsZero() || now.Before(s.lastHeartbeat) || now.Sub(s.lastHeartbeat) > 6*time.Second {
		return fmt.Errorf("%w: capture heartbeat is missing; run start.cmd and wait for capture readiness", ErrConflict)
	}
	next := clone(s.state)
	next.Session = &Session{ID: fmt.Sprintf("learning-%d", now.UnixNano()), Start: now.UTC(), Mode: mode, Phase: "learning"}
	next.Candidates = nil
	return s.persist(ctx, next, nil)
}

// Review ends learning and prepares profiles for operator review.
func (s *Service) Review(ctx context.Context, now time.Time) error {
	s.mu.Lock()
	if s.state.Session == nil || s.state.Session.Phase != "learning" {
		s.mu.Unlock()
		return ErrConflict
	}
	state := clone(s.state)
	s.mu.Unlock()
	profiles, err := s.build(ctx, state, now)
	if err != nil {
		return err
	}
	eligible := false
	for _, p := range profiles {
		eligible = eligible || p.Eligible
	}
	if !eligible {
		return ErrInsufficient
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// Heartbeats and metadata may advance during the historical query. Preserve
	// those updates, but never publish candidates from a cancelled/reset session.
	if s.state.Session == nil || s.state.Session.ID != state.Session.ID || s.state.Session.Phase != "learning" || !s.state.ResetAt.Equal(state.ResetAt) {
		return ErrConflict
	}
	next := clone(s.state)
	next.Session.End = now.UTC()
	next.Session.Phase = "review"
	next.Candidates = profiles
	return s.persist(ctx, next, nil)
}

// Approve approves the proposed traffic profile for a device.
func (s *Service) Approve(ctx context.Context, deviceID string, now time.Time) error {
	if !s.inScope(deviceID) {
		return invalid("baseline approval requires a device on the capture LAN")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Session == nil || (s.state.Session.Phase != "review" && s.state.Session.Phase != "monitoring") {
		return ErrConflict
	}
	next := clone(s.state)
	for i := range next.Candidates {
		p := &next.Candidates[i]
		if p.DeviceID != deviceID {
			continue
		}
		if !p.Eligible {
			return ErrInsufficient
		}
		if p.Approved {
			return nil
		}
		p.Approved = true
		next.Session.Phase = "monitoring"
		next.Versions = append(next.Versions, Version{clone(p.Snapshot), now.UTC(), next.Session.ID})
		return s.persist(ctx, next, &p.Snapshot)
	}
	return invalid("candidate device was not found")
}

// Cancel cancels the active learning session.
func (s *Service) Cancel(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := clone(s.state)
	if next.Session != nil {
		next.Session.Phase = "monitoring"
	}
	if len(next.Versions) == 0 {
		next.Session = nil
	}
	next.Candidates = nil
	return s.persist(ctx, next, nil)
}

// Status returns the current receiver state and measured progress.
func (s *Service) Status(ctx context.Context, now time.Time) (Status, error) {
	s.mu.Lock()
	state := clone(s.state)
	lastHeartbeat := s.lastHeartbeat
	s.mu.Unlock()
	// Historical reads and profile calculations must not stop packet metadata,
	// inventory reads, or the launcher's coverage heartbeat.
	phase := "untrained"
	if len(state.Versions) > 0 {
		phase = "monitoring"
	}
	profiles := []Profile{}
	for _, p := range state.Candidates {
		if s.inScope(p.DeviceID) {
			profiles = append(profiles, p)
		}
	}
	versions := []Version{}
	for _, v := range state.Versions {
		if s.inScope(v.Snapshot.DeviceID) {
			versions = append(versions, v)
		}
	}
	for ip := range state.Identities {
		if !s.inScope(ip) {
			delete(state.Identities, ip)
		}
	}
	dns := []DNSBinding{}
	for _, binding := range state.DNS {
		if s.inScope(binding.ClientIP) {
			dns = append(dns, binding)
		}
	}
	if state.Session != nil {
		phase = state.Session.Phase
		if phase == "learning" {
			var err error
			profiles, err = s.build(ctx, state, now)
			if err != nil {
				return Status{}, err
			}
		}
	}
	if profiles == nil {
		profiles = []Profile{}
	}
	if state.Versions == nil {
		state.Versions = []Version{}
	}
	var seconds float64
	for _, c := range state.Coverage {
		start, end := c.Start, c.End
		if state.Session != nil {
			if start.Before(state.Session.Start) {
				start = state.Session.Start
			}
			if !state.Session.End.IsZero() && end.After(state.Session.End) {
				end = state.Session.End
			}
		}
		if end.After(start) {
			seconds += end.Sub(start).Seconds()
		}
	}
	devices, err := s.observations.ListDevices(ctx)
	if err != nil {
		return Status{}, err
	}
	untrained := []string{}
	seen := map[string]bool{}
	for _, device := range devices {
		id := canonical(state, device.DeviceID)
		if !s.inScope(device.DeviceID) || !s.inScope(id) {
			continue
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		_, err := s.baselines.GetCurrent(ctx, id)
		if errors.Is(err, core.ErrBaselineNotFound) {
			untrained = append(untrained, id)
		} else if err != nil {
			return Status{}, err
		}
	}
	s.mu.Lock()
	lastHeartbeat = s.lastHeartbeat
	stale := !s.state.ResetAt.Equal(state.ResetAt) || !sameSession(s.state.Session, state.Session)
	s.mu.Unlock()
	if stale {
		return Status{}, ErrConflict
	}
	return Status{DiscoveryOptions: s.DiscoverySettings(), DiscoveryNetworks: s.DiscoveryNetworks(), DriftError: state.DriftError, Drift: state.Drift, DriftCheckedAt: state.DriftCheckedAt, UntrainedDevices: untrained, Enabled: true, Phase: phase, Session: state.Session, Profiles: profiles, Versions: versions, CoveredSeconds: seconds, CaptureHealthy: !lastHeartbeat.IsZero() && !now.Before(lastHeartbeat) && now.Sub(lastHeartbeat) <= 6*time.Second, Identities: state.Identities, Aliases: state.Aliases, DNS: dns}, ctx.Err()
}
func sameSession(a, b *Session) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.ID == b.ID && a.Phase == b.Phase
}

// Canonical resolves an observed identity to its approved device identifier.
func (s *Service) Canonical(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return canonical(s.state, id)
}
func canonical(state State, id string) string {
	for i := 0; i < 16; i++ {
		next := state.Aliases[id]
		if next == "" || next == id {
			return id
		}
		id = next
	}
	return id
}

// Link records an operator-approved alias between observed device identities.
// Alias changes require observed shared MAC evidence and explicit operator review.
// Old records remain unchanged; window queries include the approved aliases.
func (s *Service) Link(ctx context.Context, ip, target string) error {
	if !s.inScope(ip) || !s.inScope(target) {
		return invalid("identity links require devices on the capture LAN")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ip == target || ip == "" || target == "" {
		return invalid("choose two different observed IP identities")
	}
	target = canonical(s.state, target)
	if canonical(s.state, target) == ip {
		return invalid("identity link would form a cycle")
	}
	a, b := s.state.Identities[ip], s.state.Identities[target]
	shared := false
	for _, x := range a.MACs {
		for _, y := range b.MACs {
			shared = shared || x == y
		}
	}
	if !shared {
		return invalid("identities have no shared observed MAC; refusing an unsupported merge")
	}
	if len(a.MACs) != 1 || len(b.MACs) != 1 {
		return invalid("ambiguous MAC evidence requires investigation; identities remain separate")
	}
	if s.state.Session != nil && s.state.Session.Phase == "learning" {
		return fmt.Errorf("%w: finish or cancel learning before changing identity links", ErrConflict)
	}
	next := clone(s.state)
	next.Aliases[ip] = target
	return s.persist(ctx, next, nil)
}

// Identity records an observed IP and MAC association.
func (s *Service) Identity(ip, mac string, at time.Time) {
	if ip == "" || mac == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.state.Identities) >= 4096 && s.state.Identities[ip].IP == "" {
		return
	}
	id := s.state.Identities[ip]
	if at.Before(s.state.ResetAt) {
		return
	}
	id.IP = ip
	id.LastSeen = at.UTC()
	found := false
	for _, m := range id.MACs {
		found = found || m == mac
	}
	if !found && len(id.MACs) < 4 {
		id.MACs = append(id.MACs, mac)
	}
	s.state.Identities[ip] = id
}

// DeviceIdentity returns captured metadata without changing stable device IDs.
func (s *Service) DeviceIdentity(ip string) (string, []string, string) {
	if s == nil {
		return "", nil, ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.state.Identities[ip]
	if id.Label != "" {
		return id.Label, append([]string(nil), id.MACs...), "manual"
	}
	return id.Name, append([]string(nil), id.MACs...), id.NameSource
}

// DeviceProfile returns the saved identity profile for an address.
func (s *Service) DeviceProfile(ip string) Identity {
	if s == nil {
		return Identity{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.state.Identities[ip])
}

// Enrich merges observed discovery evidence into device identity state.
func (s *Service) Enrich(ctx context.Context, e discovery.Evidence) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.state.Identities) >= 4096 && s.state.Identities[e.IP].IP == "" {
		return nil
	}
	next := clone(s.state)
	id := next.Identities[e.IP]
	if e.Checked.Before(next.ResetAt) {
		return nil
	}
	id.IP = e.IP
	if e.MAC != "" {
		found := false
		for _, mac := range id.MACs {
			if mac == e.MAC {
				found = true
			}
		}
		if !found && len(id.MACs) < 16 {
			id.MACs = append(id.MACs, e.MAC)
		}
	}
	if e.Name != "" && (e.Source == "local-host" || id.Name == "" || id.NameSource == "reverse-dns" || id.NameSource == "mdns-query") {
		id.Name, id.NameSource = e.Name, e.Source
	}
	if e.Fingerprint.Engine != "" || e.Ports != nil {
		id.Ports, id.DeviceType, id.Checked = e.Ports, e.Label, e.Checked
	}
	if e.Reachable {
		if e.Checked.After(id.DiscoveredAt) {
			id.DiscoveredAt = e.Checked
		}
	}
	if e.PresenceChecked && e.Checked.After(id.PresenceCheckedAt) {
		id.PresenceCheckedAt = e.Checked
		if e.Reachable {
			id.PresenceMisses = 0
		} else {
			id.PresenceMisses++
		}
	}
	if e.Fingerprint.Engine != "" {
		// A silent or partial probe does not invalidate previously observed metadata.
		previous := id.Fingerprint
		id.Fingerprint = e.Fingerprint
		if previous.Engine == e.Fingerprint.Engine {
			if id.Fingerprint.DeviceType == "" {
				id.Fingerprint.DeviceType = previous.DeviceType
			}
			if id.Fingerprint.LocalMAC == "" {
				id.Fingerprint.LocalMAC = previous.LocalMAC
			}
			if id.Fingerprint.Model == "" {
				id.Fingerprint.Model = previous.Model
			}
			if id.Fingerprint.Manufacturer == "" {
				id.Fingerprint.Manufacturer = previous.Manufacturer
			}
			if id.Fingerprint.LocalCategory == "" {
				id.Fingerprint.LocalCategory = previous.LocalCategory
			}
			id.Fingerprint.Advertisements = discovery.MergeAdvertisements(previous.Advertisements, id.Fingerprint.Advertisements)
			if len(id.Fingerprint.Services) == 0 {
				id.Fingerprint.Services = previous.Services
			}
		}
	}
	next.Identities[e.IP] = id
	return s.persist(ctx, next, nil)
}

// DiscoveryState records current discovery-engine progress.
func (s *Service) DiscoveryState(status discovery.EngineStatus) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Late callbacks from pre-reset workers cannot restore old progress.
	if !status.ResetAt.Equal(s.state.ResetAt) {
		return
	}
	s.discoveryStatus = status
}

// DiscoveryReport returns the latest discovery-engine progress snapshot.
func (s *Service) DiscoveryReport() discovery.EngineStatus {
	if s == nil {
		return discovery.EngineStatus{Stage: "disabled"}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.discoveryStatus)
}

// DeviceProfiles returns the current address-to-identity profile snapshot.
func (s *Service) DeviceProfiles() map[string]Identity {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.state.Identities)
}

// DiscoveredDevices returns the currently known discovered address identifiers.
func (s *Service) DiscoveredDevices() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var result []string
	for ip, id := range s.state.Identities {
		// Source-packet evidence is available before a buffered traffic batch
		// reaches observation storage. Include it for prompt identification,
		// without fabricating a discovery response timestamp.
		if !id.DiscoveredAt.IsZero() || !id.LastTrafficAt.IsZero() {
			result = append(result, ip)
		}
	}
	return result
}

// Label saves an operator-provided device label.
func (s *Service) Label(ctx context.Context, ip, label string) error {
	if len(label) > 100 || strings.ContainsAny(label, "\r\n\x00") {
		return invalid("label must be at most 100 characters on one line")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := clone(s.state)
	id, ok := next.Identities[ip]
	if !ok {
		return invalid("device identity not observed")
	}
	id.Label = strings.TrimSpace(label)
	next.Identities[ip] = id
	return s.persist(ctx, next, nil)
}

// Hostname records an observed device hostname with its evidence source.
func (s *Service) Hostname(ip, name, source string, at time.Time) {
	if ip == "" || name == "" || len(name) > 253 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.state.Identities) >= 4096 && s.state.Identities[ip].IP == "" {
		return
	}
	id := s.state.Identities[ip]
	if id.NameSource == "local-host" || (at.Before(id.LastSeen) && id.Name != "") {
		return
	}
	if at.Before(s.state.ResetAt) {
		return
	}
	id.IP, id.Name, id.NameSource, id.LastSeen = ip, name, source, at.UTC()
	s.state.Identities[ip] = id
}

// DNS records observed DNS context for device destination attribution.
func (s *Service) DNS(binding DNSBinding) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if binding.Seen.Before(s.state.ResetAt) {
		return
	}
	if len(s.state.DNS) >= 10000 {
		s.state.DNS = append([]DNSBinding(nil), s.state.DNS[1000:]...)
	}
	s.state.DNS = append(s.state.DNS, binding)
}

// Domain resolves observed destination DNS context at the requested time.
func (s *Service) Domain(device, address string, at time.Time) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return domain(s.state, device, address, at)
}
func domain(state State, device, address string, at time.Time) string {
	name := ""
	var seen time.Time
	for _, b := range state.DNS {
		if canonical(state, b.ClientIP) == device && b.Address == address && !at.Before(b.Seen) && at.Before(b.Expires) && b.Seen.After(seen) {
			name, seen = b.Name, b.Seen
		}
	}
	return name
}

// Window returns observations for a canonical device within a time interval.
func (s *Service) Window(ctx context.Context, id string, start, end time.Time) ([]core.Observation, error) {
	s.mu.Lock()
	state := clone(s.state)
	s.mu.Unlock()
	return s.window(ctx, state, id, start, end)
}
func (s *Service) window(ctx context.Context, state State, id string, start, end time.Time) ([]core.Observation, error) {
	devices, err := s.observations.ListDevices(ctx)
	if err != nil {
		return nil, err
	}
	return s.windowForDevices(ctx, state, devices, id, start, end)
}
func (s *Service) windowForDevices(ctx context.Context, state State, devices []core.DeviceTraffic, id string, start, end time.Time) ([]core.Observation, error) {
	var items []core.Observation
	for _, d := range devices {
		if !s.inScope(d.DeviceID) || canonical(state, d.DeviceID) != id {
			continue
		}
		obs, err := s.observations.ListObservations(ctx, d.DeviceID, start, end)
		if err != nil {
			return nil, err
		}
		for _, o := range obs {
			o.DeviceID = id
			items = append(items, o)
		}
	}
	return items, ctx.Err()
}

// CanAnalyze reports whether a device has an approved analysis profile.
func (s *Service) CanAnalyze(ctx context.Context, id string) (bool, error) {
	_, err := s.baselines.GetCurrent(ctx, id)
	if errors.Is(err, core.ErrBaselineNotFound) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.state.Session == nil || s.state.Session.Phase != "monitoring" || len(s.state.Versions) == 0 {
			return false, nil
		}
		for _, p := range s.state.Candidates {
			if p.DeviceID == id && !p.Approved {
				return false, nil
			}
		}
		return true, nil
	}
	return err == nil, err
}

// UntrainedWindow returns the provisional observation window for untrained devices.
func (s *Service) UntrainedWindow() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Session != nil && s.state.Session.Mode == "demo" {
		return 10 * time.Second
	}
	return time.Minute
}

// MonitorEpoch returns the active post-approval monitoring epoch identifier.
func (s *Service) MonitorEpoch() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Session != nil {
		return s.state.Session.ID
	}
	return "initial"
}

func covered(state State, start, end time.Time) bool {
	for _, c := range state.Coverage {
		if !c.Start.After(start) && !c.End.Before(end) {
			return true
		}
	}
	return false
}

// Covered reports whether the full measurement interval has capture coverage.
func (s *Service) Covered(start, end time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return covered(s.state, start, end)
}
func percentile(values []int64, p float64) int64 {
	if len(values) == 0 {
		return 0
	}
	v := append([]int64(nil), values...)
	sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
	i := int(math.Ceil(p*float64(len(v)))) - 1
	if i < 0 {
		i = 0
	}
	return v[i]
}
func keys(m map[string]bool) []string {
	v := make([]string, 0, len(m))
	for key := range m {
		v = append(v, key)
	}
	sort.Strings(v)
	return v
}
func (s *Service) build(ctx context.Context, state State, now time.Time) ([]Profile, error) {
	session := state.Session
	if session == nil {
		return []Profile{}, nil
	}
	// Allow pending capture flushes to reach storage before freezing a bucket.
	end := now.UTC().Add(-10 * time.Second)
	if !session.End.IsZero() {
		end = session.End.Add(-10 * time.Second)
	}
	duration, minWindows := time.Minute, 30
	if session.Mode == "demo" {
		duration, minWindows = 10*time.Second, 6
	}
	start := session.Start.Truncate(duration)
	if start.Before(session.Start) {
		start = start.Add(duration)
	}
	end = end.Truncate(duration)
	devices, err := s.observations.ListDevices(ctx)
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, d := range devices {
		if s.inScope(d.DeviceID) && s.inScope(canonical(state, d.DeviceID)) {
			ids[canonical(state, d.DeviceID)] = true
		}
	}
	profiles := []Profile{}
	resolveDomain := indexedDomains(state)
	for _, id := range keys(ids) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p := Profile{DeviceID: id, Reason: "Waiting for complete covered measurement windows"}
		if !end.After(start) {
			profiles = append(profiles, p)
			continue
		}
		items, err := s.windowForDevices(ctx, state, devices, id, start, end)
		if err != nil {
			return nil, err
		}
		if len(items) == 0 {
			continue
		}
		first := end
		for _, o := range items {
			if o.ObservedAt.Before(first) {
				first = o.ObservedAt
			}
		}
		buckets := map[time.Time][]core.Observation{}
		for _, o := range items {
			key := o.ObservedAt.UTC().Truncate(duration)
			buckets[key] = append(buckets[key], o)
		}
		volumes := []int64{}
		activeVolumes, activeConnections := []int64{}, []int64{}
		activeWindows := 0
		destinations, protocols, domains := map[string]bool{}, map[string]bool{}, map[string]bool{}
		hours := map[int]bool{}
		for bucket := first.Truncate(duration); !bucket.Add(duration).After(end); bucket = bucket.Add(duration) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if bucket.Before(start) || !covered(state, bucket, bucket.Add(duration)) {
				continue
			}
			var bytes, conns int64
			for _, o := range buckets[bucket] {
				if o.Bytes > math.MaxInt64-bytes {
					return nil, errors.New("training traffic total overflow")
				}
				bytes += o.Bytes
				if int64(o.Connections) > math.MaxInt64-conns {
					return nil, errors.New("training connection total overflow")
				}
				conns += int64(o.Connections)
				destinations[o.Destination] = true
				protocols[o.Protocol] = true
				hours[o.ObservedAt.UTC().Hour()] = true
				if name := resolveDomain(id, o.Destination, o.ObservedAt); name != "" {
					domains[name] = true
				}
			}
			volumes = append(volumes, bytes)
			if len(buckets[bucket]) > 0 {
				activeWindows++
				activeVolumes = append(activeVolumes, bytes)
				activeConnections = append(activeConnections, conns)
			}
		}
		// Model burst size from active windows separately from covered idle time.
		// Otherwise a mostly idle IoT device could have P95=0 and alert on every
		// legitimate scheduled transmission.
		median, p95 := percentile(activeVolumes, .5), percentile(activeVolumes, .95)
		deviations := []int64{}
		for _, v := range activeVolumes {
			diff := v - median
			if diff < 0 {
				diff = -diff
			}
			deviations = append(deviations, diff)
		}
		quality := "provisional"
		var coverage time.Duration
		for _, c := range state.Coverage {
			a, b := c.Start, c.End
			if a.Before(first) {
				a = first
			}
			if b.After(end) {
				b = end
			}
			if b.After(a) {
				coverage += b.Sub(a)
			}
		}
		timingReady := end.Sub(first) >= 7*24*time.Hour && coverage >= 6*24*time.Hour
		activity := []core.DailyActivityWindow{{Start: 0, End: 24 * time.Hour}}
		if timingReady {
			quality = "extended history"
			activity = nil
			for h := 0; h < 24; h++ {
				if hours[h] {
					activity = append(activity, core.DailyActivityWindow{Start: time.Duration(h) * time.Hour, End: time.Duration(h+1) * time.Hour})
				}
			}
		}
		b := core.BaselineSnapshot{DeviceID: id, LearnedFrom: start, LearnedUntil: end, BuiltAt: now.UTC(), MeasurementWindow: duration, NormalVolume: core.ByteRange{Min: 0, Max: p95}, NormalConnections: core.ConnectionRange{Min: 0, Max: int(percentile(activeConnections, .95))}, NormalDestinations: keys(destinations), NormalProtocols: keys(protocols), NormalDomains: keys(domains), NormalActivity: activity, SampleWindows: len(volumes), Quality: quality, TimingReady: timingReady, MedianBytes: median, P95Bytes: p95, MADBytes: percentile(deviations, .5)}
		p.Snapshot = b
		p.Snapshot.ActiveWindows = activeWindows
		minActive := 5
		if session.Mode == "demo" {
			minActive = 3
		}
		p.Eligible = len(volumes) >= minWindows && activeWindows >= minActive && len(destinations) > 0
		if p.Eligible {
			p.Reason = "Ready for explicit review; observed behavior is not automatically trusted"
		} else {
			p.Reason = fmt.Sprintf("%d / %d complete covered windows; %d / %d windows with device activity", len(volumes), minWindows, activeWindows, minActive)
		}
		// Version identity excludes the changing candidate render time.
		versioned := p.Snapshot
		versioned.BuiltAt = time.Time{}
		raw, _ := json.Marshal(versioned)
		hash := sha256.Sum256(append([]byte(session.ID), raw...))
		p.Snapshot.Version = fmt.Sprintf("baseline-%x", hash[:12])
		profiles = append(profiles, p)
	}
	return profiles, nil
}

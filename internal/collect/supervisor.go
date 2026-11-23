package collect

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"project-sentinel/internal/cleanup"
	"project-sentinel/internal/health"
)

// HeartbeatEmitter receives capture coverage heartbeats.
// Both *learning.Service and HTTPHeartbeatEmitter implement this interface.
type HeartbeatEmitter interface {
	Heartbeat(ctx context.Context, runID string, now time.Time) error
}

// MonitoredCollector exposes collector telemetry and running state to the supervisor.
// StreamingPacketCollector and NetFlowListener implement this interface.
type MonitoredCollector interface {
	CollectionDiagnostics() health.CollectionDiagnostics
}

// RebindableCollector is an optional interface implemented by collectors capable of
// reconnecting or rebinding their underlying capture socket or interface.
type RebindableCollector interface {
	MonitoredCollector
	Rebind(ctx context.Context) error
}

// SupervisorStatus describes the operational state of the capture supervisor.
type SupervisorStatus struct {
	Running           bool      `json:"running"`
	Paused            bool      `json:"paused"`
	Healthy           bool      `json:"healthy"`
	CollectorHealthy  bool      `json:"collectorHealthy"`
	RunID             string    `json:"runId"`
	Interval          string    `json:"interval"`
	HeartbeatsEmitted uint64    `json:"heartbeatsEmitted"`
	HeartbeatErrors   uint64    `json:"heartbeatErrors"`
	Pauses            uint64    `json:"pauses"`
	Resumptions       uint64    `json:"resumptions"`
	RebindAttempts    uint64    `json:"rebindAttempts,omitempty"`
	RebindSuccesses   uint64    `json:"rebindSuccesses,omitempty"`
	Rebinding         bool      `json:"rebinding,omitempty"`
	LastHeartbeatAt   time.Time `json:"lastHeartbeatAt,omitempty"`
	LastError         string    `json:"lastError,omitempty"`
}

// SupervisorOption configures a capture Supervisor.
type SupervisorOption func(*Supervisor)

// WithSupervisorCollector specifies the collector to monitor.
func WithSupervisorCollector(c MonitoredCollector) SupervisorOption {
	return func(s *Supervisor) {
		s.collector = c
	}
}

// WithSupervisorEmitter specifies the heartbeat destination (in-process or HTTP).
func WithSupervisorEmitter(e HeartbeatEmitter) SupervisorOption {
	return func(s *Supervisor) {
		s.emitter = e
	}
}

// WithSupervisorInterval sets the cadence for emitting coverage heartbeats.
func WithSupervisorInterval(d time.Duration) SupervisorOption {
	return func(s *Supervisor) {
		if d > 0 {
			s.interval = d
		}
	}
}

// WithSupervisorRunID overrides the run identifier for coverage tracking.
func WithSupervisorRunID(id string) SupervisorOption {
	return func(s *Supervisor) {
		if id != "" {
			s.runID = id
		}
	}
}

// WithSupervisorHealthCheck attaches a custom health check predicate.
func WithSupervisorHealthCheck(fn func() bool) SupervisorOption {
	return func(s *Supervisor) {
		s.healthCheck = fn
	}
}

// WithSupervisorClock overrides the time source (useful for deterministic tests).
func WithSupervisorClock(fn func() time.Time) SupervisorOption {
	return func(s *Supervisor) {
		if fn != nil {
			s.nowFn = fn
		}
	}
}

// WithSupervisorRebind attaches a custom rebind callback for interface reconnection.
func WithSupervisorRebind(fn func(ctx context.Context) error) SupervisorOption {
	return func(s *Supervisor) {
		s.rebindFn = fn
	}
}

// WithSupervisorBackoff sets the bounded retry backoff range for interface reconnection.
func WithSupervisorBackoff(initial, max time.Duration) SupervisorOption {
	return func(s *Supervisor) {
		if initial > 0 {
			s.initialBackoff = initial
		}
		if max >= initial {
			s.maxBackoff = max
		}
	}
}

// WithSupervisorLogger sets a custom logging function for supervisor status messages.
func WithSupervisorLogger(fn func(format string, args ...any)) SupervisorOption {
	return func(s *Supervisor) {
		s.logFn = fn
	}
}

// Supervisor monitors streaming capture processes (PCAP tail or NetFlow listeners)
// on headless Linux edge appliances and synthesizes coverage heartbeats for live
// baseline learning and continuous drift analysis.
type Supervisor struct {
	collector      MonitoredCollector
	emitter        HeartbeatEmitter
	interval       time.Duration
	runID          string
	healthCheck    func() bool
	nowFn          func() time.Time
	rebindFn       func(ctx context.Context) error
	initialBackoff time.Duration
	maxBackoff     time.Duration
	logFn          func(format string, args ...any)

	mu            sync.Mutex
	emitMu        sync.Mutex
	running       bool
	paused        bool
	ctx           context.Context
	cancel        context.CancelFunc
	done          chan struct{}
	lastHeartbeat time.Time
	lastError     error
	lastRebindLog time.Time

	heartbeatsEmitted atomic.Uint64
	heartbeatErrors   atomic.Uint64
	pauses            atomic.Uint64
	resumptions       atomic.Uint64
	rebindAttempts    atomic.Uint64
	rebindSuccesses   atomic.Uint64
	rebinding         atomic.Bool
}

// NewSupervisor instantiates a capture supervisor.
func NewSupervisor(opts ...SupervisorOption) (*Supervisor, error) {
	s := &Supervisor{
		interval:       2 * time.Second,
		initialBackoff: 100 * time.Millisecond,
		maxBackoff:     5 * time.Second,
		logFn: func(format string, args ...any) {
			log.Printf(format, args...)
		},
		nowFn: func() time.Time {
			return time.Now().UTC()
		},
	}
	for _, opt := range opts {
		opt(s)
	}
	if s.collector == nil {
		return nil, errors.New("supervisor requires a monitored collector")
	}
	if s.emitter == nil {
		return nil, errors.New("supervisor requires a heartbeat emitter")
	}
	if s.runID == "" {
		randomBytes := make([]byte, 8)
		_, _ = rand.Read(randomBytes)
		s.runID = fmt.Sprintf("edge-%d-%s", time.Now().Unix(), hex.EncodeToString(randomBytes))
	}
	return s, nil
}

// Start begins the supervision loop in the background.
func (s *Supervisor) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil
	}
	s.ctx, s.cancel = context.WithCancel(ctx)
	s.running = true
	s.done = make(chan struct{})
	s.mu.Unlock()

	go s.loop(s.ctx)
	return nil
}

// loop runs the periodic heartbeat and health supervision routine.
func (s *Supervisor) loop(ctx context.Context) {
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
		close(s.done)
	}()

	// Emit initial heartbeat immediately if healthy
	if s.isPipelineHealthy() {
		_ = s.emit(ctx)
	}

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	currentBackoff := s.initialBackoff
	if currentBackoff <= 0 {
		currentBackoff = 100 * time.Millisecond
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if s.isPipelineHealthy() {
				if s.rebinding.Swap(false) {
					currentBackoff = s.initialBackoff
				}
				_ = s.emit(ctx)
				continue
			}

			// If unhealthy and not paused, attempt auto-rebind if supported
			if !s.IsPaused() && s.canRebind() {
				s.rebinding.Store(true)
				attempt := s.rebindAttempts.Add(1)

				// Throttled logging (at most once every 3 seconds)
				now := s.nowFn()
				s.mu.Lock()
				shouldLog := s.lastRebindLog.IsZero() || now.Sub(s.lastRebindLog) >= 3*time.Second
				if shouldLog {
					s.lastRebindLog = now
				}
				logFn := s.logFn
				s.mu.Unlock()

				if shouldLog && logFn != nil {
					logFn("Capture supervisor: monitored interface disconnected or socket closed; retrying with backoff (attempt %d, backoff %v)", attempt, currentBackoff)
				}

				// Bounded retry backoff wait before rebind attempt
				select {
				case <-ctx.Done():
					return
				case <-time.After(currentBackoff):
				}

				rebindErr := s.attemptRebind(ctx)
				if rebindErr == nil {
					s.rebindSuccesses.Add(1)
					s.rebinding.Store(false)
					currentBackoff = s.initialBackoff
					if logFn != nil {
						logFn("Capture supervisor: interface reconnected and capture rebound successfully (attempts=%d)", attempt)
					}
					if s.isPipelineHealthy() {
						_ = s.emit(ctx)
					}
				} else {
					// Exponential backoff capped at maxBackoff
					currentBackoff = currentBackoff * 2
					if currentBackoff > s.maxBackoff {
						currentBackoff = s.maxBackoff
					}
				}
			}
		}
	}
}

func (s *Supervisor) canRebind() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rebindFn != nil {
		return true
	}
	if _, ok := s.collector.(RebindableCollector); ok {
		return true
	}
	return false
}

func (s *Supervisor) attemptRebind(ctx context.Context) error {
	s.mu.Lock()
	fn := s.rebindFn
	collector := s.collector
	s.mu.Unlock()

	if fn != nil {
		return fn(ctx)
	}
	if rc, ok := collector.(RebindableCollector); ok {
		return rc.Rebind(ctx)
	}
	return errors.New("no rebind handler available")
}

// isPipelineHealthy determines whether the underlying capture pipeline is operational.
func (s *Supervisor) isPipelineHealthy() bool {
	s.mu.Lock()
	paused := s.paused
	healthFn := s.healthCheck
	collector := s.collector
	s.mu.Unlock()

	if paused {
		return false
	}
	if healthFn != nil && !healthFn() {
		return false
	}
	if collector != nil {
		diag := collector.CollectionDiagnostics()
		if !diag.Running {
			return false
		}
	}
	return true
}

// emit dispatches a coverage heartbeat to the configured emitter.
func (s *Supervisor) emit(ctx context.Context) error {
	s.emitMu.Lock()
	defer s.emitMu.Unlock()

	// Double-check pipeline health under emitMu to prevent racing with Pause()
	if !s.isPipelineHealthy() {
		return errors.New("pipeline is unhealthy or paused")
	}

	s.mu.Lock()
	emitter := s.emitter
	runID := s.runID
	nowFn := s.nowFn
	s.mu.Unlock()

	if emitter == nil {
		return nil
	}

	now := nowFn().UTC()
	s.mu.Lock()
	if !s.lastHeartbeat.IsZero() && !now.After(s.lastHeartbeat) {
		now = s.lastHeartbeat.Add(time.Millisecond)
	}
	s.mu.Unlock()

	hbCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	err := emitter.Heartbeat(hbCtx, runID, now)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.heartbeatErrors.Add(1)
		s.lastError = err
		return err
	}
	s.heartbeatsEmitted.Add(1)
	s.lastHeartbeat = now
	s.lastError = nil
	return nil
}

// EmitOnce executes a single synchronous heartbeat attempt.
func (s *Supervisor) EmitOnce(ctx context.Context) error {
	if !s.isPipelineHealthy() {
		return errors.New("pipeline is unhealthy or paused")
	}
	return s.emit(ctx)
}

// Pause temporarily suspends heartbeat emission, simulating or handling capture pipeline pauses.
// It acquires emitMu to guarantee any in-flight heartbeat emission finishes before Pause returns.
func (s *Supervisor) Pause() {
	s.emitMu.Lock()
	defer s.emitMu.Unlock()

	s.mu.Lock()
	if !s.paused {
		s.paused = true
		s.pauses.Add(1)
	}
	s.mu.Unlock()
}

// Resume recovers from a pipeline pause and immediately attempts a heartbeat if healthy.
func (s *Supervisor) Resume() {
	s.mu.Lock()
	wasPaused := s.paused
	s.paused = false
	if wasPaused {
		s.resumptions.Add(1)
	}
	ctx := s.ctx
	s.mu.Unlock()

	if wasPaused && s.isPipelineHealthy() && ctx != nil {
		_ = s.emit(ctx)
	}
}

// IsPaused reports whether supervision is currently paused.
func (s *Supervisor) IsPaused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused
}

// IsHealthy reports whether the supervisor and collector are currently healthy.
func (s *Supervisor) IsHealthy() bool {
	return s.isPipelineHealthy()
}

// HeartbeatsEmitted returns the total number of successfully emitted heartbeats.
func (s *Supervisor) HeartbeatsEmitted() uint64 {
	return s.heartbeatsEmitted.Load()
}

// HeartbeatErrors returns the count of failed heartbeat attempts.
func (s *Supervisor) HeartbeatErrors() uint64 {
	return s.heartbeatErrors.Load()
}

// Pauses returns the count of pause events experienced by the supervisor.
func (s *Supervisor) Pauses() uint64 {
	return s.pauses.Load()
}

// Resumptions returns the count of resume events experienced by the supervisor.
func (s *Supervisor) Resumptions() uint64 {
	return s.resumptions.Load()
}

// RebindAttempts returns the number of rebind retry cycles attempted.
func (s *Supervisor) RebindAttempts() uint64 {
	return s.rebindAttempts.Load()
}

// RebindSuccesses returns the number of successful rebind operations.
func (s *Supervisor) RebindSuccesses() uint64 {
	return s.rebindSuccesses.Load()
}

// IsRebinding reports whether the supervisor is actively waiting to rebind after an interface drop.
func (s *Supervisor) IsRebinding() bool {
	return s.rebinding.Load()
}

// RunID returns the active capture run identifier.
func (s *Supervisor) RunID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runID
}

// Status returns a snapshot of the supervisor's operational state.
func (s *Supervisor) Status() SupervisorStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	var errStr string
	if s.lastError != nil {
		errStr = s.lastError.Error()
	}
	collectorHealthy := true
	if s.collector != nil {
		diag := s.collector.CollectionDiagnostics()
		collectorHealthy = diag.Running
	}
	if s.healthCheck != nil && !s.healthCheck() {
		collectorHealthy = false
	}

	healthy := s.running && !s.paused && collectorHealthy
	return SupervisorStatus{
		Running:           s.running,
		Paused:            s.paused,
		Healthy:           healthy,
		CollectorHealthy:  collectorHealthy,
		RunID:             s.runID,
		Interval:          s.interval.String(),
		HeartbeatsEmitted: s.heartbeatsEmitted.Load(),
		HeartbeatErrors:   s.heartbeatErrors.Load(),
		Pauses:            s.pauses.Load(),
		Resumptions:       s.resumptions.Load(),
		RebindAttempts:    s.rebindAttempts.Load(),
		RebindSuccesses:   s.rebindSuccesses.Load(),
		Rebinding:         s.rebinding.Load(),
		LastHeartbeatAt:   s.lastHeartbeat,
		LastError:         errStr,
	}
}

// Close gracefully terminates the supervision loop.
func (s *Supervisor) Close() error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return nil
	}
	cancel := s.cancel
	done := s.done
	s.running = false
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
	return nil
}

// Stop is an alias for Close.
func (s *Supervisor) Stop() error {
	return s.Close()
}

// HTTPHeartbeatEmitter transmits capture coverage heartbeats over HTTP to
// POST /api/live/learning/heartbeat, including the required X-Sentinel-Capture token.
type HTTPHeartbeatEmitter struct {
	endpoint     string
	captureToken string
	apiToken     string
	client       *http.Client
}

// NewHTTPHeartbeatEmitter creates an HTTP emitter for remote or containerized edge setups.
func NewHTTPHeartbeatEmitter(endpoint, captureToken, apiToken string, client *http.Client) *HTTPHeartbeatEmitter {
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Second}
	}
	return &HTTPHeartbeatEmitter{
		endpoint:     endpoint,
		captureToken: captureToken,
		apiToken:     apiToken,
		client:       client,
	}
}

// Heartbeat sends a JSON heartbeat payload to the Sentinel backend over HTTP.
func (h *HTTPHeartbeatEmitter) Heartbeat(ctx context.Context, runID string, now time.Time) error {
	body, err := json.Marshal(map[string]string{
		"runId": runID,
	})
	if err != nil {
		return fmt.Errorf("marshal heartbeat payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create heartbeat request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if h.captureToken != "" {
		req.Header.Set("X-Sentinel-Capture", h.captureToken)
	}
	if h.apiToken != "" {
		req.Header.Set("Authorization", "Bearer "+h.apiToken)
	}

	resp, err := h.client.Do(req)
	if err != nil {
		return fmt.Errorf("send capture heartbeat to %s: %w", h.endpoint, err)
	}
	defer cleanup.Close(resp.Body)
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("capture heartbeat rejected with status %d", resp.StatusCode)
	}
	return nil
}

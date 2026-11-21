package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"project-sentinel/internal/alert"
	"project-sentinel/internal/baseline"
	"project-sentinel/internal/collect"
	"project-sentinel/internal/config"
	"project-sentinel/internal/core"
	"project-sentinel/internal/detect"
	"project-sentinel/internal/discovery"
	"project-sentinel/internal/health"
	"project-sentinel/internal/ingest"
	"project-sentinel/internal/learning"
	"project-sentinel/internal/store"
)

// ErrNoCollector is returned when ingestion is requested without a configured collector.
var ErrNoCollector = errors.New("no collector configured")

// ErrNoDetector is returned when detection is requested without a configured detector.
var ErrNoDetector = errors.New("no detector configured")

// App coordinates health checks, metadata ingestion, storage, baseline models,
// and change detection through core interfaces.
type App struct {
	analysisClock     func() time.Time
	startedAt         time.Time
	cycleMu           sync.Mutex
	dataMu            sync.RWMutex
	pendingLive       map[detectionWindow]bool
	liveLearning      *learning.Service
	config            config.Config
	health            health.Checker
	collector         collect.Collector
	observationStore  core.ObservationStore
	baselineStore     core.BaselineStore
	changeStore       core.ChangeStore
	detector          *detect.Detector
	ingestService     *ingest.Service
	alertDispatcher   *alert.Dispatcher
	ownedStores       []io.Closer
	supervisor        *collect.Supervisor
	streamingPersists bool
}

// Option configures an App instance.
type Option func(*App)

// WithCollector sets the observation collector.
func WithCollector(c collect.Collector) Option {
	return func(a *App) {
		a.collector = c
	}
}

// WithObservationStore sets the observation store.
func WithObservationStore(s core.ObservationStore) Option {
	return func(a *App) {
		a.observationStore = s
	}
}

// WithBaselineStore sets the baseline store.
func WithBaselineStore(s core.BaselineStore) Option {
	return func(a *App) {
		a.baselineStore = s
	}
}

// WithChangeStore sets the behavioral change store.
func WithChangeStore(s core.ChangeStore) Option {
	return func(a *App) {
		a.changeStore = s
		if a.alertDispatcher != nil {
			a.alertDispatcher.SetStore(s)
		}
	}
}

// WithDetector sets the change detector.
func WithDetector(d *detect.Detector) Option {
	return func(a *App) {
		a.detector = d
	}
}

// WithHealthChecker sets the health checker.
func WithHealthChecker(h health.Checker) Option {
	return func(a *App) {
		a.health = h
	}
}

// WithAlertDispatcher overrides the operational alert dispatcher.
func WithAlertDispatcher(d *alert.Dispatcher) Option {
	return func(a *App) {
		a.alertDispatcher = d
		if a.alertDispatcher != nil && a.changeStore != nil {
			a.alertDispatcher.SetStore(a.changeStore)
		}
	}
}

// WithAnalysisClock supplies an explicit replay clock; production uses wall time.
func WithAnalysisClock(clock func() time.Time) Option {
	return func(a *App) { a.analysisClock = clock }
}

// WithAlertSink adds a notification sink to the operational dispatcher.
func WithAlertSink(s alert.Sink) Option {
	return func(a *App) {
		if a.alertDispatcher != nil && s != nil {
			a.alertDispatcher.AddSink(s)
		}
	}
}

// WithSupervisor sets the capture supervisor.
func WithSupervisor(s *collect.Supervisor) Option {
	return func(a *App) {
		a.supervisor = s
	}
}

// New wires the application with default in-memory stores and configuration,
// optionally customized with Option functions. A configured database must open
// successfully; initialization errors never fall back to memory. Call Close
// when finished to release database connections opened by New.
func New(cfg config.Config, opts ...Option) (*App, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate configuration: %w", err)
	}

	obsStore := store.NewObservationMemoryStore()
	baseStore := store.NewBaselineMemoryStore()
	chStore := store.NewChangeMemoryStore()
	detector, _ := detect.New(baseStore, detect.DefaultConfig())

	minRisk := core.RiskMedium
	if strings.TrimSpace(cfg.AlertMinRisk) != "" {
		minRisk = core.RiskLevel(strings.ToLower(strings.TrimSpace(cfg.AlertMinRisk)))
	}
	timeout := cfg.AlertTimeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	cooldown := cfg.AlertCooldown
	if cooldown <= 0 {
		cooldown = 1 * time.Hour
	}

	var sinks []alert.Sink
	if strings.TrimSpace(cfg.AlertWebhookURL) != "" {
		sinks = append(sinks, alert.NewWebhookSink(
			cfg.AlertWebhookURL,
			alert.WithWebhookTimeout(timeout),
		))
	}
	sinks = append(sinks, alert.NewLogSink(os.Stdout))

	dispatcher := alert.NewDispatcher(
		alert.WithMinRisk(minRisk),
		alert.WithTimeout(timeout),
		alert.WithCooldown(cooldown),
		alert.WithSinks(sinks...),
		alert.WithStore(chStore),
	)

	a := &App{
		startedAt:        time.Now().UTC(),
		config:           cfg,
		health:           health.NewChecker(cfg),
		observationStore: obsStore,
		baselineStore:    baseStore,
		changeStore:      chStore,
		detector:         detector,
		alertDispatcher:  dispatcher,
	}

	// If database path is configured, open SQLite stores
	if strings.TrimSpace(cfg.DatabasePath) != "" {
		sObs, err := store.OpenSQLiteObservationStore(context.Background(), cfg.DatabasePath)
		if err != nil {
			return nil, fmt.Errorf("initialize configured observation database %q: %w", cfg.DatabasePath, err)
		}
		a.ownedStores = append(a.ownedStores, sObs)
		sBase, err := store.OpenSQLiteBaselineStore(context.Background(), cfg.DatabasePath)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("initialize configured baseline database %q: %w", cfg.DatabasePath, err), a.Close())
		}
		a.ownedStores = append(a.ownedStores, sBase)
		sChange, err := store.OpenSQLiteChangeStore(context.Background(), cfg.DatabasePath)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("initialize configured change database %q: %w", cfg.DatabasePath, err), a.Close())
		}
		a.ownedStores = append(a.ownedStores, sChange)
		a.observationStore = sObs
		a.baselineStore = sBase
		a.changeStore = sChange
		a.detector, _ = detect.New(sBase, detect.DefaultConfig())
		if a.alertDispatcher != nil {
			a.alertDispatcher.SetStore(sChange)
		}
	}

	// Wire configured collector source
	if err := wireCollector(a, cfg); err != nil {
		return nil, errors.Join(fmt.Errorf("wire collector: %w", err), a.Close())
	}

	for _, opt := range opts {
		opt(a)
	}

	if a.alertDispatcher != nil && a.changeStore != nil {
		a.alertDispatcher.SetStore(a.changeStore)
	}

	// Update derived services if components changed
	if a.detector == nil && a.baselineStore != nil {
		a.detector, _ = detect.New(a.baselineStore, detect.DefaultConfig())
	}
	if a.collector != nil && a.observationStore != nil {
		a.ingestService, _ = ingest.New(a.collector, a.observationStore)
	}
	if (cfg.DemoMode || cfg.PCAPStream || cfg.CollectorSource == config.SourceNetFlow || strings.TrimSpace(cfg.NetFlowListenAddr) != "") && (cfg.DemoMode || cfg.CaptureToken != "") {
		live, err := learning.New(context.Background(), cfg.DatabasePath, a.observationStore, a.baselineStore)
		if err != nil {
			return nil, errors.Join(err, a.Close())
		}
		a.liveLearning = live
		if !cfg.DemoMode {
			live.SetLANScope(discovery.CaptureNetworks())
		}
		a.ownedStores = append(a.ownedStores, live)
		if collector, ok := a.collector.(*collect.StreamingPacketCollector); ok {
			collector.ResetAfter(live.ResetAfter())
			collector.EnableLiveMetadata(func(p collect.PacketContext) {
				live.ObservedSource(p.SourceIP, p.At)
				for _, host := range p.Hostnames {
					live.Hostname(host.IP, host.Name, host.Source, p.At)
				}
				for _, identity := range p.Identities {
					live.Identity(identity.IP, identity.MAC, p.At)
				}
				for _, b := range p.DNS {
					live.DNS(learning.DNSBinding{ClientIP: b.ClientIP, Address: b.Address, Name: b.Name, Seen: p.At, Expires: p.At.Add(b.TTL)})
				}
			})
		}
	}

	if cfg.CaptureSupervisor && a.liveLearning != nil && a.collector != nil && a.supervisor == nil {
		if mon, ok := a.collector.(collect.MonitoredCollector); ok {
			runID := fmt.Sprintf("edge-%d", time.Now().UnixNano())
			sup, err := collect.NewSupervisor(
				collect.WithSupervisorCollector(mon),
				collect.WithSupervisorEmitter(a.liveLearning),
				collect.WithSupervisorRunID(runID),
				collect.WithSupervisorInterval(2*time.Second),
			)
			if err == nil {
				a.supervisor = sup
				a.ownedStores = append(a.ownedStores, sup)
				_ = sup.Start(context.Background())
			}
		}
	}

	return a, nil
}

// Close releases only stores opened by New, including those replaced by options.
// Injected stores remain owned by the caller. Call after operations have stopped.
func (a *App) Close() error {
	var result error
	for i := len(a.ownedStores) - 1; i >= 0; i-- {
		result = errors.Join(result, a.ownedStores[i].Close())
	}
	a.ownedStores = nil
	return result
}

func wireCollector(a *App, cfg config.Config) error {
	source := strings.ToLower(strings.TrimSpace(cfg.CollectorSource))
	if source == "" {
		if strings.TrimSpace(cfg.FixtureScenario) != "" {
			source = config.SourceFixture
		} else if strings.TrimSpace(cfg.PCAPPath) != "" {
			source = config.SourcePCAP
		} else if strings.TrimSpace(cfg.FlowPath) != "" {
			source = config.SourceFlow
		} else if strings.TrimSpace(cfg.NetFlowListenAddr) != "" {
			source = config.SourceNetFlow
		}
	}

	switch source {
	case "", config.SourceNone:
		return nil

	case config.SourceFixture:
		return wireFixtureScenario(a, cfg.FixtureScenario)

	case config.SourcePCAP:
		pcapPath := strings.TrimSpace(cfg.PCAPPath)
		if pcapPath == "" {
			return errors.New("pcap collector source requires SENTINEL_PCAP_PATH")
		}
		info, err := os.Stat(pcapPath)
		if err != nil {
			return fmt.Errorf("open pcap file %q: %w", pcapPath, err)
		}
		if info.IsDir() {
			return fmt.Errorf("pcap path %q is a directory, expected a file", pcapPath)
		}
		if cfg.PCAPStream {
			mapper := collect.NewDeviceMapper()
			if cfg.CaptureToken != "" {
				mapper = collect.NewLANDeviceMapper(discovery.CaptureNetworks())
			}
			streamCollector, err := collect.NewStreamingPacketCollector(
				collect.WithStreamingDeviceMapper(mapper),
				collect.WithStreamingPacketFile(pcapPath),
				collect.WithStreamingTail(info.Mode().IsRegular()),
				collect.WithStreamingInterval(cfg.StreamFlushInterval),
				collect.WithStreamingFlush(func(fCtx context.Context, obs []core.Observation) error {
					return a.persistStream(fCtx, obs)
				}),
			)
			if err != nil {
				return fmt.Errorf("create streaming packet collector: %w", err)
			}
			a.collector = streamCollector
			a.streamingPersists = true
			a.ownedStores = append(a.ownedStores, streamCollector)
			return nil
		}
		a.collector = collect.NewPacketCollector(func(ctx context.Context) (io.Reader, error) {
			return os.Open(pcapPath)
		})
		return nil

	case config.SourceFlow:
		if strings.TrimSpace(cfg.NetFlowListenAddr) != "" {
			return wireNetFlowListener(a, cfg)
		}
		flowPath := strings.TrimSpace(cfg.FlowPath)
		if flowPath == "" {
			return errors.New("flow collector source requires SENTINEL_FLOW_PATH or SENTINEL_NETFLOW_LISTEN_ADDR")
		}
		info, err := os.Stat(flowPath)
		if err != nil {
			return fmt.Errorf("open flow log file %q: %w", flowPath, err)
		}
		if info.IsDir() {
			return fmt.Errorf("flow log path %q is a directory, expected a file", flowPath)
		}
		format, err := parseFlowFormat(cfg.FlowFormat)
		if err != nil {
			return err
		}
		a.collector = collect.NewFlowLogCollector(func(ctx context.Context) (io.Reader, error) {
			return os.Open(flowPath)
		}, collect.WithFlowFormat(format))
		return nil

	case config.SourceNetFlow:
		return wireNetFlowListener(a, cfg)

	default:
		return fmt.Errorf("unsupported collector source %q", cfg.CollectorSource)
	}
}

func wireNetFlowListener(a *App, cfg config.Config) error {
	addr := strings.TrimSpace(cfg.NetFlowListenAddr)
	if addr == "" {
		return errors.New("netflow collector source requires SENTINEL_NETFLOW_LISTEN_ADDR")
	}
	listener, err := collect.NewNetFlowListener(addr,
		collect.WithNetFlowExporter(cfg.NetFlowExporterIP),
		collect.WithNetFlowNotifications(),
		collect.WithNetFlowInterval(cfg.StreamFlushInterval),
		collect.WithNetFlowFlush(func(fCtx context.Context, obs []core.Observation) error {
			return a.persistStream(fCtx, obs)
		}),
	)
	if err != nil {
		return fmt.Errorf("create netflow listener on %q: %w", addr, err)
	}
	a.collector = listener
	a.streamingPersists = true
	a.ownedStores = append(a.ownedStores, listener)
	return nil
}

func parseFlowFormat(formatStr string) (collect.FlowLogFormat, error) {
	switch strings.ToLower(strings.TrimSpace(formatStr)) {
	case "", "auto":
		return collect.FormatAuto, nil
	case "json":
		return collect.FormatJSON, nil
	case "csv":
		return collect.FormatCSV, nil
	case "netflow5", "netflow-v5", "netflow_v5", "netflow":
		return collect.FormatNetFlowV5, nil
	default:
		return "", fmt.Errorf("unsupported flow log format %q", formatStr)
	}
}

func wireFixtureScenario(a *App, scenarioName string) error {
	scenarioName = strings.TrimSpace(scenarioName)
	if scenarioName == "" {
		return errors.New("fixture collector source requires SENTINEL_FIXTURE_SCENARIO")
	}

	normal := collect.NormalEvaluationScenario()
	baseTime := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	// Seed normal baseline snapshots
	features, err := baseline.ExtractFeatures(normal.Observations, baseTime, baseTime.Add(time.Hour))
	if err == nil {
		if snapshots, err := baseline.Build(features, baseTime.Add(time.Hour)); err == nil {
			for _, snap := range snapshots {
				_ = a.baselineStore.Save(context.Background(), snap)
			}
		}
	}

	if scenarioName == "normal" || scenarioName == "normal-network" {
		a.collector = collect.NewFixtureCollector(normal.Observations)
		return nil
	}

	for _, scenario := range collect.ChangedEvaluationScenarios() {
		if scenario.Name == scenarioName {
			// Offset observations by 24h as in evaluation replays
			obs := append([]core.Observation(nil), scenario.Observations...)
			for i := range obs {
				obs[i].ObservedAt = obs[i].ObservedAt.Add(24 * time.Hour)
			}
			a.collector = collect.NewFixtureCollector(obs)
			return nil
		}
	}

	return fmt.Errorf("unknown fixture scenario %q", scenarioName)
}

// Health returns readiness from the application's configured checker.
func (a *App) Health(ctx context.Context) health.Report {
	return a.health.Check(ctx)
}

// Config returns the application's runtime configuration.
func (a *App) Config() config.Config {
	return a.config
}

// ObservationStore returns the configured observation store interface.
func (a *App) ObservationStore() core.ObservationStore {
	return a.observationStore
}

// BaselineStore returns the configured baseline store interface.
func (a *App) BaselineStore() core.BaselineStore {
	return a.baselineStore
}

// ChangeStore returns the behavioral change store.
func (a *App) ChangeStore() core.ChangeStore {
	return a.changeStore
}

// Collector returns the configured observation collector.
func (a *App) Collector() collect.Collector {
	return a.collector
}

// Learning returns the configured live learning service when available.
func (a *App) Learning() *learning.Service { return a.liveLearning }

// Supervisor returns the configured edge capture supervisor, if any.
func (a *App) Supervisor() *collect.Supervisor { return a.supervisor }

// Detector returns the configured change detector.
func (a *App) Detector() *detect.Detector {
	return a.detector
}

// AlertDispatcher returns the configured operational alert dispatcher.
func (a *App) AlertDispatcher() *alert.Dispatcher {
	return a.alertDispatcher
}

// DispatchAlerts dispatches operational alerts for the provided behavioral changes.
func (a *App) DispatchAlerts(ctx context.Context, changes []core.BehavioralChange) ([]alert.Alert, error) {
	if a.alertDispatcher == nil {
		return nil, nil
	}
	return a.alertDispatcher.Dispatch(ctx, changes)
}

// Changes returns all currently stored behavioral changes in deterministic order.
func (a *App) Changes() []core.BehavioralChange {
	if a.changeStore == nil {
		return nil
	}
	changes, _ := a.changeStore.List(context.Background())
	return changes
}

// Ingest runs one collection pass through the ingestion service, persists observations,
// and returns an independent copy of what was stored.
func (a *App) Ingest(ctx context.Context) ([]core.Observation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if a.streamingPersists {
		// Flush callbacks have already saved these batches. Collect only marks
		// affected windows for analysis; saving again can double-count traffic.
		items, err := a.collector.Collect(ctx)
		items = a.freshObservations(items)
		if a.liveLearning != nil {
			for i := range items {
				items[i].DeviceID = a.liveLearning.Canonical(items[i].DeviceID)
			}
		}
		return items, err
	}
	if a.ingestService == nil {
		if a.collector == nil {
			return nil, ErrNoCollector
		}
		var err error
		a.ingestService, err = ingest.New(a.collector, a.observationStore)
		if err != nil {
			return nil, err
		}
	}
	return a.ingestService.Ingest(ctx)
}

// DetectChanges evaluates observations against stored baselines for a measurement window,
// persists any detected behavioral changes, and returns them through core types.
func (a *App) DetectChanges(ctx context.Context, observations []core.Observation, start, end, now time.Time) ([]core.BehavioralChange, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if a.detector == nil {
		return nil, ErrNoDetector
	}
	var changes []core.BehavioralChange
	var err error
	if a.liveLearning != nil {
		changes, err = a.liveDetect(ctx, observations, start, end, now)
	} else {
		changes, err = a.detector.Detect(ctx, observations, start, end, now)
	}
	if err != nil {
		return nil, err
	}
	if a.changeStore != nil {
		for _, change := range changes {
			if err := a.changeStore.Save(ctx, change); err != nil {
				return nil, fmt.Errorf("store behavioral change: %w", err)
			}
		}
	}
	return changes, nil
}

// RunCycle collects fixture observations, updates observation storage, and reports
// detected changes through core types. If window start or end is zero, the window
// is inferred per device from its baseline duration (one hour without a baseline).
func (a *App) RunCycle(ctx context.Context, start, end, now time.Time) ([]core.BehavioralChange, error) {
	a.cycleMu.Lock()
	defer a.cycleMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	observations, err := a.Ingest(ctx)
	if a.liveLearning != nil && errors.Is(err, collect.ErrNoObservations) {
		err = nil
	}
	if err != nil {
		return nil, err
	}
	if len(observations) == 0 && a.liveLearning == nil {
		return nil, nil
	}
	if start.IsZero() || end.IsZero() {
		return a.detectWindows(ctx, observations, now)
	}
	if now.IsZero() {
		now = end
	}
	return a.DetectChanges(ctx, observations, start, end, now)
}

// StartScheduledAnalysis starts a background loop that runs one analysis cycle
// after each interval until ctx is canceled. The returned channel receives the
// terminal loop error, or nil for context cancellation.
func (a *App) StartScheduledAnalysis(ctx context.Context, interval time.Duration, output io.Writer) (<-chan error, error) {
	if err := a.validateSchedule(interval); err != nil {
		return nil, err
	}
	if starter, ok := a.collector.(collect.StreamStarter); ok {
		if err := starter.StartStreaming(ctx); err != nil {
			return nil, fmt.Errorf("start streaming collector: %w", err)
		}
	}
	done := make(chan error, 1)
	go func() {
		done <- a.RunScheduledAnalysis(ctx, interval, output)
	}()
	return done, nil
}

// RunScheduledAnalysis repeatedly runs collection, storage, and detection at a
// fixed interval. Empty collection windows are reported and skipped; other cycle
// failures stop the loop so deployment problems are visible.
func (a *App) RunScheduledAnalysis(ctx context.Context, interval time.Duration, output io.Writer) error {
	if err := a.validateSchedule(interval); err != nil {
		return err
	}
	if output == nil {
		output = io.Discard
	}
	if _, err := fmt.Fprintf(output, "scheduled analysis enabled every %s\n", interval); err != nil {
		return err
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}

		now := time.Time{}
		if a.analysisClock != nil {
			now = a.analysisClock()
		}
		changes, err := a.RunCycle(ctx, time.Time{}, time.Time{}, now)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil
			}
			if errors.Is(err, collect.ErrNoObservations) {
				if _, writeErr := fmt.Fprintln(output, "scheduled analysis skipped: no observations collected"); writeErr != nil {
					return writeErr
				}
				continue
			}
			return fmt.Errorf("scheduled analysis cycle failed: %w", err)
		}
		if _, err := fmt.Fprintf(output, "scheduled analysis detected %d behavioral change(s)\n", len(changes)); err != nil {
			return err
		}

		if a.alertDispatcher != nil && len(changes) > 0 {
			dispatched, dispatchErr := a.alertDispatcher.Dispatch(ctx, changes)
			if dispatchErr != nil {
				if errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
					return nil
				}
				if _, writeErr := fmt.Fprintf(output, "scheduled analysis alert dispatch warning: %v\n", dispatchErr); writeErr != nil {
					return writeErr
				}
			}
			if len(dispatched) > 0 {
				if _, writeErr := fmt.Fprintf(output, "scheduled analysis dispatched %d operational alert(s)\n", len(dispatched)); writeErr != nil {
					return writeErr
				}
			}
		}
	}
}

func (a *App) validateSchedule(interval time.Duration) error {
	if interval <= 0 {
		return errors.New("analysis interval must be positive")
	}
	if a.collector == nil {
		return ErrNoCollector
	}
	if a.detector == nil {
		return ErrNoDetector
	}
	return nil
}

// SeedNormalBaselines extracts and stores baseline snapshots from the normal evaluation scenario.
func (a *App) SeedNormalBaselines(ctx context.Context) ([]core.BaselineSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	normal := collect.NormalEvaluationScenario()
	baseTime := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	features, err := baseline.ExtractFeatures(normal.Observations, baseTime, baseTime.Add(time.Hour))
	if err != nil {
		return nil, fmt.Errorf("extract baseline features: %w", err)
	}
	snapshots, err := baseline.Build(features, baseTime.Add(time.Hour))
	if err != nil {
		return nil, fmt.Errorf("build baseline snapshots: %w", err)
	}
	for _, snap := range snapshots {
		if err := a.baselineStore.Save(ctx, snap); err != nil {
			return nil, fmt.Errorf("save baseline snapshot for %s: %w", snap.DeviceID, err)
		}
	}
	return snapshots, nil
}

// Run performs startup checks, writes the ready message, and if a collector is configured,
// runs fixture collection, updates storage, and reports detected changes.
func (a *App) Run(ctx context.Context, output io.Writer) error {
	report := a.health.Check(ctx)
	if !report.Ready {
		return fmt.Errorf("health check failed: %s", report.Message)
	}

	if _, err := fmt.Fprintf(output, "%s core ready in %s mode\n", a.config.ServiceName, a.config.Environment); err != nil {
		return err
	}

	if a.collector == nil {
		return nil
	}

	if starter, ok := a.collector.(collect.StreamStarter); ok {
		if err := starter.StartStreaming(ctx); err != nil {
			return fmt.Errorf("start streaming collector: %w", err)
		}
		if _, err := fmt.Fprintf(output, "streaming collector active\n"); err != nil {
			return err
		}
		return nil
	}

	observations, err := a.Ingest(ctx)
	if err != nil {
		if errors.Is(err, collect.ErrNoObservations) {
			_, err = fmt.Fprintln(output, "no observations collected")
			return err
		}
		return fmt.Errorf("collection failed: %w", err)
	}

	if _, err := fmt.Fprintf(output, "ingested %d observation(s)\n", len(observations)); err != nil {
		return err
	}

	if len(observations) == 0 || a.detector == nil {
		return nil
	}

	changes, err := a.detectWindows(ctx, observations, time.Time{})
	if err != nil {
		return fmt.Errorf("detection failed: %w", err)
	}

	if len(changes) == 0 {
		_, err = fmt.Fprintln(output, "no behavioral changes detected")
		return err
	}

	if _, err := fmt.Fprintf(output, "detected %d behavioral change(s):\n", len(changes)); err != nil {
		return err
	}
	for _, change := range changes {
		if _, err := fmt.Fprintf(output, "- [%s] %s: %s\n", change.Risk, change.DeviceID, change.Summary); err != nil {
			return err
		}
	}

	if a.alertDispatcher != nil && len(changes) > 0 {
		_, _ = a.alertDispatcher.Dispatch(ctx, changes)
	}

	return nil
}

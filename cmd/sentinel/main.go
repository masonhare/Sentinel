package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"project-sentinel/internal/app"
	"project-sentinel/internal/config"
	"project-sentinel/internal/demo"
	"project-sentinel/internal/discovery"
	"project-sentinel/internal/explain"
	"project-sentinel/internal/httpapi"
	"project-sentinel/internal/report"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "sentinel failed: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithCancel(signalCtx)
	defer cancel()

	flags := flag.NewFlagSet("sentinel", flag.ContinueOnError)
	demoSeed := flags.Bool("demo-seed", false, "serve a fresh isolated synthetic demo; no capture or external delivery")
	clinicSeed := flags.Bool("clinic-seed", false, "serve the pre-seeded clinic demo scenario; no capture or external delivery")
	scenario := flags.String("scenario", "", "scenario name when running demo seed: clinic or defense")
	if err := flags.Parse(os.Args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments")
	}
	cfg := config.LoadFromEnv()
	isClinic := *clinicSeed || (*demoSeed && *scenario == "clinic")
	if isClinic {
		path, err := demo.NewClinicPath()
		if err != nil {
			return err
		}
		if err := demo.SeedClinic(ctx, path, time.Now()); err != nil {
			return err
		}
		cfg = demo.SafeConfig(cfg, path)
		fmt.Fprintf(os.Stdout, "CLINIC DEMO SCENARIO: pre-seeded medical clinic scenario loaded. Database: %s\n", path)
		return runWithConfig(ctx, cancel, cfg, os.Stdout, false)
	}
	if *demoSeed {
		path, err := demo.NewPath()
		if err != nil {
			return err
		}
		cfg = demo.SafeConfig(cfg, path)
		fmt.Fprintf(os.Stdout, "LIVE SIMULATION: synthetic input and isolated local webhook receiver; no external delivery. Database: %s\n", path)
	}
	return runWithConfig(ctx, cancel, cfg, os.Stdout, *demoSeed)
}

func runWithConfig(ctx context.Context, cancel context.CancelFunc, cfg config.Config, output io.Writer, attachSimulation ...bool) (err error) {
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}

	server, err := httpapi.New(cfg.Port, cfg.Timeout, cfg.CORSOrigins)
	if err != nil {
		return err
	}
	if cfg.DemoMode {
		server.LoopbackOnly()
	}
	server.SetAuth(httpapi.AuthConfig{
		Enabled:     cfg.AuthEnabled,
		Token:       cfg.AuthToken,
		RequireRead: cfg.AuthRequireRead,
	})
	if cfg.StaticDir != "" {
		server.RegisterStatic(cfg.StaticDir)
	}
	if cfg.PCAPStream && cfg.CaptureToken != "" {
		server.SetLANScope(discovery.CaptureNetworks())
	}
	var options []app.Option
	var simulated *demo.Source
	shouldSimulate := cfg.DemoMode
	if len(attachSimulation) > 0 {
		shouldSimulate = attachSimulation[0]
	}
	if cfg.DemoMode {
		receiver, receiverErr := demo.NewReceiver()
		if receiverErr != nil {
			return fmt.Errorf("start isolated webhook receiver: %w", receiverErr)
		}
		defer receiver.Close()
		cfg.AlertWebhookURL = receiver.URL()
		cfg.DigestWebhookURL = receiver.URL()
		cfg.DigestInterval = time.Minute
		if shouldSimulate {
			simulated = &demo.Source{}
			options = append(options, app.WithCollector(simulated))
			cfg.AnalysisInterval = time.Second
		}
	}
	sentinel, err := app.New(cfg, options...)
	if err != nil {
		return err
	}
	// Close before main calls os.Exit, including when Run fails.
	defer func() { err = errors.Join(err, sentinel.Close()) }()
	if simulated != nil {
		simulated.Learning = sentinel.Learning()
		simulated.Baselines = sentinel.BaselineStore()
	}
	retentionCtx, stopRetention := context.WithCancel(ctx)
	retentionDone := make(chan struct{})
	go func() { defer close(retentionDone); sentinel.RunRetention(retentionCtx, output) }()
	defer func() { stopRetention(); <-retentionDone }()
	server.RegisterHealth(sentinel, cfg.Environment)
	server.RegisterDiagnostics(sentinel)
	explanationTimeout := cfg.LLMTimeout
	if explanationTimeout <= 0 {
		explanationTimeout = 2 * time.Second
	}
	// Reserve time for a local fallback before the outer HTTP request deadline.
	if explanationTimeout >= cfg.Timeout/2 {
		explanationTimeout = cfg.Timeout / 2
	}
	explainer, err := explain.New(explain.Config{APIKey: cfg.LLMAPIKey, Endpoint: cfg.LLMEndpoint, Model: cfg.LLMModel, Timeout: explanationTimeout})
	if err != nil {
		return err
	}
	server.RegisterExplanations(sentinel.ChangeStore(), sentinel.BaselineStore(), explainer)
	server.RegisterChanges(sentinel.ChangeStore())
	server.RegisterTriage(sentinel.ChangeStore())
	server.RegisterBaselines(sentinel.BaselineStore())
	server.RegisterObservations(sentinel.ObservationStore())
	server.RegisterDevices(sentinel.ObservationStore(), sentinel.ChangeStore(), sentinel.Learning())
	server.RegisterEvaluation()
	server.RegisterOverview(sentinel.ObservationStore(), sentinel.BaselineStore(), sentinel.ChangeStore())
	server.RegisterReports(sentinel.ObservationStore(), sentinel.BaselineStore(), sentinel.ChangeStore(), sentinel.Learning())
	digest, err := report.NewDigest(ctx, cfg.DatabasePath, cfg.DigestWebhookURL, cfg.DigestInterval, func(c context.Context, start, end, now time.Time) (report.Summary, error) {
		return report.Generate(c, sentinel.ObservationStore(), sentinel.BaselineStore(), sentinel.ChangeStore(), sentinel.Learning(), start, end, now)
	}, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("initialize digest schedule: %w", err)
	}
	server.RegisterDigest(digest)
	if digest != nil {
		digestCtx, stopDigest := context.WithCancel(ctx)
		digestDone := make(chan struct{})
		go func() { defer close(digestDone); digest.Run(digestCtx) }()
		defer func() { stopDigest(); <-digestDone; _ = digest.Close() }()
	}
	server.RegisterNetworkReset(sentinel.ResetNetwork, sentinel.Learning() != nil)
	server.RegisterRuntime(cfg)
	server.RegisterLearning(sentinel.Learning(), cfg.CaptureToken)
	server.RegisterAlerts(sentinel.AlertDispatcher())
	if err := sentinel.Run(ctx, output); err != nil {
		return err
	}
	if sentinel.Learning() != nil {
		discoveryCtx, stopDiscovery := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			if simulated != nil {
				discovery.RunWithInputs(discoveryCtx, sentinel.ObservationStore(), sentinel.Learning(), simulated.DiscoveryInputs())
			} else {
				discovery.Run(discoveryCtx, sentinel.ObservationStore(), sentinel.Learning())
			}
		}()
		driftDone := make(chan struct{})
		go func() { defer close(driftDone); sentinel.Learning().RunDrift(discoveryCtx) }()
		defer func() { stopDiscovery(); <-done; <-driftDone }()
	}
	var scheduled <-chan error
	if cfg.AnalysisInterval > 0 {
		scheduled, err = sentinel.StartScheduledAnalysis(ctx, cfg.AnalysisInterval, output)
		if err != nil {
			return err
		}
	}
	fmt.Fprintf(output, "starting HTTP server on port %d\n", cfg.Port)
	if scheduled == nil {
		return server.ListenAndServe(ctx)
	}
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.ListenAndServe(ctx) }()
	select {
	case err := <-serverDone:
		cancel()
		schedulerErr := <-scheduled
		return errors.Join(err, schedulerErr)
	case schedulerErr := <-scheduled:
		cancel()
		serverErr := <-serverDone
		return errors.Join(schedulerErr, serverErr)
	}
}

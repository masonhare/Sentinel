package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"project-sentinel/internal/cleanup"
	"syscall"
	"time"

	"project-sentinel/internal/app"
	"project-sentinel/internal/cli"
	"project-sentinel/internal/config"
	"project-sentinel/internal/demo"
	"project-sentinel/internal/discovery"
	"project-sentinel/internal/explain"
	"project-sentinel/internal/httpapi"
	"project-sentinel/internal/report"
)

func main() { os.Exit(cli.Finish(run(), os.Stdout, os.Stderr)) }

func run() error { return runCLI(os.Args[1:], os.Stdout, os.Stderr) }
func runCLI(args []string, stdout, stderr io.Writer) (err error) {
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithCancel(signalCtx)
	defer cancel()
	cfg := config.LoadFromEnv()
	flags := flag.NewFlagSet("sentinel", flag.ContinueOnError)
	flags.SetOutput(stderr)
	demoSeed := flags.Bool("demo-seed", false, "serve a fresh isolated synthetic demo; no capture or external delivery")
	clinicSeed := flags.Bool("clinic-seed", false, "serve the pre-seeded clinic demo scenario; no capture or external delivery")
	scenario := flags.String("scenario", "", "demo scenario: clinic or defense")
	flags.StringVar(&cfg.DatabasePath, "database", cfg.DatabasePath, "SQLite database path; blank uses memory")
	flags.IntVar(&cfg.Port, "port", cfg.Port, "HTTP listen port")
	flags.DurationVar(&cfg.AnalysisInterval, "analysis-interval", cfg.AnalysisInterval, "scheduled analysis interval")
	flags.StringVar(&cfg.CollectorSource, "collector", cfg.CollectorSource, "none, fixture, pcap, flow or netflow")
	flags.StringVar(&cfg.PCAPPath, "pcap", cfg.PCAPPath, "PCAP input file")
	flags.StringVar(&cfg.FlowPath, "flow", cfg.FlowPath, "flow-log input file")
	options := cli.Register(flags)
	if err = cli.Parse(flags, args, options, stdout); err != nil {
		return err
	}
	if *scenario != "" && *scenario != "clinic" && *scenario != "defense" {
		return cli.Invalid(errors.New("-scenario must be clinic or defense"))
	}
	terminal := cli.NewTerminal(stdout, stderr, options.JSON, options.Verbose)
	terminal.Header("Project Sentinel")
	terminal.Detail("Configuration: environment defaults, JSON config, explicit command flags")
	output := stdout
	if options.JSON {
		lines := cli.NewJSONLines(stdout)
		output = lines
		defer func() { err = errors.Join(err, lines.Flush()) }()
	}
	isClinic := *clinicSeed || (*demoSeed && *scenario == "clinic")
	if isClinic {
		path, e := demo.NewClinicPath()
		if e != nil {
			return e
		}
		if e = demo.SeedClinic(ctx, path, time.Now()); e != nil {
			return e
		}
		cfg = demo.SafeConfig(cfg, path)
		if _, writeErr := fmt.Fprintf(output, "CLINIC DEMO SCENARIO: pre-seeded medical clinic scenario loaded. Database: %s\n", path); writeErr != nil {
			return fmt.Errorf("write service output: %w", writeErr)
		}
		return runWithConfig(ctx, cancel, cfg, output, false)
	}
	if *demoSeed {
		path, e := demo.NewPath()
		if e != nil {
			return e
		}
		cfg = demo.SafeConfig(cfg, path)
		if _, writeErr := fmt.Fprintf(output, "LIVE SIMULATION: synthetic input and isolated local webhook receiver; no external delivery. Database: %s\n", path); writeErr != nil {
			return fmt.Errorf("write service output: %w", writeErr)
		}
	}
	for _, path := range []string{cfg.PCAPPath, cfg.FlowPath} {
		if path != "" {
			if err := cli.ExistingFile(path); err != nil {
				return err
			}
		}
	}

	return runWithConfig(ctx, cancel, cfg, output, *demoSeed)
}

func runWithConfig(ctx context.Context, cancel context.CancelFunc, cfg config.Config, output io.Writer, attachSimulation ...bool) (err error) {
	if err := cfg.Validate(); err != nil {
		return cli.Invalid(fmt.Errorf("invalid configuration: %w", err))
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
		defer cleanup.Close(receiver)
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
	if _, writeErr := fmt.Fprintf(output, "starting HTTP server on port %d\n", cfg.Port); writeErr != nil {
		cancel()
		return fmt.Errorf("write service output: %w", writeErr)
	}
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

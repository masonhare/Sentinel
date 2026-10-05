package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"project-sentinel/internal/app"
	"project-sentinel/internal/config"
	"project-sentinel/internal/httpapi"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "sentinel failed: %v\n", err)
		os.Exit(1)
	}
}

func run() (err error) {
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithCancel(signalCtx)
	defer cancel()
	cfg := config.LoadFromEnv()
	server, err := httpapi.New(cfg.Port, cfg.Timeout, cfg.CORSOrigins)
	if err != nil {
		return err
	}
	sentinel, err := app.New(cfg)
	if err != nil {
		return err
	}
	// Close before main calls os.Exit, including when Run fails.
	defer func() { err = errors.Join(err, sentinel.Close()) }()
	server.RegisterHealth(sentinel, cfg.Environment)
	server.RegisterChanges(sentinel.ChangeStore())
	server.RegisterTriage(sentinel.ChangeStore())
	server.RegisterBaselines(sentinel.BaselineStore())
	server.RegisterObservations(sentinel.ObservationStore())
	server.RegisterDevices(sentinel.ObservationStore(), sentinel.ChangeStore())
	server.RegisterEvaluation()
	server.RegisterOverview(sentinel.ObservationStore(), sentinel.BaselineStore(), sentinel.ChangeStore())
	server.RegisterRuntime(cfg)
	if err := sentinel.Run(ctx, os.Stdout); err != nil {
		return err
	}
	var scheduled <-chan error
	if cfg.AnalysisInterval > 0 {
		scheduled, err = sentinel.StartScheduledAnalysis(ctx, cfg.AnalysisInterval, os.Stdout)
		if err != nil {
			return err
		}
	}
	fmt.Fprintf(os.Stdout, "starting HTTP server on port %d\n", cfg.Port)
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

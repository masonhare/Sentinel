package app

import (
	"context"
	"fmt"
	"io"

	"project-sentinel/internal/config"
	"project-sentinel/internal/health"
)

type App struct {
	config config.Config
	health health.Checker
}

// New wires the application with the dependencies derived from its config.
func New(cfg config.Config) App {
	return App{
		config: cfg,
		health: health.NewChecker(cfg),
	}
}

// Run performs startup checks and writes the ready message for the process.
func (a App) Run(ctx context.Context, output io.Writer) error {
	report := a.health.Check(ctx)
	if !report.Ready {
		return fmt.Errorf("health check failed: %s", report.Message)
	}

	_, err := fmt.Fprintf(output, "%s core ready in %s mode\n", a.config.ServiceName, a.config.Environment)
	return err
}

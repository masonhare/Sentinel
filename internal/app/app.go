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

func New(cfg config.Config) App {
	return App{
		config: cfg,
		health: health.NewChecker(cfg),
	}
}

func (a App) Run(ctx context.Context, output io.Writer) error {
	report := a.health.Check(ctx)
	if !report.Ready {
		return fmt.Errorf("health check failed: %s", report.Message)
	}

	_, err := fmt.Fprintf(output, "%s core ready in %s mode\n", a.config.ServiceName, a.config.Environment)
	return err
}

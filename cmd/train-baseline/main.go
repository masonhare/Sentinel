package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"project-sentinel/internal/cleanup"
	"strings"
	"time"

	"project-sentinel/internal/baseline"
	"project-sentinel/internal/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "train-baseline failed:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("train-baseline", flag.ContinueOnError)
	fs.SetOutput(stderr)
	db := fs.String("db", os.Getenv("SENTINEL_DATABASE_PATH"), "existing SQLite database path (or SENTINEL_DATABASE_PATH)")
	start := fs.String("start", "", "inclusive RFC3339 training start (required)")
	end := fs.String("end", "", "exclusive RFC3339 training end (required)")
	device := fs.String("device", "", "exact device ID; omit to train all devices")
	duration := fs.Duration("measurement-window", time.Hour, "measurement interval; start/end must align to complete intervals")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	startTime, err := time.Parse(time.RFC3339, *start)
	if err != nil {
		return fmt.Errorf("-start must be an explicit RFC3339 timestamp: %w", err)
	}
	endTime, err := time.Parse(time.RFC3339, *end)
	if err != nil {
		return fmt.Errorf("-end must be an explicit RFC3339 timestamp: %w", err)
	}
	request := baseline.TrainingRequest{Start: startTime, End: endTime, DeviceID: *device, MeasurementWindow: *duration}
	if err := request.Validate(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(*db) == "" {
		return errors.New("-db or SENTINEL_DATABASE_PATH is required; a separate command cannot access a running service's in-memory observations")
	}
	info, err := os.Stat(*db)
	if err != nil {
		return fmt.Errorf("existing observation database: %w", err)
	}
	if info.IsDir() {
		return errors.New("database path must be a file")
	}
	observations, err := store.OpenSQLiteObservationStore(ctx, *db)
	if err != nil {
		return err
	}
	defer cleanup.Close(observations)
	snapshots, err := store.OpenSQLiteBaselineStore(ctx, *db)
	if err != nil {
		return err
	}
	defer cleanup.Close(snapshots)
	report, trainingErr := baseline.Train(ctx, observations, snapshots, request, time.Now().UTC())
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		return errors.Join(trainingErr, err)
	}
	return trainingErr
}

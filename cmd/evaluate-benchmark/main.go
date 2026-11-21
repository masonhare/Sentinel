// Command evaluate-benchmark executes an automated multi-day behavioral evaluation
// and comparative experiment suite, validating the core research question from Sentinel.pdf.
package main

import (
	"context"
	"fmt"
	"os"

	"errors"
	"flag"
	"io"
	"math"
	"os/signal"
	"project-sentinel/internal/cli"
	"project-sentinel/internal/evaluate"
	"time"
)

func main() { os.Exit(cli.Finish(run(os.Args[1:], os.Stdout, os.Stderr), os.Stdout, os.Stderr)) }
func run(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("evaluate-benchmark", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var (
		baselineDays   = flags.Int("baseline-days", 7, "number of days for Phase 1 baseline training")
		evalDays       = flags.Int("eval-days", 1, "number of days for Phase 2 controlled evaluation")
		drift          = flags.Bool("drift", true, "simulate natural day-to-day baseline drift")
		driftRatio     = flags.Float64("drift-ratio", 0.05, "maximum ratio for baseline drift variance (e.g. 0.05 for 5%)")
		seed           = flags.Int64("seed", 42, "pseudo-random seed for repeatable generation")
		bwThreshold    = flags.Int64("bandwidth-threshold", 50*1024*1024, "conventional monitoring bandwidth threshold in bytes")
		connThreshold  = flags.Int("connection-threshold", 100, "conventional monitoring connection threshold")
		jsonOutput     = flags.Bool("json", false, "output report as JSON to stdout")
		outputFilePath = flags.String("out", "", "optional path to save JSON report artifact")
	)
	options := cli.Register(flags)
	if err := cli.Parse(flags, args, options, stdout); err != nil {
		return err
	}
	if err := cli.NoDatabase(options, "evaluation uses repeatable in-memory simulation; save its report with -out"); err != nil {
		return err
	}
	if *baselineDays < 1 {
		return cli.Invalid(errors.New("baseline-days must be at least 1"))
	}
	if *evalDays < 1 {
		return cli.Invalid(errors.New("eval-days must be at least 1"))
	}
	if *baselineDays > 365 || *evalDays > 365 || math.IsNaN(*driftRatio) || math.IsInf(*driftRatio, 0) || *driftRatio < 0 || *driftRatio > 1 || *bwThreshold < 1 || *connThreshold < 1 {
		return cli.Invalid(errors.New("days must be 1..365, drift-ratio 0..1, and thresholds positive"))
	}
	terminal := cli.NewTerminal(stdout, stderr, options.JSON, options.Verbose)
	terminal.Header("Sentinel comparative evaluation")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var progress evaluate.ExperimentProgress
	if terminal.Enabled() {
		progress = func(phase string, elapsed time.Duration, done bool) {
			if done {
				terminal.Status("success", fmt.Sprintf("%s completed in %s", phase, elapsed.Round(time.Microsecond)))
			} else {
				terminal.Status("info", phase)
			}
		}
	}

	cfg := evaluate.DefaultMultiDayConfig()
	cfg.BaselineDays = *baselineDays
	cfg.EvaluationDays = *evalDays
	cfg.EnableDrift = *drift
	cfg.DriftRatio = *driftRatio
	cfg.Seed = *seed

	convCfg := evaluate.ConventionalConfig{
		BandwidthThresholdBytes: *bwThreshold,
		ConnectionThreshold:     *connThreshold,
	}

	report, err := evaluate.RunComparativeExperimentWithProgress(ctx, cfg, convCfg, progress)
	if err != nil {
		return fmt.Errorf("evaluation failed: %w", err)
	}

	if *outputFilePath != "" {
		if err := cli.CreateArtifact(*outputFilePath, report.WriteJSON); err != nil {
			return fmt.Errorf("write evaluation report: %w", err)
		}
	}

	if *jsonOutput {
		return report.WriteJSON(stdout)
	}
	_, err = io.WriteString(stdout, report.FormatSummaryText())
	return err
}

// Command evaluate-benchmark executes an automated multi-day behavioral evaluation
// and comparative experiment suite, validating the core research question from Sentinel.pdf.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"project-sentinel/internal/evaluate"
)

func main() {
	var (
		baselineDays   = flag.Int("baseline-days", 7, "number of days for Phase 1 baseline training")
		evalDays       = flag.Int("eval-days", 1, "number of days for Phase 2 controlled evaluation")
		drift          = flag.Bool("drift", true, "simulate natural day-to-day baseline drift")
		driftRatio     = flag.Float64("drift-ratio", 0.05, "maximum ratio for baseline drift variance (e.g. 0.05 for 5%)")
		seed           = flag.Int64("seed", 42, "pseudo-random seed for repeatable generation")
		bwThreshold    = flag.Int64("bandwidth-threshold", 50*1024*1024, "conventional monitoring bandwidth threshold in bytes")
		connThreshold  = flag.Int("connection-threshold", 100, "conventional monitoring connection threshold")
		jsonOutput     = flag.Bool("json", false, "output report as JSON to stdout")
		outputFilePath = flag.String("out", "", "optional path to save JSON report artifact")
	)
	flag.Parse()

	if *baselineDays < 1 {
		fmt.Fprintln(os.Stderr, "error: baseline-days must be at least 1")
		os.Exit(1)
	}
	if *evalDays < 1 {
		fmt.Fprintln(os.Stderr, "error: eval-days must be at least 1")
		os.Exit(1)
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

	report, err := evaluate.RunComparativeExperiment(context.Background(), cfg, convCfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "evaluation failed: %v\n", err)
		os.Exit(1)
	}

	if *outputFilePath != "" {
		f, err := os.Create(*outputFilePath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error creating output file %q: %v\n", *outputFilePath, err)
			os.Exit(1)
		}
		defer f.Close()
		if err := report.WriteJSON(f); err != nil {
			fmt.Fprintf(os.Stderr, "error writing JSON to %q: %v\n", *outputFilePath, err)
			os.Exit(1)
		}
	}

	if *jsonOutput {
		if err := report.WriteJSON(os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "error encoding JSON output: %v\n", err)
			os.Exit(1)
		}
		return
	}

	fmt.Print(report.FormatSummaryText())
}

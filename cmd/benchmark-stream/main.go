// Command benchmark-stream benchmarks Project Sentinel's streaming collection pipeline,
// evaluating throughput, flush latency, and memory stability under synthetic traffic bursts.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"project-sentinel/internal/collect"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("benchmark-stream", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		modeStr      = fs.String("mode", "all", "pipeline mode to benchmark: 'pcap', 'netflow', 'buffer', or 'all'")
		ratesStr     = fs.String("rates", "1000,10000,50000,100000", "comma-separated packet rates in packets/sec")
		burstPackets = fs.Int("burst", 0, "explicit burst packet count per scenario (0 computes from rate * duration)")
		duration     = fs.Duration("duration", 1*time.Second, "duration per rate scenario")
		intervalsStr = fs.String("intervals", "1s", "comma-separated flush intervals (e.g. '500ms,1s,5s')")
		maxEntries   = fs.Int("max-entries", 10000, "maximum bounded conversation keys per measurement interval")
		uniqueConvs  = fs.Int("unique-convs", 500, "number of unique conversation pairs")
		slowFlush    = fs.Duration("slow-flush", 0, "simulated downstream flush latency (e.g. 10ms)")
		quick        = fs.Bool("quick", false, "run quick smoke benchmark with reduced rates and duration")
		outMD        = fs.String("out-md", "", "file path to write markdown summary report")
		outJSON      = fs.String("out-json", "", "file path to write JSON summary report")
		jsonOutput   = fs.Bool("json", false, "print JSON report to stdout instead of text summary")
	)

	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg := collect.DefaultStreamBenchmarkConfig()
	cfg.Mode = collect.StreamBenchmarkMode(strings.ToLower(*modeStr))
	cfg.Duration = *duration
	cfg.BurstPackets = *burstPackets
	cfg.MaxEntries = *maxEntries
	cfg.UniqueConversations = *uniqueConvs
	cfg.SlowFlushLatency = *slowFlush

	if *quick {
		cfg = collect.QuickStreamBenchmarkConfig()
		cfg.Mode = collect.StreamBenchmarkMode(strings.ToLower(*modeStr))
		if *burstPackets > 0 {
			cfg.BurstPackets = *burstPackets
		}
		if *maxEntries > 0 {
			cfg.MaxEntries = *maxEntries
		}
	} else {
		// Parse rates
		if *ratesStr != "" {
			parts := strings.Split(*ratesStr, ",")
			var rates []int
			for _, p := range parts {
				p = strings.TrimSpace(p)
				if p == "" {
					continue
				}
				v, err := strconv.Atoi(p)
				if err != nil || v <= 0 {
					return fmt.Errorf("invalid rate %q: must be positive integer", p)
				}
				rates = append(rates, v)
			}
			if len(rates) > 0 {
				cfg.Rates = rates
			}
		}

		// Parse intervals
		if *intervalsStr != "" {
			parts := strings.Split(*intervalsStr, ",")
			var intervals []time.Duration
			for _, p := range parts {
				p = strings.TrimSpace(p)
				if p == "" {
					continue
				}
				d, err := time.ParseDuration(p)
				if err != nil || d <= 0 {
					return fmt.Errorf("invalid interval %q: must be positive duration", p)
				}
				intervals = append(intervals, d)
			}
			if len(intervals) > 0 {
				cfg.Intervals = intervals
			}
		}
	}

	report, err := collect.RunStreamBenchmark(context.Background(), cfg)
	if err != nil {
		return fmt.Errorf("execute streaming benchmark: %w", err)
	}

	if *outMD != "" {
		f, err := os.Create(*outMD)
		if err != nil {
			return fmt.Errorf("create markdown output file %q: %w", *outMD, err)
		}
		defer f.Close()
		if err := report.WriteMarkdown(f); err != nil {
			return fmt.Errorf("write markdown output to %q: %w", *outMD, err)
		}
	}

	if *outJSON != "" {
		f, err := os.Create(*outJSON)
		if err != nil {
			return fmt.Errorf("create json output file %q: %w", *outJSON, err)
		}
		defer f.Close()
		if err := report.WriteJSON(f); err != nil {
			return fmt.Errorf("write json output to %q: %w", *outJSON, err)
		}
	}

	if *jsonOutput {
		return report.WriteJSON(stdout)
	}

	_, err = fmt.Fprint(stdout, report.FormatSummaryText())
	return err
}

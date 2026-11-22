// Command benchmark-stream benchmarks Project Sentinel's streaming collection pipeline,
// evaluating throughput, flush latency, and memory stability under synthetic traffic bursts.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"errors"
	"project-sentinel/internal/cli"
	"project-sentinel/internal/collect"
)

func main() { os.Exit(cli.Finish(run(os.Args[1:], os.Stdout, os.Stderr), os.Stdout, os.Stderr)) }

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

	options := cli.Register(fs)
	if err := cli.Parse(fs, args, options, stdout); err != nil {
		return err
	}
	if err := cli.NoDatabase(options, "benchmarks use isolated synthetic input; save artifacts with -out-json or -out-md"); err != nil {
		return err
	}
	terminal := cli.NewTerminal(stdout, stderr, options.JSON, options.Verbose)
	terminal.Header("Sentinel streaming benchmark")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if terminal.Enabled() {
		ctx = collect.WithBenchmarkProgress(ctx, func(p collect.StreamBenchmarkProgress) {
			terminal.Live(string(p.Mode), p.Processed, p.Elapsed, p.HeapBytes)
		})
	}
	*modeStr = strings.ToLower(strings.TrimSpace(*modeStr))
	if *duration <= 0 || *burstPackets < 0 || *maxEntries < 1 || *uniqueConvs < 1 || *slowFlush < 0 {
		return cli.Invalid(errors.New("duration, max-entries and unique-convs must be positive; burst and slow-flush cannot be negative"))
	}
	if *modeStr != "all" && *modeStr != "buffer" && *modeStr != "pcap" && *modeStr != "netflow" {
		return cli.Invalid(errors.New("-mode must be all, buffer, pcap or netflow"))
	}

	cfg := collect.DefaultStreamBenchmarkConfig()
	changed := map[string]bool{}
	fs.Visit(func(v *flag.Flag) { changed[v.Name] = true })
	if *quick {
		cfg = collect.QuickStreamBenchmarkConfig()
	}
	cfg.Mode = collect.StreamBenchmarkMode(*modeStr)
	if !*quick || changed["duration"] {
		cfg.Duration = *duration
	}
	if !*quick || changed["burst"] {
		cfg.BurstPackets = *burstPackets
	}
	if !*quick || changed["max-entries"] {
		cfg.MaxEntries = *maxEntries
	}
	if !*quick || changed["unique-convs"] {
		cfg.UniqueConversations = *uniqueConvs
	}
	if !*quick || changed["slow-flush"] {
		cfg.SlowFlushLatency = *slowFlush
	}
	if !*quick || changed["rates"] {
		rates := []int{}
		for _, part := range strings.Split(*ratesStr, ",") {
			part = strings.TrimSpace(part)
			value, err := strconv.Atoi(part)
			if err != nil || value < 1 {
				return cli.Invalid(fmt.Errorf("invalid rate %q: must be positive integer", part))
			}
			rates = append(rates, value)
		}
		cfg.Rates = rates
	}
	if !*quick || changed["intervals"] {
		intervals := []time.Duration{}
		for _, part := range strings.Split(*intervalsStr, ",") {
			part = strings.TrimSpace(part)
			value, err := time.ParseDuration(part)
			if err != nil || value <= 0 {
				return cli.Invalid(fmt.Errorf("invalid interval %q: must be positive duration", part))
			}
			intervals = append(intervals, value)
		}
		cfg.Intervals = intervals
	}

	report, err := collect.RunStreamBenchmark(ctx, cfg)
	if err != nil {
		return fmt.Errorf("execute streaming benchmark: %w", err)
	}

	terminal.End()
	if terminal.Enabled() {
		terminal.Status("success", fmt.Sprintf("Completed %d measured benchmark scenarios", len(report.Scenarios)))
	}
	if *outMD != "" {
		if err := cli.CreateArtifact(*outMD, report.WriteMarkdown); err != nil {
			return fmt.Errorf("write markdown report: %w", err)
		}
	}
	if *outJSON != "" {
		if err := cli.CreateArtifact(*outJSON, report.WriteJSON); err != nil {
			return fmt.Errorf("write JSON report: %w", err)
		}
	}

	if *jsonOutput {
		return report.WriteJSON(stdout)
	}

	_, err = fmt.Fprint(stdout, report.FormatSummaryText())
	return err
}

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
	"project-sentinel/internal/cli"
	"project-sentinel/internal/store"
	"time"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	os.Exit(cli.Finish(run(ctx, os.Args[1:], os.Stdout, os.Stderr), os.Stdout, os.Stderr))
}
func run(ctx context.Context, args []string, out, errout io.Writer) error {
	f := flag.NewFlagSet("sentinel-prune", flag.ContinueOnError)
	f.SetOutput(errout)
	path := f.String("database", "", "existing SQLite database file")
	days := f.Int("days", 30, "retain this many days; 0 disables pruning")
	apply := f.Bool("apply", false, "delete eligible raw observations; otherwise preview only")
	batch := f.Int("batch", 1000, "maximum rows per transaction (1..10000)")
	options := cli.Register(f)
	if err := cli.Parse(f, args, options, out); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if f.NArg() != 0 || *path == "" || *days < 0 || *days > 36500 || *batch < 1 || *batch > 10000 {
		return cli.Invalid(errors.New("provide -db (or -database) and valid -days/-batch"))
	}
	if err := cli.ExistingFile(*path); err != nil {
		return err
	}
	terminal := cli.NewTerminal(out, errout, options.JSON, options.Verbose)
	terminal.Header("Sentinel retention cleanup")
	if *days == 0 {
		return json.NewEncoder(out).Encode(map[string]bool{"enabled": false})
	}
	s, err := store.OpenSQLiteObservationStore(ctx, *path)
	if err != nil {
		return err
	}
	defer cleanup.Close(s)
	r, err := s.PruneBeforeWithProgress(ctx, time.Now().UTC().Add(-time.Duration(*days)*24*time.Hour), *batch, !*apply, func(p store.PruneResult) {
		if *apply {
			terminal.Progress("Delete observations", p.Deleted, p.Eligible, false)
		}
	})
	if *apply {
		terminal.Progress("Delete observations", r.Deleted, r.Eligible, true)
	} else {
		terminal.Detail(fmt.Sprintf("Preview: %d eligible observations; no records deleted", r.Eligible))
	}
	if !options.JSON && terminal.Interactive() {
		_, writeErr := fmt.Fprintf(out, "Eligible: %d; deleted: %d; preview: %t\n", r.Eligible, r.Deleted, r.DryRun)
		return errors.Join(err, writeErr, terminal.Err())
	}
	if encErr := json.NewEncoder(out).Encode(r); encErr != nil {
		return encErr
	}
	return errors.Join(err, terminal.Err())
}

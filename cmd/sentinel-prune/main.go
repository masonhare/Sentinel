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
	"project-sentinel/internal/store"
	"time"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run(ctx context.Context, args []string, out, errout io.Writer) error {
	f := flag.NewFlagSet("sentinel-prune", flag.ContinueOnError)
	f.SetOutput(errout)
	path := f.String("database", "", "existing SQLite database file")
	days := f.Int("days", 30, "retain this many days; 0 disables pruning")
	apply := f.Bool("apply", false, "delete eligible raw observations; otherwise preview only")
	batch := f.Int("batch", 1000, "maximum rows per transaction (1..10000)")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if f.NArg() != 0 || *path == "" || *days < 0 || *days > 36500 || *batch < 1 || *batch > 10000 {
		return errors.New("provide -database and valid -days/-batch")
	}
	info, err := os.Stat(*path)
	if err != nil {
		return errors.New("database must already exist")
	}
	if !info.Mode().IsRegular() {
		return errors.New("database must be a regular file")
	}
	if *days == 0 {
		return json.NewEncoder(out).Encode(map[string]bool{"enabled": false})
	}
	s, err := store.OpenSQLiteObservationStore(ctx, *path)
	if err != nil {
		return err
	}
	defer s.Close()
	r, err := s.PruneBefore(ctx, time.Now().UTC().Add(-time.Duration(*days)*24*time.Hour), *batch, !*apply)
	if encErr := json.NewEncoder(out).Encode(r); encErr != nil {
		return encErr
	}
	return err
}

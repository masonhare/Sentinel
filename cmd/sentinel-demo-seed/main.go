// Command sentinel-demo-seed writes a new isolated synthetic demonstration database.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"project-sentinel/internal/demo"
	"time"
)

func run(args []string) error {
	fs := flag.NewFlagSet("sentinel-demo-seed", flag.ContinueOnError)
	path := fs.String("database", "", "new database path (existing paths are refused)")
	at := fs.String("at", "", "optional RFC3339 reference time for repeatability")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments")
	}
	now := time.Now()
	if *at != "" {
		t, err := time.Parse(time.RFC3339, *at)
		if err != nil {
			return err
		}
		now = t
	}
	if *path == "" {
		p, err := demo.NewPath()
		if err != nil {
			return err
		}
		*path = p
	}
	if err := demo.Seed(context.Background(), *path, now); err != nil {
		return err
	}
	fmt.Printf("SYNTHETIC DEMO seeded: %s (no capture, AI or webhook requests)\n", *path)
	return nil
}
func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

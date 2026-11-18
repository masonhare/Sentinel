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
	scenario := fs.String("scenario", "clinic", "demonstration scenario: clinic (default) or defense")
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
	if *scenario == "defense" {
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
		fmt.Printf("SYNTHETIC DEMO seeded (defense scenario): %s (no capture, AI or webhook requests)\n", *path)
		return nil
	}

	if *path == "" {
		p, err := demo.NewClinicPath()
		if err != nil {
			return err
		}
		*path = p
	}
	if err := demo.SeedClinic(context.Background(), *path, now); err != nil {
		return err
	}
	fmt.Printf("SYNTHETIC DEMO seeded (medical clinic scenario): %s (no capture, AI or webhook requests)\n", *path)
	return nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

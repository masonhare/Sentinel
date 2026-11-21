// sentinel-domain-cert maintains browser-trusted certificates without exposing Sentinel publicly.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"project-sentinel/internal/domaincert"
	"syscall"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	config := flag.String("config", ".sentinel/shared/config/public-https.json", "private hostname/token-path configuration")
	dir := flag.String("data-dir", ".sentinel/shared/https/certificates", "private certificate state")
	ip := flag.String("address", "", "private LAN listener IPv4")
	watch := flag.Bool("watch", false, "maintain DNS and renewal while launcher runs")
	flag.Parse()
	raw, err := os.ReadFile(*config)
	if err != nil {
		return fmt.Errorf("public HTTPS configuration unavailable")
	}
	var cfg domaincert.Config
	if err = json.Unmarshal(raw, &cfg); err != nil {
		return fmt.Errorf("invalid public HTTPS configuration")
	}
	if !filepath.IsAbs(cfg.TokenFile) {
		cfg.TokenFile = filepath.Join(filepath.Dir(*config), cfg.TokenFile)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	m := domaincert.Manager{Config: cfg, Directory: *dir, Address: *ip}
	ensure := func() error {
		job, cancel := context.WithTimeout(ctx, 8*time.Minute)
		defer cancel()
		return m.Ensure(job)
	}
	if err = ensure(); err != nil {
		if !*watch {
			return err
		}
		fmt.Fprintln(os.Stderr, "HTTPS maintenance:", err)
	}
	fmt.Printf("Browser-trusted LAN HTTPS ready for %s. No public listener or port forwarding was configured.\n", cfg.Hostname)
	if !*watch {
		return nil
	}
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err = ensure(); err != nil {
				fmt.Fprintln(os.Stderr, "HTTPS maintenance:", err)
			}
		}
	}
}

package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/config"
)

func TestRunWithConfig_InvalidConfiguration(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := config.Config{
		Port:            8080,
		CollectorSource: "unknown-source",
	}

	var buf bytes.Buffer
	err := runWithConfig(ctx, cancel, cfg, &buf)
	if err == nil {
		t.Fatal("expected error for invalid collector source, got nil")
	}
	if !strings.Contains(err.Error(), "invalid configuration") {
		t.Fatalf("expected 'invalid configuration' in error, got: %v", err)
	}
}

func TestRunWithConfig_MissingPCAPFile(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := config.Config{
		ServiceName:     "sentinel-test",
		Environment:     "test",
		Port:            8080,
		Timeout:         time.Second,
		CollectorSource: "pcap",
		PCAPPath:        filepath.Join(t.TempDir(), "nonexistent.pcap"),
	}

	var buf bytes.Buffer
	err := runWithConfig(ctx, cancel, cfg, &buf)
	if err == nil {
		t.Fatal("expected error for nonexistent pcap file, got nil")
	}
	if !strings.Contains(err.Error(), "wire collector") {
		t.Fatalf("expected wire collector error, got: %v", err)
	}
}

func TestRunWithConfig_MissingFlowFile(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := config.Config{
		ServiceName:     "sentinel-test",
		Environment:     "test",
		Port:            8080,
		Timeout:         time.Second,
		CollectorSource: "flow",
		FlowPath:        filepath.Join(t.TempDir(), "nonexistent.json"),
	}

	var buf bytes.Buffer
	err := runWithConfig(ctx, cancel, cfg, &buf)
	if err == nil {
		t.Fatal("expected error for nonexistent flow file, got nil")
	}
	if !strings.Contains(err.Error(), "wire collector") {
		t.Fatalf("expected wire collector error, got: %v", err)
	}
}

func TestRunWithConfig_SuccessfulFixtureRunWithContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Cancel after startup analysis has completed and server starts listening
	time.AfterFunc(50*time.Millisecond, cancel)

	cfg := config.Config{
		ServiceName:      "sentinel-test",
		Environment:      "test",
		Port:             18081,
		Timeout:          time.Second,
		CollectorSource:  "fixture",
		FixtureScenario:  "volume-spike",
		AnalysisInterval: 0,
	}

	var buf bytes.Buffer
	err := runWithConfig(ctx, cancel, cfg, &buf)
	// Cancellation is expected on clean shutdown
	if err != nil && !strings.Contains(err.Error(), "context canceled") {
		t.Fatalf("unexpected error: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "sentinel-test core ready in test mode") {
		t.Errorf("expected ready output, got: %s", output)
	}
	if !strings.Contains(output, "detected 1 behavioral change(s)") {
		t.Errorf("expected detection output, got: %s", output)
	}
}

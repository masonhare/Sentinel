package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"project-sentinel/internal/collect"
)

func TestBenchmarkStreamCLI_Help(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := run([]string{"-h"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error on -h flag parse")
	}
	if !strings.Contains(stderr.String(), "Usage of benchmark-stream:") {
		t.Errorf("expected usage output in stderr, got:\n%s", stderr.String())
	}
}

func TestBenchmarkStreamCLI_InvalidRate(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := run([]string{"-rates", "invalid_rate"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error on invalid rate")
	}
	if !strings.Contains(err.Error(), "invalid rate") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestBenchmarkStreamCLI_InvalidInterval(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := run([]string{"-intervals", "not_a_duration"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error on invalid interval")
	}
	if !strings.Contains(err.Error(), "invalid interval") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestBenchmarkStreamCLI_QuickTextOutput(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := run([]string{"-quick", "-mode", "buffer", "-burst", "100"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}

	out := stdout.String()
	if !strings.Contains(out, "PROJECT SENTINEL: HIGH-THROUGHPUT STREAMING BENCHMARK REPORT") {
		t.Errorf("expected header in output:\n%s", out)
	}
	if !strings.Contains(out, "Buffer-Aggregator") {
		t.Errorf("expected buffer scenario in output:\n%s", out)
	}
}

func TestBenchmarkStreamCLI_QuickJSONOutput(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := run([]string{"-quick", "-mode", "buffer", "-burst", "100", "-json"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}

	var report collect.StreamBenchmarkReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("unmarshal json failed: %v, raw:\n%s", err, stdout.String())
	}
	if len(report.Scenarios) == 0 {
		t.Fatal("expected at least one scenario in report")
	}
}

func TestBenchmarkStreamCLI_OutputFileFlags(t *testing.T) {
	tmpDir := t.TempDir()
	mdPath := filepath.Join(tmpDir, "report.md")
	jsonPath := filepath.Join(tmpDir, "report.json")

	var stdout, stderr bytes.Buffer
	err := run([]string{
		"-quick",
		"-mode", "buffer",
		"-burst", "100",
		"-out-md", mdPath,
		"-out-json", jsonPath,
	}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}

	mdData, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read md output: %v", err)
	}
	if !strings.Contains(string(mdData), "# Project Sentinel: High-Throughput Streaming Ingestion Benchmark") {
		t.Errorf("markdown file missing expected title:\n%s", string(mdData))
	}

	jsonData, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("read json output: %v", err)
	}
	var rep collect.StreamBenchmarkReport
	if err := json.Unmarshal(jsonData, &rep); err != nil {
		t.Fatalf("unmarshal file json failed: %v", err)
	}
	if len(rep.Scenarios) == 0 {
		t.Fatal("expected at least one scenario in saved json")
	}
}

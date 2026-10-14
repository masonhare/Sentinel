package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"project-sentinel/internal/evaluate"
)

func TestEvaluateBenchmarkCLI(t *testing.T) {
	tmpDir := t.TempDir()
	jsonArtifactPath := filepath.Join(tmpDir, "benchmark-artifact.json")

	// 1. Test text summary output and -out artifact creation
	cmd := exec.Command("go", "run", ".", "-baseline-days=2", "-eval-days=1", "-out="+jsonArtifactPath)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("command failed: %v\nstderr: %s", err, stderr.String())
	}

	text := stdout.String()
	if !strings.Contains(text, "PROJECT SENTINEL: MULTI-DAY BEHAVIORAL EVALUATION") {
		t.Errorf("stdout missing benchmark header:\n%s", text)
	}
	if !strings.Contains(text, "Raw/Current Monitor") {
		t.Errorf("stdout missing comparative table:\n%s", text)
	}

	// Verify JSON file written by -out
	fileData, err := os.ReadFile(jsonArtifactPath)
	if err != nil {
		t.Fatalf("failed reading saved JSON artifact: %v", err)
	}
	var fileReport evaluate.ComparativeReport
	if err := json.Unmarshal(fileData, &fileReport); err != nil {
		t.Fatalf("failed parsing saved JSON artifact: %v", err)
	}
	if fileReport.Conclusion == "" {
		t.Error("saved JSON artifact missing conclusion")
	}

	// 2. Test -json flag stdout output
	cmdJSON := exec.Command("go", "run", ".", "-baseline-days=1", "-eval-days=1", "-json")
	var stdoutJSON, stderrJSON bytes.Buffer
	cmdJSON.Stdout = &stdoutJSON
	cmdJSON.Stderr = &stderrJSON
	if err := cmdJSON.Run(); err != nil {
		t.Fatalf("command with -json failed: %v\nstderr: %s", err, stderrJSON.String())
	}

	var jsonReport evaluate.ComparativeReport
	if err := json.Unmarshal(stdoutJSON.Bytes(), &jsonReport); err != nil {
		t.Fatalf("failed parsing stdout JSON: %v\noutput: %s", err, stdoutJSON.String())
	}
	if jsonReport.ResearchQuestion == "" {
		t.Error("JSON output missing research question")
	}
}

func TestEvaluateBenchmarkCLIInvalidArgs(t *testing.T) {
	cmd := exec.Command("go", "run", ".", "-baseline-days=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		t.Fatal("expected failure on -baseline-days=0")
	}
	if !strings.Contains(stderr.String(), "baseline-days must be at least 1") {
		t.Errorf("unexpected stderr: %s", stderr.String())
	}
}

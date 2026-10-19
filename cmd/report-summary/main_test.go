package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"project-sentinel/internal/core"
	"project-sentinel/internal/httpapi"
	"project-sentinel/internal/report"
	"project-sentinel/internal/store"
	"strings"
	"testing"
	"time"
)

func TestCLIExportsReportFromRunningAPI(t *testing.T) {
	o := store.NewObservationMemoryStore()
	start := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	if err := o.SaveObservations(context.Background(), []core.Observation{{DeviceID: "test-device", Destination: "peer", Protocol: "https", Bytes: 123, Connections: 1, ObservedAt: start}}); err != nil {
		t.Fatal(err)
	}
	api, _ := httpapi.New(8080, time.Second, nil)
	api.RegisterReports(o, store.NewBaselineMemoryStore(), store.NewChangeMemoryStore(), nil)
	server := httptest.NewServer(api.Handler())
	defer server.Close()
	args := []string{"-url", server.URL, "-start", "2026-10-01T12:00:00Z", "-end", "2026-10-01T13:00:00Z"}
	var out, stderr bytes.Buffer
	if err := run(context.Background(), append(args, "-format", "json"), &out, &stderr); err != nil {
		t.Fatal(err)
	}
	var summary report.Summary
	if err := json.Unmarshal(out.Bytes(), &summary); err != nil || summary.Totals.Bytes != 123 {
		t.Fatal("wrong JSON", out.String(), err)
	}
	path := filepath.Join(t.TempDir(), "audit.md")
	if err := run(context.Background(), append(args, "-out", path), &out, &stderr); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "test-device") || !strings.Contains(string(data), "No saved baseline") {
		t.Fatal("wrong Markdown", string(data), err)
	}
	if err = run(context.Background(), append(args, "-out", path), &out, &stderr); err == nil {
		t.Fatal("existing report overwritten")
	}
}
func TestCLIFailureDoesNotCreateExport(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.Write([]byte(`{"error":"report stores unavailable"}`))
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "bad.json")
	var out bytes.Buffer
	err := run(context.Background(), []string{"-url", server.URL, "-format", "json", "-out", path}, &out, &out)
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("created export on failure")
	}
	for _, args := range [][]string{{"-format", "xml"}, {"-start", "bad"}, {"-timeout", "0s"}, {"-url", "file:///tmp/test"}, {"-url", "https://user:password@example.com"}, {"unexpected"}} {
		if err = run(context.Background(), args, &out, &out); err == nil {
			t.Fatal("accepted invalid flags", args)
		}
	}
}

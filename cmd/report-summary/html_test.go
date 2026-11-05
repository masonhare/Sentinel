package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"project-sentinel/internal/report"
	"strings"
	"testing"
)

func TestCLIHTMLUsesConfiguredTokenAndEscapesReport(t *testing.T) {
	t.Setenv("SENTINEL_AUTH_TOKEN", "test-token")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(401)
			return
		}
		json.NewEncoder(w).Encode(report.Summary{SchemaVersion: 1, ExecutiveSummary: "<script>bad()</script>"})
	}))
	defer server.Close()
	var out bytes.Buffer
	if err := run(context.Background(), []string{"-url", server.URL, "-format", "html"}, &out, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "<!doctype html>") || strings.Contains(out.String(), "<script>") {
		t.Fatal(out.String())
	}
}

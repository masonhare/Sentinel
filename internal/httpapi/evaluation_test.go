package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/evaluate"
)

func TestEvaluationHTTPReport(t *testing.T) {
	s, err := New(8080, time.Second, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.RegisterEvaluation()
	server := httptest.NewServer(s.Handler())
	defer server.Close()
	response, err := http.Get(server.URL + "/api/evaluation")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 || response.Header.Get("Content-Type") != "application/json" || response.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected response: %d %v", response.StatusCode, response.Header)
	}
	var report evaluate.Report
	if err := json.NewDecoder(response.Body).Decode(&report); err != nil {
		t.Fatal(err)
	}
	if report.Totals != (evaluate.Metrics{ExpectedChanges: 4, DetectedChanges: 4, TruePositives: 4}) {
		t.Fatalf("incorrect totals: %+v", report.Totals)
	}
	if len(report.Scenarios) != 5 || report.LatencyDefinition == "" {
		t.Fatalf("incomplete report: %+v", report)
	}
	for _, scenario := range report.Scenarios {
		if scenario.Name == "" || scenario.DetectionLatencyNS < 0 {
			t.Fatalf("invalid scenario: %+v", scenario)
		}
	}
}

func TestEvaluationErrorsAndMethods(t *testing.T) {
	for _, tc := range []struct {
		name, method string
		canceled     bool
		runErr       error
		status       int
	}{
		{"method", "POST", false, nil, 405},
		{"canceled", "GET", true, nil, 503},
		{"deadline", "GET", false, context.DeadlineExceeded, 503},
		{"failure", "GET", false, errors.New("private failure details"), 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := New(8080, time.Second, nil)
			if err != nil {
				t.Fatal(err)
			}
			called := false
			s.registerEvaluation(func(ctx context.Context) (evaluate.Report, error) {
				called = true
				if ctx.Err() != nil {
					return evaluate.Report{}, ctx.Err()
				}
				return evaluate.Report{}, tc.runErr
			})
			r := httptest.NewRequest(tc.method, "/api/evaluation", nil)
			if tc.canceled {
				ctx, cancel := context.WithCancel(r.Context())
				cancel()
				r = r.WithContext(ctx)
			}
			w := httptest.NewRecorder()
			s.Router.ServeHTTP(w, r)
			if w.Code != tc.status || !json.Valid(w.Body.Bytes()) || strings.Contains(w.Body.String(), "private") {
				t.Fatalf("response: %d %s", w.Code, w.Body.String())
			}
			if tc.method == "POST" && (called || w.Header().Get("Allow") != "GET, HEAD") {
				t.Fatal("unsupported method ran evaluation or missing Allow")
			}
		})
	}
}

func TestEvaluationReturnsScoringMismatches(t *testing.T) {
	s, err := New(8080, time.Second, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.registerEvaluation(func(context.Context) (evaluate.Report, error) {
		return evaluate.Report{Totals: evaluate.Metrics{FalsePositives: 1, FalseNegatives: 2}}, nil
	})
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/evaluation", nil))
	var report evaluate.Report
	if err := json.Unmarshal(w.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || report.Totals.FalsePositives != 1 || report.Totals.FalseNegatives != 2 {
		t.Fatalf("mismatches lost: %d %+v", w.Code, report)
	}
}

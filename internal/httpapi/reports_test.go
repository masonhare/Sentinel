package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"project-sentinel/internal/app"
	"project-sentinel/internal/config"
	"project-sentinel/internal/core"
	"project-sentinel/internal/report"
	"strings"
	"testing"
	"time"
)

func TestSummaryMemoryAndSQLite(t *testing.T) {
	for _, mode := range []string{"memory", "sqlite"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			cfg := config.Config{ServiceName: "sentinel"}
			if mode == "sqlite" {
				cfg.DatabasePath = filepath.Join(t.TempDir(), "summary.db")
			}
			a, err := app.New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			start := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
			end := start.Add(2 * time.Hour)
			items := []core.Observation{
				{DeviceID: "a", Destination: "known", Protocol: "https", Bytes: 150, Connections: 1, ObservedAt: start},
				{DeviceID: "a", Destination: "new", Protocol: "dns", Bytes: 50, Connections: 2, ObservedAt: start.Add(time.Minute)},
				{DeviceID: "b", Destination: "peer", Protocol: "udp", Bytes: 10, Connections: 1, ObservedAt: start.Add(time.Hour)},
				{DeviceID: "old", Destination: "peer", Protocol: "udp", Bytes: 999, Connections: 9, ObservedAt: start.Add(-time.Nanosecond)},
				{DeviceID: "a", Destination: "excluded", Protocol: "https", Bytes: 999, Connections: 9, ObservedAt: end},
			}
			if err = a.ObservationStore().SaveObservations(ctx, items); err != nil {
				t.Fatal(err)
			}
			base := core.BaselineSnapshot{DeviceID: "a", Version: "version-2", BuiltAt: end.Add(time.Hour), LearnedFrom: start.Add(-time.Hour), LearnedUntil: start, MeasurementWindow: time.Hour, NormalVolume: core.ByteRange{Max: 100}, NormalProtocols: []string{"https"}, NormalDestinations: []string{"known"}}
			if err = a.BaselineStore().Save(ctx, base); err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{"open", "closed", "excluded"} {
				at := start
				if id == "excluded" {
					at = end
				}
				f, err := core.NewBehavioralChange(id, "a", "New destination", core.RiskMedium, items[:1], at)
				if err != nil {
					t.Fatal(err)
				}
				f.DetectedBaseline = &base
				if err = a.ChangeStore().Save(ctx, f); err != nil {
					t.Fatal(err)
				}
			}
			notes, reviewer, status := "Expected service", "Analyst", core.StatusExplained
			if _, err = a.ChangeStore().UpdateReview(ctx, "closed", core.ReviewUpdate{Notes: &notes, ReviewedBy: &reviewer, Status: &status}, end.Add(3*time.Hour)); err != nil {
				t.Fatal(err)
			}
			server, _ := New(8080, time.Second, nil)
			server.RegisterReports(a.ObservationStore(), a.BaselineStore(), a.ChangeStore(), nil)
			url := "/api/reports/summary?start=2026-10-01T12:00:00Z&end=2026-10-01T14:00:00Z"
			rec := httptest.NewRecorder()
			server.Handler().ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
			if rec.Code != 200 {
				t.Fatal(rec.Code, rec.Body.String())
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("report cached")
			}
			var result report.Summary
			if err = json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.Totals.ActiveIdentities != 2 || result.Totals.Bytes != 210 || result.Totals.Findings != 2 || result.Totals.ObservationCount != 3 || result.Totals.IdentitiesWithBaseline != 1 {
				t.Fatalf("wrong totals %+v", result.Totals)
			}
			if result.Resolution.Explained != 1 || result.Resolution.Detected != 1 || result.Resolution.ClosedPercent != 50 || result.Resolution.Annotated != 1 {
				t.Fatalf("wrong current resolution %+v", result.Resolution)
			}
			d := result.Inventory[0]
			if !d.Baseline.BuiltAfterPeriod || d.Drift.PeakBucketBytes != 200 || d.Drift.FullAlignedBucketsWithObservations != 1 || *d.Drift.PeakToNormalMaxRatio != 2 || strings.Join(d.Drift.NewDestinations, ",") != "new" || strings.Join(d.Drift.NewProtocols, ",") != "dns" {
				t.Fatalf("bad drift %+v", d)
			}
			if result.Inventory[1].Baseline != nil || result.Inventory[1].Drift != nil {
				t.Fatal("missing baseline fabricated")
			}
			if result.Findings[0].Notes != "Expected service" || result.Findings[0].DetectionBaselineVersion != "version-2" {
				t.Fatal("finding review/context lost", result.Findings)
			}
			rec = httptest.NewRecorder()
			server.Handler().ServeHTTP(rec, httptest.NewRequest("GET", url+"&format=markdown", nil))
			if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Type"), "text/markdown") || !strings.Contains(rec.Body.String(), "Expected service") {
				t.Fatal("markdown export failed", rec.Body.String())
			}
			// Partial edge buckets must not become misleading whole-window volume totals.
			partial, err := report.Generate(ctx, a.ObservationStore(), a.BaselineStore(), a.ChangeStore(), nil, start.Add(30*time.Minute), end.Add(-30*time.Minute), end)
			if err != nil {
				t.Fatal(err)
			}
			if partial.Totals.Bytes != 10 {
				t.Fatal("partial window not filtered")
			}
			before, _ := a.ChangeStore().List(ctx)
			if len(before) != 3 {
				t.Fatal("report modified findings")
			}
		})
	}
}

func TestSummaryValidationEmptyAndCancellation(t *testing.T) {
	a, err := app.New(config.Config{ServiceName: "test"})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	s, _ := New(8080, time.Second, nil)
	s.RegisterReports(a.ObservationStore(), a.BaselineStore(), a.ChangeStore(), nil)
	for _, query := range []string{"?start=2026-10-01T00:00:00Z", "?format=xml", "?format=json&format=markdown", "?unexpected=1", "?start=&end=", "?start=2026-10-02T00:00:00Z&end=2026-10-01T00:00:00Z", "?start=2020-01-01T00:00:00Z&end=2026-01-01T00:00:00Z"} {
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/api/reports/summary"+query, nil))
		if rec.Code != 400 {
			t.Fatal(query, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/api/reports/summary", nil))
	if rec.Code != 405 {
		t.Fatal(rec.Code)
	}
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/api/reports/summary", nil))
	var result report.Summary
	_ = json.Unmarshal(rec.Body.Bytes(), &result)
	if rec.Code != 200 || result.Totals.Bytes != 0 || result.Findings == nil || result.Inventory == nil || result.End.Sub(result.Start) != 24*time.Hour {
		t.Fatal("bad empty/default report", rec.Body.String())
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = report.Generate(ctx, a.ObservationStore(), a.BaselineStore(), a.ChangeStore(), nil, time.Now().Add(-time.Hour), time.Now(), time.Now())
	if err != context.Canceled {
		t.Fatal(err)
	}
}

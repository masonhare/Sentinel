package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
)

func TestBaselineEndpointMemoryAndSQLite(t *testing.T) {
	for _, kind := range []string{"memory", "sqlite"} {
		t.Run(kind, func(t *testing.T) {
			var storage core.BaselineStore = store.NewBaselineMemoryStore()
			if kind == "sqlite" {
				s, err := store.OpenSQLiteBaselineStore(context.Background(), filepath.Join(t.TempDir(), "baseline.db"))
				if err != nil {
					t.Fatal(err)
				}
				defer s.Close()
				storage = s
			}
			now := time.Date(2026, 9, 30, 10, 0, 0, 0, time.FixedZone("offset", 3600))
			b := core.BaselineSnapshot{
				DeviceID: "Laptop A", LearnedFrom: now, LearnedUntil: now.Add(time.Hour), BuiltAt: now.Add(2 * time.Hour), MeasurementWindow: time.Hour,
				NormalDestinations: []string{"example.net"}, NormalVolume: core.ByteRange{Min: 20, Max: 100}, NormalConnections: core.ConnectionRange{Min: 1, Max: 3},
				NormalActivity: []core.DailyActivityWindow{{Start: 22 * time.Hour, End: 24 * time.Hour}, {Start: 0, End: 2 * time.Hour}},
			}
			if err := storage.Save(context.Background(), b); err != nil {
				t.Fatal(err)
			}
			s, _ := New(8080, time.Second, []string{"http://localhost:5173"})
			s.RegisterBaselines(storage)
			request := httptest.NewRequest("GET", "/api/baselines/Laptop%20A", nil)
			request.Header.Set("Origin", "http://localhost:5173")
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, request)
			if w.Code != 200 || w.Header().Get("Content-Type") != "application/json" || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("response %d %s", w.Code, w.Body.String())
			}
			if w.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
				t.Fatal("missing CORS")
			}
			var got baselineResponse
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, baselineJSON(b)) {
				t.Fatalf("got %+v", got)
			}
			if got.BuiltAt.Location() != time.UTC || got.LearnedFrom.Location() != time.UTC || got.LearnedUntil.Location() != time.UTC {
				t.Fatal("timestamps not UTC")
			}
			var keys map[string]json.RawMessage
			if err := json.Unmarshal(w.Body.Bytes(), &keys); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"deviceId", "learnedFrom", "learnedUntil", "builtAt", "measurementWindow", "normalDestinations", "normalVolume", "normalActivity", "normalConnections"} {
				if keys[key] == nil {
					t.Fatalf("missing %s", key)
				}
			}
			if len(keys) != 9 {
				t.Fatalf("unexpected fields: %v", keys)
			}
			// Last successful replacement must be visible through the same route.
			b.NormalDestinations = nil
			b.NormalActivity = nil
			b.NormalVolume.Max = 200
			if err := storage.Save(context.Background(), b); err != nil {
				t.Fatal(err)
			}
			w = httptest.NewRecorder()
			s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/baselines/Laptop%20A", nil))
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.NormalVolume.Max != 200 || got.NormalDestinations == nil || got.NormalActivity == nil {
				t.Fatal("replacement or empty arrays incorrect")
			}
			for _, tc := range []struct {
				method, path string
				code         int
			}{
				{"GET", "/api/baselines/missing", 404},
				{"GET", "/api/baselines/laptop%20a", 404},
				{"GET", "/api/baselines/%20", 400},
				{"POST", "/api/baselines/Laptop%20A", 405},
			} {
				w = httptest.NewRecorder()
				s.Handler().ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
				if w.Code != tc.code || !json.Valid(w.Body.Bytes()) {
					t.Fatalf("%s: %d %s", tc.path, w.Code, w.Body.String())
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			w = httptest.NewRecorder()
			s.Router.ServeHTTP(w, httptest.NewRequest("GET", "/api/baselines/Laptop%20A", nil).WithContext(ctx))
			if w.Code != 503 {
				t.Fatalf("canceled status %d", w.Code)
			}
		})
	}
}

type failingBaselineReader struct {
	snapshot core.BaselineSnapshot
	err      error
}

func (r failingBaselineReader) GetCurrent(context.Context, string) (core.BaselineSnapshot, error) {
	return r.snapshot, r.err
}
func TestBaselineEndpointStoreFailures(t *testing.T) {
	for _, reader := range []failingBaselineReader{{err: errors.New("private database detail")}, {}} {
		s, _ := New(8080, time.Second, nil)
		s.RegisterBaselines(reader)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/baselines/device", nil))
		if w.Code != 500 || w.Body.String() != "{\"error\":\"unable to retrieve baseline\"}\n" {
			t.Fatalf("failure response: %d %s", w.Code, w.Body.String())
		}
	}
}

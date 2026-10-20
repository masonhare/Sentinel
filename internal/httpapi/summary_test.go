package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
	"testing"
	"time"
)

func TestCompactFindingViewAndFullDetail(t *testing.T) {
	for _, target := range createTestChangeStores(t) {
		t.Run(target.name, func(t *testing.T) {
			c, err := core.NewBehavioralChange("finding-a", "device-a", "New destination", core.RiskMedium, []core.Observation{{DeviceID: "device-a", Destination: "10.0.0.5", Protocol: "dns", Bytes: 5, Connections: 1, ObservedAt: time.Now()}}, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if err = target.store.Save(context.Background(), c); err != nil {
				t.Fatal(err)
			}
			server, _ := New(8080, time.Second, nil)
			server.RegisterChanges(target.store)
			for _, tc := range []struct {
				path    string
				code    int
				summary bool
			}{{"/api/changes?view=summary&risk=medium", 200, true}, {"/api/changes", 200, false}, {"/api/changes?view=invalid", 400, false}, {"/api/changes?view=summary&view=summary", 400, false}} {
				rec := httptest.NewRecorder()
				server.Router.ServeHTTP(rec, httptest.NewRequest("GET", tc.path, nil))
				if rec.Code != tc.code {
					t.Fatalf("%s: %d %s", tc.path, rec.Code, rec.Body.String())
				}
				if tc.code != 200 {
					continue
				}
				var got []changeResponse
				if err = json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				if len(got) != 1 || (len(got[0].Evidence) == 0) != tc.summary {
					t.Fatalf("wrong evidence view: %+v", got)
				}
			}
		})
	}
}
func TestActivitySummaryHTTPValidationAndTotals(t *testing.T) {
	ctx := context.Background()
	s := store.NewObservationMemoryStore()
	at := time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC)
	if err := s.SaveObservations(ctx, []core.Observation{{DeviceID: "device-a", Destination: "10.0.0.1", Protocol: "dns", Bytes: 100, Connections: 1, ObservedAt: at}}); err != nil {
		t.Fatal(err)
	}
	q := url.Values{"deviceId": {"device-a"}, "start": {at.Format(time.RFC3339)}, "end": {at.Add(time.Hour).Format(time.RFC3339)}}
	h := ActivitySummaryHandler(s)
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest("GET", "/api/observations/summary?"+q.Encode(), nil))
	var got core.ActivitySummary
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 200 || got.Bytes != 100 || got.Observations != 1 {
		t.Fatalf("%s %v", rec.Body.String(), err)
	}
	for _, tc := range []struct {
		method, path string
		status       int
	}{{"GET", "/api/observations/summary", 400}, {"POST", "/api/observations/summary?" + q.Encode(), 405}, {"GET", "/api/observations/summary?" + q.Encode() + "&unknown=x", 400}} {
		rec = httptest.NewRecorder()
		h(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != tc.status {
			t.Fatalf("%s %d", tc.path, rec.Code)
		}
	}
}

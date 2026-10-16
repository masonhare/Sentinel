package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func TestTriageRoundTripAndRejectedRequests(t *testing.T) {
	for _, target := range createTestChangeStores(t) {
		t.Run(target.name, func(t *testing.T) {
			s, _ := New(8080, time.Second, []string{"http://localhost:5173"})
			storage := target.store
			now := time.Now().UTC().Add(-time.Hour)
			c, err := core.NewBehavioralChange("change", "laptop", "spike", core.RiskMedium, []core.Observation{{DeviceID: "laptop", Destination: "example.net", Protocol: "https", Bytes: 100, Connections: 1, ObservedAt: now}}, now)
			if err != nil {
				t.Fatal(err)
			}
			if err := storage.Save(context.Background(), c); err != nil {
				t.Fatal(err)
			}
			s.RegisterChanges(storage)
			s.RegisterTriage(storage)
			for _, tc := range []struct {
				name, path, body, contentType string
				want                          int
			}{
				{"valid", "change", `{"status":"reviewing"}`, "application/json", 200},
				{"missing", "missing", `{"status":"reviewing"}`, "application/json", 404},
				{"invalid", "change", `{"status":"done"}`, "application/json", 400},
				{"detected", "change", `{"status":"detected"}`, "application/json", 400},
				{"missing status", "change", `{}`, "application/json", 400},
				{"null", "change", `null`, "application/json", 400},
				{"unknown field", "change", `{"status":"dismissed","risk":"low"}`, "application/json", 400},
				{"malformed", "change", `{`, "application/json", 400},
				{"extra JSON", "change", `{"status":"dismissed"} {}`, "application/json", 400},
				{"wrong type", "change", `{"status":2}`, "application/json", 400},
				{"media type", "change", `{"status":"dismissed"}`, "text/plain", 415},
				{"oversized", "change", `{"status":"` + strings.Repeat("x", 40000) + `"}`, "application/json", 413},
			} {
				t.Run(tc.name, func(t *testing.T) {
					before, _ := storage.Get(context.Background(), "change")
					r := httptest.NewRequest("PATCH", "/api/changes/"+tc.path, strings.NewReader(tc.body))
					r.Header.Set("Content-Type", tc.contentType)
					r.Header.Set("Origin", "http://localhost:5173")
					w := httptest.NewRecorder()
					s.Handler().ServeHTTP(w, r)
					if w.Code != tc.want || !json.Valid(w.Body.Bytes()) {
						t.Fatalf("status %d body %s", w.Code, w.Body.String())
					}
					after, _ := storage.Get(context.Background(), "change")
					if tc.want == 200 {
						var got changeResponse
						if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
							t.Fatal(err)
						}
						if got.Status != core.StatusReviewing || !got.UpdatedAt.After(c.UpdatedAt) || !got.CreatedAt.Equal(c.CreatedAt) {
							t.Fatal("incorrect update")
						}
						get := httptest.NewRecorder()
						s.Handler().ServeHTTP(get, httptest.NewRequest("GET", "/api/changes/change", nil))
						if get.Body.String() != w.Body.String() {
							t.Fatal("GET did not reflect saved PATCH")
						}
					} else if after.Status != before.Status || after.UpdatedAt != before.UpdatedAt {
						t.Fatal("rejected request mutated finding")
					}
				})
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			r := httptest.NewRequest("PATCH", "/api/changes/change", strings.NewReader(`{"status":"dismissed"}`)).WithContext(ctx)
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			s.Router.ServeHTTP(w, r)
			if w.Code != 503 {
				t.Fatalf("canceled: %d", w.Code)
			}
			got, _ := storage.Get(context.Background(), "change")
			if got.Status != core.StatusReviewing {
				t.Fatal("canceled update saved")
			}
		})
	}
}

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/explain"
	"project-sentinel/internal/store"
)

func TestExplanationUsesDetectionSnapshotAfterRetraining(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	b := core.BaselineSnapshot{DeviceID: "sensor", Version: "approved-original", LearnedFrom: now.Add(-time.Hour), LearnedUntil: now, BuiltAt: now, MeasurementWindow: time.Minute, NormalVolume: core.ByteRange{Max: 100}}
	c, err := core.NewBehavioralChange("new-destination-versioned", "sensor", "New destination recorded", core.RiskMedium, []core.Observation{{DeviceID: "sensor", Destination: "example.net", Protocol: "https", Bytes: 50, ObservedAt: now}}, now)
	if err != nil {
		t.Fatal(err)
	}
	c.DetectedBaseline = &b
	changes := store.NewChangeMemoryStore()
	if err := changes.Save(ctx, c); err != nil {
		t.Fatal(err)
	}
	current := b
	current.Version = "approved-replacement"
	current.NormalVolume.Max = 999999
	baselines := store.NewBaselineMemoryStore()
	if err := baselines.Save(ctx, current); err != nil {
		t.Fatal(err)
	}
	engine, _ := explain.New(explain.Config{})
	s, _ := New(8080, time.Second, nil)
	s.RegisterExplanations(changes, baselines, engine)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/changes/"+c.ID+"/explanation", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "approved-original") || strings.Contains(w.Body.String(), "999999") || strings.Contains(w.Body.String(), "may differ") {
		t.Fatalf("wrong historical context: %d %s", w.Code, w.Body.String())
	}
	prompt, err := explain.EvidencePrompt(c, &b)
	if err != nil || !strings.Contains(prompt, "detectionBaseline") || strings.Contains(prompt, "currentBaseline") {
		t.Fatalf("ambiguous provider context: %s %v", prompt, err)
	}
}

func TestExplanationAPIReadOnlyAndCurrentBaseline(t *testing.T) {
	for _, target := range createTestChangeStores(t) {
		t.Run(target.name, func(t *testing.T) {
			now := time.Now().UTC()
			c, err := core.NewBehavioralChange("new-device-recorded", "laptop", "New device: no baseline exists for this device.", core.RiskMedium, []core.Observation{{DeviceID: "laptop", Destination: "example.net", Protocol: "https", Bytes: 50, ObservedAt: now}}, now)
			if err != nil {
				t.Fatal(err)
			}
			c.Notes = "Private investigation notes"
			c.ReviewedBy = "Mason"
			if err := target.store.Save(context.Background(), c); err != nil {
				t.Fatal(err)
			}
			baselines := store.NewBaselineMemoryStore()
			engine, _ := explain.New(explain.Config{})
			s, _ := New(8080, time.Second, nil)
			s.RegisterChanges(target.store)
			s.RegisterTriage(target.store)
			s.RegisterExplanations(target.store, baselines, engine)
			request := func(method, path string) *httptest.ResponseRecorder {
				w := httptest.NewRecorder()
				s.Handler().ServeHTTP(w, httptest.NewRequest(method, path, nil))
				return w
			}
			get := request("GET", "/api/changes/new-device-recorded/explanation")
			var result explain.Result
			if get.Code != 200 || json.Unmarshal(get.Body.Bytes(), &result) != nil || result.Source != "template" || result.BaselineAvailable || strings.Contains(result.Text, c.Notes) {
				t.Fatal(get.Code, get.Body)
			}
			b := core.BaselineSnapshot{DeviceID: "laptop", LearnedFrom: now.Add(-time.Hour), LearnedUntil: now, BuiltAt: now, MeasurementWindow: time.Hour}
			if err := baselines.Save(context.Background(), b); err != nil {
				t.Fatal(err)
			}
			get = request("GET", "/api/changes/new-device-recorded/explanation")
			if get.Code != 200 || json.Unmarshal(get.Body.Bytes(), &result) != nil || !result.BaselineAvailable || !strings.Contains(result.Text, "available now") {
				t.Fatal(get.Body)
			}
			for _, tc := range []struct {
				method, path string
				code         int
			}{{"GET", "/api/changes/missing/explanation", 404}, {"POST", "/api/changes/new-device-recorded/explanation", 405}, {"HEAD", "/api/changes/new-device-recorded/explanation", 200}, {"GET", "/api/changes/new-device-recorded", 200}} {
				if got := request(tc.method, tc.path); got.Code != tc.code {
					t.Fatalf("%s %s: %d %s", tc.method, tc.path, got.Code, got.Body)
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			w := httptest.NewRecorder()
			r := httptest.NewRequest("GET", "/api/changes/new-device-recorded/explanation", nil).WithContext(ctx)
			s.Router.ServeHTTP(w, r)
			if w.Code != 503 {
				t.Fatal(w.Code, w.Body)
			}
			after, err := target.store.Get(context.Background(), c.ID)
			if err != nil || !reflect.DeepEqual(after, c) {
				t.Fatal("explanation modified finding", err)
			}
		})
	}
}

type failingExplanationBaseline struct{}

func (failingExplanationBaseline) GetCurrent(context.Context, string) (core.BaselineSnapshot, error) {
	return core.BaselineSnapshot{}, errors.New("private database error")
}

func TestExplanationAPIFallbackAndStorageErrors(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.Write([]byte("private provider diagnostic"))
	}))
	defer provider.Close()
	engine, err := explain.New(explain.Config{APIKey: "secret", Endpoint: provider.URL, Model: "test", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	memory := store.NewChangeMemoryStore()
	now := time.Now().UTC()
	c, err := core.NewBehavioralChange("finding", "device", "Recorded change", core.RiskMedium, []core.Observation{{DeviceID: "device", Destination: "example.net", Protocol: "https", ObservedAt: now}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := memory.Save(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	s, _ := New(8080, time.Second, nil)
	s.RegisterExplanations(memory, nil, engine)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/changes/finding/explanation", nil))
	var result explain.Result
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || !result.Fallback || result.Source != "template" || strings.Contains(w.Body.String(), "private provider") {
		t.Fatal(w.Code, w.Body)
	}
	broken, _ := New(8080, time.Second, nil)
	broken.RegisterExplanations(memory, failingExplanationBaseline{}, engine)
	w = httptest.NewRecorder()
	broken.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/changes/finding/explanation", nil))
	if w.Code != 500 || strings.Contains(w.Body.String(), "private database") {
		t.Fatal(w.Code, w.Body)
	}
}

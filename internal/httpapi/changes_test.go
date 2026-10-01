package httpapi

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
)

func TestChangesListFiltersAndDetail(t *testing.T) {
	s, _ := New(8080, time.Second, nil)
	storage := store.NewChangeStore()
	now := time.Date(2026, 9, 30, 9, 0, 0, 0, time.FixedZone("offset", 3600))
	for _, c := range []core.BehavioralChange{
		{ID: "b", DeviceID: "laptop", Summary: "spike", Risk: core.RiskMedium, Status: core.StatusDetected, CreatedAt: now, UpdatedAt: now},
		{ID: "a", DeviceID: "camera", Summary: "destination", Risk: core.RiskHigh, Status: core.StatusReviewing, CreatedAt: now, UpdatedAt: now},
	} {
		c.Evidence = []core.Observation{{DeviceID: c.DeviceID, Destination: "example.net", Protocol: "https", Bytes: 42, Connections: 2, ObservedAt: now}}
		if err := storage.Save(c); err != nil {
			t.Fatal(err)
		}
	}
	s.RegisterChanges(storage)
	for _, tc := range []struct {
		query string
		ids   []string
	}{
		{"", []string{"a", "b"}},
		{"?deviceId=laptop", []string{"b"}},
		{"?risk=high", []string{"a"}},
		{"?status=reviewing", []string{"a"}},
		{"?deviceId=camera&risk=high&status=reviewing", []string{"a"}},
		{"?deviceId=laptop&risk=high", []string{}},
		{"?deviceId=missing", []string{}},
	} {
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/changes"+tc.query, nil))
		if w.Code != 200 {
			t.Fatalf("%s: %d", tc.query, w.Code)
		}
		var result []changeResponse
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result == nil {
			t.Fatal("empty result must be []")
		}
		ids := make([]string, 0, len(result))
		for _, c := range result {
			ids = append(ids, c.ID)
		}
		if !reflect.DeepEqual(ids, tc.ids) {
			t.Fatalf("%s: %v", tc.query, ids)
		}
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/changes/b", nil))
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/json" {
		t.Fatal("invalid detail response")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"id", "deviceId", "summary", "evidence", "risk", "status", "createdAt", "updatedAt"} {
		if fields[key] == nil {
			t.Fatalf("missing %s", key)
		}
	}
	if len(fields) != 8 {
		t.Fatalf("unexpected fields: %v", fields)
	}
	var detail changeResponse
	if err := json.Unmarshal(w.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	original, _ := storage.Get("b")
	if !reflect.DeepEqual(detail, changeJSON(original)) {
		t.Fatal("incorrect detail or evidence")
	}
	if detail.CreatedAt.Location() != time.UTC || detail.Evidence[0].ObservedAt.Location() != time.UTC {
		t.Fatal("timestamps not UTC")
	}
	var evidence []map[string]json.RawMessage
	if err := json.Unmarshal(fields["evidence"], &evidence); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"deviceId", "destination", "protocol", "bytes", "connections", "observedAt"} {
		if evidence[0][key] == nil {
			t.Fatalf("missing evidence %s", key)
		}
	}
}

func TestChangesErrorsAndEmptyStore(t *testing.T) {
	s, _ := New(8080, time.Second, nil)
	s.RegisterChanges(store.NewChangeStore())
	for _, tc := range []struct {
		method, path string
		code         int
	}{
		{"GET", "/api/changes", 200},
		{"GET", "/api/changes/missing", 404},
		{"GET", "/api/changes?risk=urgent", 400},
		{"GET", "/api/changes?status=done", 400},
		{"GET", "/api/changes?deviceId=", 400},
		{"GET", "/api/changes?risk=low&risk=high", 400},
		{"GET", "/api/changes?unknown=x", 400},
		{"POST", "/api/changes", 405},
		{"PATCH", "/api/changes/missing", 405},
	} {
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.code {
			t.Fatalf("%s %s: %d", tc.method, tc.path, w.Code)
		}
		if !json.Valid(w.Body.Bytes()) {
			t.Fatal("non-JSON response")
		}
		if tc.path == "/api/changes" && tc.code == 200 && w.Body.String() != "[]\n" {
			t.Fatal("empty list not []")
		}
	}
}

type failingChangeReader struct{}

func (failingChangeReader) List() []core.BehavioralChange { return nil }
func (failingChangeReader) Get(string) (core.BehavioralChange, error) {
	return core.BehavioralChange{}, errors.New("private database error")
}
func TestChangesStoreFailure(t *testing.T) {
	s, _ := New(8080, time.Second, nil)
	s.RegisterChanges(failingChangeReader{})
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/changes/id", nil))
	if w.Code != 500 || w.Body.String() != "{\"error\":\"unable to retrieve behavioral change\"}\n" {
		t.Fatalf("error response: %d %s", w.Code, w.Body.String())
	}
}

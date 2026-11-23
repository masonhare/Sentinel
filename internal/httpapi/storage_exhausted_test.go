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

	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
)

type failingChangeStore struct {
	*store.ChangeMemoryStore
	err error
}

func (s *failingChangeStore) UpdateStatus(ctx context.Context, id string, status core.ChangeStatus, now time.Time) (core.BehavioralChange, error) {
	return core.BehavioralChange{}, s.err
}

func (s *failingChangeStore) UpdateReview(ctx context.Context, id string, update core.ReviewUpdate, now time.Time) (core.BehavioralChange, error) {
	return core.BehavioralChange{}, s.err
}

func TestStorageExhausted_HTTP507(t *testing.T) {
	diskFullErr := errors.New("database or disk is full: sqlite_full")

	t.Run("NetworkReset returns 507 Insufficient Storage on disk full", func(t *testing.T) {
		s, _ := New(8080, time.Second, []string{"http://localhost:5173"})
		s.RegisterNetworkReset(func(ctx context.Context, cutoff time.Time) (time.Time, error) {
			return time.Time{}, diskFullErr
		}, true)

		req := httptest.NewRequest("POST", "http://localhost:5173/api/network/reset", strings.NewReader(`{"confirmation":"RESET NETWORK"}`))
		req.RemoteAddr = "127.0.0.1:5000"
		req.Header.Set("Origin", "http://localhost:5173")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Sentinel-Reset", "network")
		w := httptest.NewRecorder()

		s.Handler().ServeHTTP(w, req)
		if w.Code != http.StatusInsufficientStorage {
			t.Fatalf("expected status 507 Insufficient Storage, got %d: %s", w.Code, w.Body.String())
		}

		var resp map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("expected valid JSON response: %v", err)
		}
		if !strings.Contains(resp["error"], "insufficient storage") {
			t.Errorf("expected error message to contain 'insufficient storage', got %q", resp["error"])
		}
	})

	t.Run("Triage mutation returns 507 Insufficient Storage on disk full", func(t *testing.T) {
		s, _ := New(8080, time.Second, []string{"http://localhost:5173"})
		memStore := store.NewChangeMemoryStore()
		now := time.Now().UTC()
		c, err := core.NewBehavioralChange("change-1", "laptop", "spike", core.RiskMedium, []core.Observation{{DeviceID: "laptop", Destination: "example.net", Protocol: "https", Bytes: 100, Connections: 1, ObservedAt: now}}, now)
		if err != nil {
			t.Fatal(err)
		}
		if err := memStore.Save(context.Background(), c); err != nil {
			t.Fatal(err)
		}

		fStore := &failingChangeStore{ChangeMemoryStore: memStore, err: diskFullErr}
		s.RegisterChanges(fStore)
		s.RegisterTriage(fStore)

		req := httptest.NewRequest("PATCH", "/api/changes/change-1", strings.NewReader(`{"status":"reviewing"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://localhost:5173")
		w := httptest.NewRecorder()

		s.Handler().ServeHTTP(w, req)
		if w.Code != http.StatusInsufficientStorage {
			t.Fatalf("expected status 507 Insufficient Storage, got %d: %s", w.Code, w.Body.String())
		}

		var resp map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("expected valid JSON response: %v", err)
		}
		if !strings.Contains(resp["error"], "insufficient storage") {
			t.Errorf("expected error message to contain 'insufficient storage', got %q", resp["error"])
		}
	})

	t.Run("Learning failure helper returns 507 on disk full", func(t *testing.T) {
		w := httptest.NewRecorder()
		learningFailure(w, diskFullErr)
		if w.Code != http.StatusInsufficientStorage {
			t.Fatalf("expected status 507, got %d: %s", w.Code, w.Body.String())
		}
		var resp map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("expected valid JSON response: %v", err)
		}
		if !strings.Contains(resp["error"], "insufficient storage") {
			t.Errorf("expected error message to contain 'insufficient storage', got %q", resp["error"])
		}
	})
}

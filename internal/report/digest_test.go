package report

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestDigestScheduleRestartRetryAndDeduplication(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC)
	interval := 7 * 24 * time.Hour
	var calls atomic.Int32
	var reject atomic.Bool
	reject.Store(true)
	var firstID string
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body struct {
			ID      string  `json:"id"`
			Summary Summary `json:"summary"`
			HTML    string  `json:"html"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.HTML == "" || body.ID != r.Header.Get("Idempotency-Key") || !body.Summary.End.Equal(now.Add(interval)) {
			t.Error("invalid digest")
		}
		if firstID == "" {
			firstID = body.ID
		} else if body.ID != firstID {
			t.Error("retry changed idempotency key")
		}
		if reject.Load() {
			w.WriteHeader(500)
		} else {
			w.WriteHeader(204)
		}
	}))
	defer receiver.Close()
	generate := func(_ context.Context, a, b, n time.Time) (Summary, error) {
		if b.Sub(a) != interval {
			t.Fatal("wrong report window")
		}
		return Summary{SchemaVersion: 1, Start: a, End: b, GeneratedAt: n}, nil
	}
	path := filepath.Join(t.TempDir(), "digest.db")
	d, err := NewDigest(ctx, path, receiver.URL, interval, generate, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = d.Tick(ctx, now); err != nil || calls.Load() != 0 {
		t.Fatal("delivered before due", err)
	}
	d.Close()
	d, err = NewDigest(ctx, path, receiver.URL, interval, generate, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	due := now.Add(interval)
	if err = d.Tick(ctx, due); err == nil || calls.Load() != 1 {
		t.Fatal("failed delivery not reported")
	}
	state, _ := d.Status(ctx)
	if state.Failures != 1 || state.LastError == "" || !state.LastSent.IsZero() {
		t.Fatal(state)
	}
	reject.Store(false)
	d.Tick(ctx, due.Add(time.Minute))
	if calls.Load() != 1 {
		t.Fatal("ignored retry delay")
	}
	if err = d.Tick(ctx, due.Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	state, _ = d.Status(ctx)
	if state.LastSent.IsZero() || state.LastError != "" || calls.Load() != 2 {
		t.Fatal(state)
	}
	if err = d.Tick(ctx, due.Add(16*time.Minute)); err != nil || calls.Load() != 2 {
		t.Fatal("duplicate delivery", err)
	}
}

func TestDigestDisabledAndRedirectRejected(t *testing.T) {
	ctx := context.Background()
	if d, err := NewDigest(ctx, "", "", 0, nil, time.Now()); err != nil || d != nil {
		t.Fatal(d, err)
	}
	for _, u := range []string{"file:///tmp/report", "https://user:secret@example.com/hook", "not-a-url"} {
		if ValidateDigest(u, time.Hour) == nil {
			t.Fatal("accepted invalid endpoint")
		}
	}
	var targetCalls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { targetCalls.Add(1) }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 307) }))
	defer redirect.Close()
	now := time.Now().UTC()
	d, err := NewDigest(ctx, "", redirect.URL, time.Minute, func(context.Context, time.Time, time.Time, time.Time) (Summary, error) { return Summary{}, nil }, now)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err = d.Tick(ctx, now.Add(time.Minute)); err == nil || targetCalls.Load() != 0 {
		t.Fatal("redirect followed", err)
	}
	c, cancel := context.WithCancel(ctx)
	cancel()
	if err = d.Tick(c, now.Add(time.Hour)); err == nil {
		t.Fatal("cancellation ignored")
	}
}

func TestDigestLeasePreventsConcurrentDelivery(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(204) }))
	defer receiver.Close()
	generate := func(context.Context, time.Time, time.Time, time.Time) (Summary, error) {
		close(entered)
		<-release
		return Summary{}, nil
	}
	path := filepath.Join(t.TempDir(), "lease.db")
	first, err := NewDigest(ctx, path, receiver.URL, time.Minute, generate, now)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := NewDigest(ctx, path, receiver.URL, time.Minute, generate, now)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	done := make(chan error, 1)
	go func() { done <- first.Tick(ctx, now.Add(time.Minute)) }()
	select {
	case <-entered:
	case err := <-done:
		t.Fatal("first worker did not claim delivery", err)
	case <-time.After(5 * time.Second):
		t.Fatal("worker timed out")
	}
	err = second.Tick(ctx, now.Add(time.Minute))
	close(release)
	firstErr := <-done
	if err != nil || firstErr != nil || calls.Load() != 1 {
		t.Fatal("concurrent send", err, firstErr, calls.Load())
	}
}

package store

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func TestReviewUpdatesAndIsolation(t *testing.T) {
	s := NewChangeStore()
	now := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)
	original := newChange(t, "change", now)
	if err := s.Save(original); err != nil {
		t.Fatal(err)
	}
	for _, status := range []core.ChangeStatus{core.StatusReviewing, core.StatusExplained, core.StatusReviewing, core.StatusDismissed} {
		before, _ := s.Get("change")
		got, err := s.UpdateStatus(context.Background(), "change", status, now.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != status || !got.UpdatedAt.After(before.UpdatedAt) || got.UpdatedAt.Location() != time.UTC {
			t.Fatal("incorrect status/audit time", got)
		}
		want := original
		want.Status, want.UpdatedAt = got.Status, got.UpdatedAt
		if !reflect.DeepEqual(got, want) {
			t.Fatal("modified non-review fields")
		}
		got.Evidence[0].Bytes = -1
		stored, _ := s.Get("change")
		if stored.Evidence[0].Bytes != original.Evidence[0].Bytes {
			t.Fatal("evidence alias")
		}
		again, err := s.UpdateStatus(context.Background(), "change", status, now.Add(2*time.Hour))
		if err != nil || !reflect.DeepEqual(stored, again) {
			t.Fatal("same status changed audit time")
		}
	}
}

func TestReviewRejectsInvalidAndCanceledUpdates(t *testing.T) {
	s := NewChangeStore()
	original := newChange(t, "change", time.Now().UTC())
	if err := s.Save(original); err != nil {
		t.Fatal(err)
	}
	for _, status := range []core.ChangeStatus{"", core.StatusDetected, "done"} {
		if _, err := s.UpdateStatus(context.Background(), "change", status, time.Now()); !errors.Is(err, ErrInvalidReviewStatus) {
			t.Fatal(err)
		}
	}
	if _, err := s.UpdateStatus(context.Background(), "missing", core.StatusReviewing, time.Now()); !errors.Is(err, ErrChangeNotFound) {
		t.Fatal(err)
	}
	if _, err := s.UpdateStatus(context.Background(), "change", core.StatusReviewing, time.Time{}); err == nil {
		t.Fatal("accepted missing timestamp")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.UpdateStatus(ctx, "change", core.StatusReviewing, time.Now()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	got, _ := s.Get("change")
	if !reflect.DeepEqual(got, original) {
		t.Fatal("failed update mutated store")
	}
}

func TestConcurrentReviewUpdates(t *testing.T) {
	s := NewChangeStore()
	original := newChange(t, "change", time.Now().UTC())
	if err := s.Save(original); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			status := []core.ChangeStatus{core.StatusReviewing, core.StatusExplained, core.StatusDismissed}[i%3]
			if _, err := s.UpdateStatus(context.Background(), "change", status, time.Now()); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	got, _ := s.Get("change")
	if !got.UpdatedAt.After(original.UpdatedAt) || !reflect.DeepEqual(got.Evidence, original.Evidence) || got.CreatedAt != original.CreatedAt {
		t.Fatal("concurrent update damaged record")
	}
}

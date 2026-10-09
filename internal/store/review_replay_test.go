package store

import (
	"context"
	"project-sentinel/internal/core"
	"sync"
	"testing"
	"time"
)

func TestDetectionSavePreservesConcurrentReview(t *testing.T) {
	for _, mode := range []string{"memory", "sqlite"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			var s core.ChangeStore = NewChangeMemoryStore()
			if mode == "sqlite" {
				s = newTestSQLiteChangeStore(t)
			}
			original := newTestChange(t, "replayed", time.Date(2026, 9, 22, 10, 0, 0, 0, time.UTC))
			if err := s.Save(ctx, original); err != nil {
				t.Fatal(err)
			}
			replay := original
			replay.Summary = "refreshed evidence"
			reviewTime := original.UpdatedAt.Add(time.Hour)
			var wg sync.WaitGroup
			for i := 0; i < 20; i++ {
				wg.Add(2)
				go func() {
					defer wg.Done()
					if err := s.Save(ctx, replay); err != nil {
						t.Error(err)
					}
				}()
				go func() {
					defer wg.Done()
					if _, err := s.UpdateStatus(ctx, original.ID, core.StatusExplained, reviewTime); err != nil {
						t.Error(err)
					}
				}()
			}
			wg.Wait()
			got, err := s.Get(ctx, original.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != core.StatusExplained || !got.UpdatedAt.Equal(reviewTime) || !got.CreatedAt.Equal(original.CreatedAt) {
				t.Fatalf("review overwritten: %+v", got)
			}
			if got.Summary != replay.Summary {
				t.Fatal("detection details did not refresh")
			}
			// Reviewing again must still be an explicit supported operator action.
			if _, err := s.UpdateStatus(ctx, original.ID, core.StatusReviewing, reviewTime.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			fresh := original
			fresh.ID = "new-finding"
			if err := s.Save(ctx, fresh); err != nil {
				t.Fatal(err)
			}
			got, err = s.Get(ctx, fresh.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != core.StatusDetected {
				t.Fatalf("new finding should be detected: %s", got.Status)
			}
		})
	}
}

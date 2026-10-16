package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func TestReviewAnnotations(t *testing.T) {
	ctx := context.Background()
	for name, storage := range map[string]core.ChangeStore{"memory": NewChangeMemoryStore(), "sqlite": newTestSQLiteChangeStore(t)} {
		t.Run(name, func(t *testing.T) {
			original := newTestChange(t, "annotated", time.Now().UTC())
			if err := storage.Save(ctx, original); err != nil {
				t.Fatal(err)
			}
			notes, reviewer := "Expected software update", "Mason"
			got, err := storage.UpdateReview(ctx, original.ID, core.ReviewUpdate{Notes: &notes, ReviewedBy: &reviewer}, original.UpdatedAt.Add(time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != original.Status || got.Notes != notes || got.ReviewedBy != reviewer || got.NotesUpdatedAt.IsZero() || !reflect.DeepEqual(got.Evidence, original.Evidence) {
				t.Fatalf("incorrect annotation: %+v", got)
			}
			again, err := storage.UpdateReview(ctx, original.ID, core.ReviewUpdate{Notes: &notes}, time.Now())
			if err != nil || !again.UpdatedAt.Equal(got.UpdatedAt) {
				t.Fatal("identical notes changed audit time", err)
			}
			if err := storage.Save(ctx, original); err != nil {
				t.Fatal(err)
			}
			replay, err := storage.Get(ctx, original.ID)
			if err != nil || replay.Notes != notes || replay.NotesUpdatedAt != got.NotesUpdatedAt || replay.UpdatedAt != got.UpdatedAt {
				t.Fatal("replay lost annotations", err)
			}
			status := core.StatusExplained
			got, err = storage.UpdateReview(ctx, original.ID, core.ReviewUpdate{Status: &status}, time.Now())
			if err != nil || got.Notes != notes || got.NotesUpdatedAt != replay.NotesUpdatedAt {
				t.Fatal("status update lost notes", err)
			}
			empty := ""
			got, err = storage.UpdateReview(ctx, original.ID, core.ReviewUpdate{Notes: &empty}, time.Now())
			if err != nil || got.Notes != "" || got.ReviewedBy != reviewer || got.Status != status || !got.NotesUpdatedAt.After(replay.NotesUpdatedAt) {
				t.Fatal("clearing notes failed", err)
			}
			before := got
			long := strings.Repeat("界", core.MaxNotesLength+1)
			_, err = storage.UpdateReview(ctx, original.ID, core.ReviewUpdate{Notes: &long}, time.Now())
			if !errors.Is(err, core.ErrInvalidReviewUpdate) {
				t.Fatal("accepted excessive notes", err)
			}
			longReviewer := strings.Repeat("x", core.MaxReviewedByLength+1)
			if _, err := storage.UpdateReview(ctx, original.ID, core.ReviewUpdate{ReviewedBy: &longReviewer}, time.Now()); !errors.Is(err, core.ErrInvalidReviewUpdate) {
				t.Fatal(err)
			}
			canceled, cancel := context.WithCancel(ctx)
			cancel()
			if _, err := storage.UpdateReview(canceled, original.ID, core.ReviewUpdate{Notes: &notes}, time.Now()); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			after, _ := storage.Get(ctx, original.ID)
			if !reflect.DeepEqual(before, after) {
				t.Fatal("invalid update mutated finding")
			}
		})
	}
}

func TestConcurrentNotesAndStatus(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "concurrent.db")
	first, err := OpenSQLiteChangeStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := OpenSQLiteChangeStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	memory := NewChangeMemoryStore()
	for _, pair := range []struct {
		name string
		a, b core.ChangeStore
	}{{"memory", memory, memory}, {"sqlite independent connections", first, second}} {
		t.Run(pair.name, func(t *testing.T) {
			for i := 0; i < 20; i++ {
				c := newTestChange(t, "parallel", time.Now())
				// Use a new identifier for each iteration so each field changes independently.
				c.ID = time.Now().Format("150405.000000000")
				if err := pair.a.Save(ctx, c); err != nil {
					t.Fatal(err)
				}
				notes, status := "investigated", core.StatusExplained
				var wg sync.WaitGroup
				wg.Add(2)
				errs := make(chan error, 2)
				go func() {
					defer wg.Done()
					_, err := pair.a.UpdateReview(ctx, c.ID, core.ReviewUpdate{Notes: &notes}, time.Now())
					errs <- err
				}()
				go func() { defer wg.Done(); _, err := pair.b.UpdateStatus(ctx, c.ID, status, time.Now()); errs <- err }()
				wg.Wait()
				close(errs)
				for err := range errs {
					if err != nil {
						t.Fatal(err)
					}
				}
				got, err := pair.a.Get(ctx, c.ID)
				if err != nil || got.Notes != notes || got.Status != status || !reflect.DeepEqual(got.Evidence, c.Evidence) {
					t.Fatalf("lost concurrent edit: %+v %v", got, err)
				}
			}
		})
	}
}

func TestAnnotationMigrationAndReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE behavioral_changes (id TEXT PRIMARY KEY NOT NULL, device_id TEXT NOT NULL, summary TEXT NOT NULL, risk TEXT NOT NULL, status TEXT NOT NULL, created_at_unix_nano INTEGER NOT NULL, updated_at_unix_nano INTEGER NOT NULL, evidence_json TEXT NOT NULL)`)
	if err != nil {
		t.Fatal(err)
	}
	c := newTestChange(t, "legacy", time.Now().UTC())
	evidence, _ := json.Marshal(c.Evidence)
	_, err = db.Exec(`INSERT INTO behavioral_changes VALUES (?,?,?,?,?,?,?,?)`, c.ID, c.DeviceID, c.Summary, c.Risk, c.Status, c.CreatedAt.UnixNano(), c.UpdatedAt.UnixNano(), string(evidence))
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, err := OpenSQLiteChangeStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, c.ID)
	if err != nil || !reflect.DeepEqual(got, c) {
		t.Fatalf("migration changed record: %+v %v", got, err)
	}
	notes, reviewer, status := "Known backup traffic", "operator", core.StatusExplained
	want, err := s.UpdateReview(ctx, c.ID, core.ReviewUpdate{Notes: &notes, ReviewedBy: &reviewer, Status: &status}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = OpenSQLiteChangeStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err = s.Get(ctx, c.ID)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("reopen lost annotations", err)
	}
	list, err := s.List(ctx)
	if err != nil || len(list) != 1 || !reflect.DeepEqual(list[0], want) {
		t.Fatal("list lost annotations", err)
	}
}

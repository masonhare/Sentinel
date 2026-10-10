package baseline_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"project-sentinel/internal/baseline"
	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
)

var trainingStart = time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)

func trainingRequest() baseline.TrainingRequest {
	return baseline.TrainingRequest{Start: trainingStart, End: trainingStart.Add(3 * time.Hour), MeasurementWindow: time.Hour}
}
func sample(id string, offset time.Duration, n int64) core.Observation {
	return core.Observation{DeviceID: id, Destination: "example.net", Protocol: "https", Bytes: n, Connections: 1, ObservedAt: trainingStart.Add(offset)}
}

func TestTrainStoredBaselines(t *testing.T) {
	for _, mode := range []string{"memory", "sqlite"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			var observations core.ObservationStore = store.NewObservationMemoryStore()
			var snapshots core.BaselineStore = store.NewBaselineMemoryStore()
			path := filepath.Join(t.TempDir(), "training.db")
			if mode == "sqlite" {
				db, err := store.OpenSQLiteObservationStore(ctx, path)
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				observations = db
				b, err := store.OpenSQLiteBaselineStore(ctx, path)
				if err != nil {
					t.Fatal(err)
				}
				snapshots = b
			}
			if err := observations.SaveObservations(ctx, []core.Observation{sample("a", 0, 10), sample("a", time.Minute, 20), sample("a", 2*time.Hour, 50), sample("a", 3*time.Hour, 999), sample("b", time.Hour, 40), sample("old", -time.Hour, 1)}); err != nil {
				t.Fatal(err)
			}
			request := trainingRequest()
			report, err := baseline.Train(ctx, observations, snapshots, request, request.End)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(report.Trained, []string{"a", "b"}) || len(report.Skipped) != 1 || report.Skipped[0].DeviceID != "old" || !report.Start.Equal(request.Start) || !report.End.Equal(request.End) {
				t.Fatalf("bad report: %+v", report)
			}
			if mode == "sqlite" {
				snapshots.(*store.SQLiteBaselineStore).Close()
				b, err := store.OpenSQLiteBaselineStore(ctx, path)
				if err != nil {
					t.Fatal(err)
				}
				defer b.Close()
				snapshots = b
			}
			saved, err := snapshots.GetCurrent(ctx, "a")
			if err != nil {
				t.Fatal(err)
			}
			if saved.NormalVolume.Min != 30 || saved.NormalVolume.Max != 50 || saved.MeasurementWindow != time.Hour {
				t.Fatalf("incorrect hourly ranges or included end boundary: %+v", saved)
			}
			// Refresh one device with a narrower source window, preserving the other.
			previousB, _ := snapshots.GetCurrent(ctx, "b")
			request.DeviceID = "a"
			request.End = trainingStart.Add(time.Hour)
			report, err = baseline.Train(ctx, observations, snapshots, request, trainingStart.Add(4*time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			refreshed, _ := snapshots.GetCurrent(ctx, "a")
			unchangedB, _ := snapshots.GetCurrent(ctx, "b")
			if !reflect.DeepEqual(report.Trained, []string{"a"}) || refreshed.NormalVolume.Max != 30 || !reflect.DeepEqual(previousB, unchangedB) {
				t.Fatal("per-device replacement failed")
			}
			request.DeviceID = "missing"
			report, err = baseline.Train(ctx, observations, snapshots, request, request.End)
			if err != nil || len(report.Skipped) != 1 || len(report.Trained) != 0 {
				t.Fatalf("empty selection: %+v %v", report, err)
			}
		})
	}
}

type corruptSource struct{ core.ObservationStore }

func (s corruptSource) ListObservations(ctx context.Context, id string, start, end time.Time) ([]core.Observation, error) {
	obs, err := s.ObservationStore.ListObservations(ctx, id, start, end)
	if id == "bad" && len(obs) > 0 {
		obs[0].Bytes = -1
	}
	return obs, err
}
func TestTrainingRejectsInvalidDeviceWithoutReplacingSnapshot(t *testing.T) {
	ctx := context.Background()
	observations := store.NewObservationMemoryStore()
	snapshots := store.NewBaselineMemoryStore()
	request := trainingRequest()
	if err := observations.SaveObservations(ctx, []core.Observation{sample("bad", 0, 10), sample("good", 0, 20)}); err != nil {
		t.Fatal(err)
	}
	if _, err := baseline.Train(ctx, observations, snapshots, request, request.End); err != nil {
		t.Fatal(err)
	}
	previous, _ := snapshots.GetCurrent(ctx, "bad")
	report, err := baseline.Train(ctx, corruptSource{observations}, snapshots, request, request.End.Add(time.Hour))
	if err == nil || len(report.Errors) != 1 || report.Errors[0].DeviceID != "bad" || !reflect.DeepEqual(report.Trained, []string{"good"}) {
		t.Fatalf("invalid device report: %+v %v", report, err)
	}
	after, _ := snapshots.GetCurrent(ctx, "bad")
	if !reflect.DeepEqual(previous, after) {
		t.Fatal("invalid device replaced baseline")
	}
}

type cancelSource struct {
	core.ObservationStore
	cancel context.CancelFunc
}

func (s cancelSource) ListObservations(ctx context.Context, id string, start, end time.Time) ([]core.Observation, error) {
	obs, err := s.ObservationStore.ListObservations(ctx, id, start, end)
	s.cancel()
	return obs, err
}
func TestTrainingValidationAndCancellation(t *testing.T) {
	observations := store.NewObservationMemoryStore()
	snapshots := store.NewBaselineMemoryStore()
	request := trainingRequest()
	for _, invalid := range []baseline.TrainingRequest{{}, {Start: request.End, End: request.Start, MeasurementWindow: time.Hour}, {Start: request.Start, End: request.End}, {Start: request.Start.Add(time.Minute), End: request.End, MeasurementWindow: time.Hour}} {
		report, err := baseline.Train(context.Background(), observations, snapshots, invalid, request.End)
		if err == nil || len(report.Errors) == 0 {
			t.Fatal("invalid request accepted")
		}
	}
	report, err := baseline.Train(context.Background(), observations, snapshots, request, request.End)
	if err != nil || len(report.Trained) != 0 {
		t.Fatal("empty store should produce empty report")
	}
	if err := observations.SaveObservations(context.Background(), []core.Observation{sample("a", 0, 10)}); err != nil {
		t.Fatal(err)
	}
	for _, before := range []bool{true, false} {
		ctx, cancel := context.WithCancel(context.Background())
		if before {
			cancel()
		}
		_, err := baseline.Train(ctx, cancelSource{observations, cancel}, snapshots, request, request.End)
		cancel()
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
		if _, err := snapshots.GetCurrent(context.Background(), "a"); !errors.Is(err, core.ErrBaselineNotFound) {
			t.Fatal("canceled training saved baseline")
		}
	}
}

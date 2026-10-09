package app_test

import (
	"context"
	"io"
	"path/filepath"
	"testing"
	"time"

	"project-sentinel/internal/app"
	"project-sentinel/internal/core"
)

func TestFixtureReplayPreservesReview(t *testing.T) {
	for _, mode := range []string{"memory", "sqlite"} {
		for _, status := range []core.ChangeStatus{core.StatusReviewing, core.StatusExplained, core.StatusDismissed} {
			t.Run(mode+"/"+string(status), func(t *testing.T) {
				ctx := context.Background()
				cfg := testConfig()
				cfg.CollectorSource = "fixture"
				cfg.FixtureScenario = "volume-spike"
				if mode == "sqlite" {
					cfg.DatabasePath = filepath.Join(t.TempDir(), "review.db")
				}
				service, err := app.New(cfg)
				if err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := service.Close(); err != nil {
						t.Error(err)
					}
				}()
				if err := service.Run(ctx, io.Discard); err != nil {
					t.Fatal(err)
				}
				findings, err := service.ChangeStore().List(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if len(findings) != 1 {
					t.Fatalf("want one finding, got %d", len(findings))
				}
				reviewed, err := service.ChangeStore().UpdateStatus(ctx, findings[0].ID, status, time.Now().UTC())
				if err != nil {
					t.Fatal(err)
				}
				if mode == "sqlite" {
					if err := service.Close(); err != nil {
						t.Fatal(err)
					}
					reopened, err := app.New(cfg)
					if err != nil {
						t.Fatal(err)
					}
					service = reopened
				}
				// Real startup replay, then another scheduled/manual cycle of the same data.
				for i := 0; i < 2; i++ {
					if err := service.Run(ctx, io.Discard); err != nil {
						t.Fatal(err)
					}
					got, err := service.ChangeStore().Get(ctx, reviewed.ID)
					if err != nil {
						t.Fatal(err)
					}
					if got.Status != reviewed.Status || !got.UpdatedAt.Equal(reviewed.UpdatedAt) || !got.CreatedAt.Equal(reviewed.CreatedAt) {
						t.Fatalf("replay reset review: got %s updated %s; want %s updated %s", got.Status, got.UpdatedAt, reviewed.Status, reviewed.UpdatedAt)
					}
					all, err := service.ChangeStore().List(ctx)
					if err != nil {
						t.Fatal(err)
					}
					if len(all) != 1 {
						t.Fatalf("replay duplicated finding: %d", len(all))
					}
				}
			})
		}
	}
}

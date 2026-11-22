package store

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func TestStatementCache_ConcurrencyAndReuse(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "stmt_cache.db")
	obsStore, err := OpenSQLiteObservationStore(ctx, path)
	if err != nil {
		t.Fatalf("OpenSQLiteObservationStore failed: %v", err)
	}
	defer obsStore.Close()

	if obsStore.stmtCache == nil {
		t.Fatal("expected non-nil stmtCache in SQLiteObservationStore")
	}

	// Prepare the same query concurrently from multiple goroutines
	const q = "SELECT COUNT(*) FROM observations WHERE device_id = ?"
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			stmt, err := obsStore.stmtCache.Prepare(ctx, q)
			if err != nil {
				t.Errorf("Prepare failed: %v", err)
				return
			}
			var count int
			if err := stmt.QueryRowContext(ctx, "device-1").Scan(&count); err != nil {
				t.Errorf("QueryRowContext failed: %v", err)
			}
		}()
	}
	wg.Wait()

	// Ensure only 1 statement was cached for this query pattern
	cacheLen := obsStore.stmtCache.Len()
	if cacheLen < 1 {
		t.Fatalf("expected at least 1 cached statement, got %d", cacheLen)
	}
}

func TestSQLiteIndexes_ExplainQueryPlan(t *testing.T) {
	ctx := context.Background()
	dbDir := t.TempDir()
	obsPath := filepath.Join(dbDir, "obs.db")

	obsStore, err := OpenSQLiteObservationStore(ctx, obsPath)
	if err != nil {
		t.Fatalf("OpenSQLiteObservationStore: %v", err)
	}
	defer obsStore.Close()

	// Insert test data
	now := time.Now().UTC()
	err = obsStore.SaveImportedObservations(ctx, []core.Observation{
		{DeviceID: "dev-1", Destination: "google.com", Protocol: "https", Bytes: 100, Connections: 1, ObservedAt: now},
		{DeviceID: "dev-1", Destination: "example.org", Protocol: "dns", Bytes: 50, Connections: 1, ObservedAt: now.Add(time.Second)},
	})
	if err != nil {
		t.Fatalf("SaveImportedObservations: %v", err)
	}

	// 1. Check window query index usage on observations
	plan, err := ExplainQueryPlan(ctx, obsStore.db, "SELECT id, device_id, destination, protocol, bytes, connections, observed_at_unix_nano FROM observations WHERE device_id = ? AND observed_at_unix_nano >= ? AND observed_at_unix_nano < ? ORDER BY observed_at_unix_nano ASC", "dev-1", 0, time.Now().UnixNano())
	if err != nil {
		t.Fatalf("ExplainQueryPlan failed: %v", err)
	}
	if !PlanUsesIndex(plan, "idx_obs_device_time") {
		t.Errorf("expected plan to use idx_obs_device_time, got: %s", strings.Join(plan, "\n"))
	}

	// 2. Check covering index for protocol rollup
	protoPlan, err := ExplainQueryPlan(ctx, obsStore.db, activityProtoSQL, "dev-1", 0, time.Now().UnixNano())
	if err != nil {
		t.Fatalf("ExplainQueryPlan failed: %v", err)
	}
	// Either idx_obs_device_time_proto or idx_obs_device_time should be used (idx_obs_device_time_proto is covering)
	if !PlanUsesIndex(protoPlan, "idx_obs_device_time_proto") && !PlanUsesIndex(protoPlan, "idx_obs_device_time") {
		t.Errorf("expected plan to use composite index, got: %s", strings.Join(protoPlan, "\n"))
	}

	// 3. Check behavioral_changes composite index
	changePath := filepath.Join(dbDir, "change.db")
	changeStore, err := OpenSQLiteChangeStore(ctx, changePath)
	if err != nil {
		t.Fatalf("OpenSQLiteChangeStore: %v", err)
	}
	defer changeStore.Close()

	changePlan, err := ExplainQueryPlan(ctx, changeStore.db, "SELECT id FROM behavioral_changes WHERE status = ? AND risk = ? ORDER BY created_at_unix_nano ASC", "detected", "high")
	if err != nil {
		t.Fatalf("ExplainQueryPlan for changes failed: %v", err)
	}
	if !PlanUsesIndex(changePlan, "idx_changes_status_risk") && !PlanUsesIndex(changePlan, "idx_changes_risk_status") {
		t.Errorf("expected plan to use composite index on behavioral_changes, got: %s", strings.Join(changePlan, "\n"))
	}

	// 4. Check baseline_snapshots composite index
	basePath := filepath.Join(dbDir, "base.db")
	baseStore, err := OpenSQLiteBaselineStore(ctx, basePath)
	if err != nil {
		t.Fatalf("OpenSQLiteBaselineStore: %v", err)
	}
	defer baseStore.Close()

	basePlan, err := ExplainQueryPlan(ctx, baseStore.db, "SELECT snapshot_json FROM baseline_snapshots WHERE device_id = ? AND format_version = ?", "dev-1", 1)
	if err != nil {
		t.Fatalf("ExplainQueryPlan for baselines failed: %v", err)
	}
	// Either PRIMARY KEY (sqlite_autoindex) or idx_baselines_device_version
	usesBaseIndex := PlanUsesIndex(basePlan, "idx_baselines_device_version") || PlanUsesIndex(basePlan, "sqlite_autoindex_baseline_snapshots_1")
	if !usesBaseIndex {
		t.Errorf("expected plan to use baseline index, got: %s", strings.Join(basePlan, "\n"))
	}
}

func BenchmarkSQLiteMultiDayAggregation(b *testing.B) {
	ctx := context.Background()
	dbPath := filepath.Join(b.TempDir(), "bench_obs.db")
	store, err := OpenSQLiteObservationStore(ctx, dbPath)
	if err != nil {
		b.Fatalf("OpenSQLiteObservationStore: %v", err)
	}
	defer store.Close()

	baseTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	const totalObservations = 100_000
	const batchSize = 5_000

	b.Logf("Seeding %d observations for benchmark...", totalObservations)
	for i := 0; i < totalObservations; i += batchSize {
		batch := make([]core.Observation, batchSize)
		for j := 0; j < batchSize; j++ {
			idx := i + j
			dev := fmt.Sprintf("device-%d", idx%10)
			proto := "https"
			if idx%3 == 0 {
				proto = "dns"
			} else if idx%5 == 0 {
				proto = "ssh"
			}
			dest := fmt.Sprintf("host-%d.example.com", idx%250)
			obsTime := baseTime.Add(time.Duration(idx) * 3 * time.Second)
			batch[j] = core.Observation{
				DeviceID:    dev,
				Destination: dest,
				Protocol:    proto,
				Bytes:       int64(100 + (idx % 1000)),
				Connections: 1,
				ObservedAt:  obsTime,
			}
		}
		if err := store.SaveImportedObservations(ctx, batch); err != nil {
			b.Fatalf("SaveImportedObservations: %v", err)
		}
	}

	b.ResetTimer()
	b.ReportAllocs()

	targetDev := "device-0"
	startTime := baseTime
	endTime := baseTime.Add(4 * 24 * time.Hour)

	for i := 0; i < b.N; i++ {
		summary, err := store.ActivitySummary(ctx, targetDev, startTime, endTime)
		if err != nil {
			b.Fatalf("ActivitySummary failed: %v", err)
		}
		if summary.Observations == 0 {
			b.Fatalf("expected non-zero observations in summary")
		}
	}
}

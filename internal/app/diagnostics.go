package app

import (
	"context"
	"database/sql"
	"fmt"
	"project-sentinel/internal/health"
	"time"
)

// Diagnostics returns the receiver's measured operational diagnostics.
func (a *App) Diagnostics(ctx context.Context) (health.Diagnostics, error) {
	now := time.Now().UTC()
	r := health.Diagnostics{StartedAt: a.startedAt, CheckedAt: now, UptimeSeconds: now.Sub(a.startedAt).Seconds(), Errors: []string{}, Collection: health.CollectionDiagnostics{Note: "This collector does not expose streaming telemetry."}, Storage: health.StorageDiagnostics{Mode: "custom", Rows: map[string]int64{}}}
	if c, ok := a.collector.(interface {
		CollectionDiagnostics() health.CollectionDiagnostics
	}); ok {
		r.Collection = c.CollectionDiagnostics()
	}
	if s, ok := a.observationStore.(interface {
		StorageDiagnostics(context.Context) (health.StorageDiagnostics, error)
	}); ok {
		var err error
		r.Storage, err = s.StorageDiagnostics(ctx)
		if err != nil {
			r.Errors = append(r.Errors, "Storage telemetry unavailable")
		} else if r.Storage.DiskExhausted {
			r.Errors = append(r.Errors, "Storage exhausted: disk full or database read-only; writes rejected")
		}
	}
	for _, s := range []any{a.baselineStore, a.changeStore, a.liveLearning} {
		if d, ok := s.(interface{ DatabaseStats() sql.DBStats }); ok {
			v := d.DatabaseStats()
			r.Storage.OpenConnections += v.OpenConnections
			r.Storage.InUseConnections += v.InUse
			r.Storage.WaitCount += v.WaitCount
			r.Storage.WaitSeconds += v.WaitDuration.Seconds()
		}
	}
	if r.Storage.Mode == "memory" {
		if s, ok := a.baselineStore.(interface{ RowCount() int64 }); ok {
			r.Storage.Rows["baseline_snapshots"] = s.RowCount()
		}
		if s, ok := a.changeStore.(interface{ RowCount() int64 }); ok {
			r.Storage.Rows["behavioral_changes"] = s.RowCount()
		}
	}
	if a.config.RetentionDays > 0 {
		r.Storage.RetentionDays = a.config.RetentionDays
		r.Storage.RetentionStatus = fmt.Sprintf("Active: %d days (cleanup every %s)", a.config.RetentionDays, a.config.RetentionInterval)
	} else {
		r.Storage.RetentionStatus = "Disabled (indefinite retention)"
	}
	if a.alertDispatcher != nil {
		r.Dispatcher = a.alertDispatcher.Diagnostics()
	}

	return r, ctx.Err()
}

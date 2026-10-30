package app

import (
	"context"
	"fmt"
	"io"
	"project-sentinel/internal/store"
	"time"
)

// The caller owns the context and waits for completion before closing stores.
func (a *App) RunRetention(ctx context.Context, output io.Writer) {
	if a.config.RetentionDays <= 0 {
		return
	}
	p, ok := a.observationStore.(store.ObservationPruner)
	if !ok {
		return
	}
	interval := a.config.RetentionInterval
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		// Coordinate with reset/analysis without holding the learning metadata lock.
		a.cycleMu.Lock()
		cutoff := time.Now().UTC().Add(-time.Duration(a.config.RetentionDays) * 24 * time.Hour)
		r, err := p.PruneBefore(ctx, cutoff, 1000, false)
		a.cycleMu.Unlock()
		if err != nil && ctx.Err() == nil {
			fmt.Fprintln(output, "retention: storage operation failed")
		} else if r.Deleted > 0 {
			fmt.Fprintf(output, "retention: removed %d raw observations older than %s\n", r.Deleted, cutoff.Format(time.RFC3339))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

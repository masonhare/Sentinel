package app

import (
	"context"
	"fmt"
	"io"
	"log"
	"project-sentinel/internal/store"
	"time"
)

// RunRetention runs bounded observation pruning until cancellation.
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
			if _, writeErr := fmt.Fprintln(output, "retention: storage operation failed"); writeErr != nil {
				log.Printf("Retention status output failed: %v", writeErr)
			}
		} else if r.Deleted > 0 {
			if _, writeErr := fmt.Fprintf(output, "retention: removed %d raw observations older than %s\n", r.Deleted, cutoff.Format(time.RFC3339)); writeErr != nil {
				log.Printf("Retention status output failed: %v", writeErr)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

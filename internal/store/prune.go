package store

import (
	"context"
	"errors"
	"time"
)

// PruneResult reports retention cutoff, affected rows and dry-run state.
type PruneResult struct {
	Cutoff   time.Time `json:"cutoff"`
	Eligible int64     `json:"eligible"`
	Deleted  int64     `json:"deleted"`
	DryRun   bool      `json:"dryRun"`
}

// ObservationPruner removes observations older than a requested cutoff.
type ObservationPruner interface {
	PruneBefore(context.Context, time.Time, int, bool) (PruneResult, error)
}

// PruneBefore removes eligible observations in bounded batches or previews the count.
// Each batch commits independently. Cancellation stops subsequent batches;
// Deleted reports already committed progress. Evidence embedded in findings,
// baselines, import deduplication and learning/identity metadata are untouched.
func (s *SQLiteObservationStore) PruneBefore(ctx context.Context, cutoff time.Time, batch int, dry bool) (PruneResult, error) {
	return s.PruneBeforeWithProgress(ctx, cutoff, batch, dry, nil)
}

// PruneBeforeWithProgress reports the initial count and each committed deletion batch.
func (s *SQLiteObservationStore) PruneBeforeWithProgress(ctx context.Context, cutoff time.Time, batch int, dry bool, progress func(PruneResult)) (PruneResult, error) {
	r := PruneResult{Cutoff: cutoff.UTC(), DryRun: dry}
	if cutoff.IsZero() || batch < 1 || batch > 10000 {
		return r, errors.New("valid cutoff and batch size 1..10000 required")
	}
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM observations WHERE observed_at_unix_nano < ?", cutoff.UnixNano()).Scan(&r.Eligible); err != nil {
		return r, err
	}
	if progress != nil {
		progress(r)
	}
	if dry {
		return r, ctx.Err()
	}
	for {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		result, err := s.db.ExecContext(ctx, `DELETE FROM observations WHERE id IN (SELECT id FROM observations WHERE observed_at_unix_nano < ? ORDER BY observed_at_unix_nano, id LIMIT ?)`, cutoff.UnixNano(), batch)
		if err != nil {
			return r, err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return r, err
		}
		r.Deleted += n
		if progress != nil {
			progress(r)
		}
		if n < int64(batch) {
			return r, nil
		}
		// Yield between transactions so collector writes and HTTP reads proceed.
		timer := time.NewTimer(time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return r, ctx.Err()
		case <-timer.C:
		}
	}
}

// PruneBefore removes eligible observations in bounded batches or previews the count.
func (s *ObservationMemoryStore) PruneBefore(ctx context.Context, cutoff time.Time, batch int, dry bool) (PruneResult, error) {
	r := PruneResult{Cutoff: cutoff.UTC(), DryRun: dry}
	if cutoff.IsZero() || batch < 1 || batch > 10000 {
		return r, errors.New("valid cutoff and batch size 1..10000 required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return r, err
	}
	for _, o := range s.observations {
		if o.ObservedAt.Before(cutoff) {
			r.Eligible++
		}
	}
	if dry {
		return r, nil
	}
	kept := s.observations[:0]
	for _, o := range s.observations {
		if !o.ObservedAt.Before(cutoff) {
			kept = append(kept, o)
		}
	}
	clear(s.observations[len(kept):])
	s.observations = kept
	r.Deleted = r.Eligible
	return r, nil
}

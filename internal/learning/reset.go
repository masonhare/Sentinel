package learning

import (
	"context"
	"encoding/json"
	"errors"
	"project-sentinel/internal/cleanup"
	"project-sentinel/internal/core"
	"project-sentinel/internal/discovery"
	"project-sentinel/internal/store"
	"time"
)

// ResetNetwork clears only the active stores. SQLite deletion and the durable
// cutover marker commit together; no historical capture is reimported.
func (s *Service) ResetNetwork(ctx context.Context, changes core.ChangeStore, cutoff time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	next := State{DiscoveryOptions: clone(s.state.DiscoveryOptions), ResetAt: cutoff.UTC(), Identities: map[string]Identity{}, Aliases: map[string]string{}}
	if s.repo.db != nil {
		matches, err := store.SameSQLiteNetwork(ctx, s.repo.db, s.observations, s.baselines, changes)
		if err != nil {
			return err
		}
		if !matches {
			return errors.New("reset requires all active stores to use the same SQLite database")
		}
		// Custom/mixed stores must not accidentally clear a different database.
		if _, ok := s.observations.(*store.SQLiteObservationStore); !ok {
			return errors.New("reset requires the active SQLite observation store")
		}
		if _, ok := s.baselines.(*store.SQLiteBaselineStore); !ok {
			return errors.New("reset requires the active SQLite baseline store")
		}
		if _, ok := changes.(*store.SQLiteChangeStore); !ok {
			return errors.New("reset requires the active SQLite finding store")
		}
		tx, err := s.repo.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer cleanup.Rollback(tx)
		for _, statement := range []string{"DELETE FROM observations", "DELETE FROM imported_batches", "DELETE FROM baseline_snapshots", "DELETE FROM behavioral_changes", "DELETE FROM live_learning_state", "DELETE FROM sqlite_sequence WHERE name='observations'"} {
			if _, err = tx.ExecContext(ctx, statement); err != nil {
				return err
			}
		}
		raw, err := json.Marshal(next)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO live_learning_state(id,payload) VALUES (1,?)", string(raw)); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
	} else if !store.ClearMemoryNetwork(s.observations, s.baselines, changes) {
		return errors.New("reset unavailable for custom stores")
	}
	s.state = next
	s.lastHeartbeat = time.Time{}
	s.runID = ""
	s.discoveryStatus = discovery.EngineStatus{ResetAt: next.ResetAt, Stage: "resetting", Available: s.discoveryStatus.Available, Engine: s.discoveryStatus.Engine}
	return nil
}

// ResetAfter returns the persisted network reset cutover time.
func (s *Service) ResetAfter() time.Time {
	if s == nil {
		return time.Time{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.ResetAt
}

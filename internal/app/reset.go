package app

import (
	"context"
	"errors"
	"project-sentinel/internal/collect"
	"project-sentinel/internal/core"
	"time"
)

// ErrResetUnavailable identifies collection modes without live reset support.
var ErrResetUnavailable = errors.New("network reset requires live desktop capture")

// ResetNetwork clears active network state and establishes a fresh collection boundary.
func (a *App) ResetNetwork(ctx context.Context, now time.Time) (time.Time, error) {
	if a.liveLearning == nil {
		return time.Time{}, ErrResetUnavailable
	}
	a.cycleMu.Lock()
	defer a.cycleMu.Unlock()
	a.dataMu.Lock()
	defer a.dataMu.Unlock()
	// Live buffers use one-second buckets. Skip the current second entirely so
	// an aggregation can never combine pre-reset and post-reset traffic.
	cutoff := now.UTC().Truncate(time.Second).Add(time.Second)
	if previous := a.liveLearning.ResetAfter(); !cutoff.After(previous) {
		cutoff = previous.Add(time.Second)
	}
	if err := a.liveLearning.ResetNetwork(ctx, a.changeStore, cutoff); err != nil {
		return time.Time{}, err
	}
	if collector, ok := a.collector.(*collect.StreamingPacketCollector); ok {
		collector.ResetAfter(cutoff)
	}
	a.pendingLive = nil
	if a.alertDispatcher != nil {
		a.alertDispatcher.ResetHistory()
	}
	return cutoff, nil
}
func (a *App) freshObservations(items []core.Observation) []core.Observation {
	if a.liveLearning == nil {
		return items
	}
	cutoff := a.liveLearning.ResetAfter()
	if cutoff.IsZero() {
		return items
	}
	fresh := make([]core.Observation, 0, len(items))
	for _, o := range items {
		if !o.ObservedAt.Before(cutoff) {
			fresh = append(fresh, o)
		}
	}
	return fresh
}
func (a *App) persistStream(ctx context.Context, obs []core.Observation) error {
	a.dataMu.RLock()
	defer a.dataMu.RUnlock()
	if a.ingestService == nil {
		return nil
	}
	_, err := a.ingestService.IngestBatch(ctx, a.freshObservations(obs))
	return err
}

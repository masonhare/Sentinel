package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"project-sentinel/internal/core"
	"project-sentinel/internal/detect"
	"time"
)

type fixedBaseline struct{ snapshot core.BaselineSnapshot }

func (b fixedBaseline) GetCurrent(ctx context.Context, id string) (core.BaselineSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return core.BaselineSnapshot{}, err
	}
	if b.snapshot.DeviceID != id {
		return core.BaselineSnapshot{}, core.ErrBaselineNotFound
	}
	return b.snapshot, nil
}

func (a *App) liveDetect(ctx context.Context, items []core.Observation, start, end, now time.Time) ([]core.BehavioralChange, error) {
	if len(items) == 0 {
		return nil, nil
	}
	original, err := a.baselineStore.GetCurrent(ctx, items[0].DeviceID)
	if errors.Is(err, core.ErrBaselineNotFound) {
		changes, err := a.detector.Detect(ctx, items, start, end, now)
		if err != nil {
			return nil, err
		}
		for i := range changes {
			hash := sha256.Sum256([]byte(items[0].DeviceID + "|" + a.liveLearning.MonitorEpoch()))
			changes[i].ID = fmt.Sprintf("new-device-live-%x", hash[:16])
			previous, err := a.changeStore.Get(ctx, changes[i].ID)
			if err == nil {
				changes[i].CreatedAt = previous.CreatedAt
			} else if !errors.Is(err, core.ErrChangeNotFound) {
				return nil, err
			}
		}
		return changes, nil
	}
	if err != nil {
		return nil, err
	}
	adjusted := original
	adjusted.NormalDestinations = append([]string(nil), original.NormalDestinations...)
	knownAddresses := map[string]bool{}
	for _, address := range original.NormalDestinations {
		knownAddresses[address] = true
	}
	for _, o := range items {
		name := a.liveLearning.Domain(o.DeviceID, o.Destination, o.ObservedAt)
		if name == "" {
			continue
		}
		for _, known := range original.NormalDomains {
			if name == known && !knownAddresses[o.Destination] {
				adjusted.NormalDestinations = append(adjusted.NormalDestinations, o.Destination)
				knownAddresses[o.Destination] = true
				break
			}
		}
	}
	d, err := detect.New(fixedBaseline{adjusted}, detect.DefaultConfig())
	if err != nil {
		return nil, err
	}
	changes, err := d.Detect(ctx, items, start, end, now)
	if err != nil {
		return nil, err
	}
	for i := range changes {
		b := original
		changes[i].DetectedBaseline = &b
	}
	return changes, nil
}

package core

import (
	"context"
	"sort"
	"time"
)

// ActivityBucket contains totals for one activity time bucket.
type ActivityBucket struct {
	Name         string `json:"name"`
	Observations int64  `json:"observations"`
	Bytes        int64  `json:"bytes"`
	Connections  int64  `json:"connections"`
}

// ActivitySummary contains device traffic totals and their aggregation window.
type ActivitySummary struct {
	DeviceID           string           `json:"deviceId"`
	Start              time.Time        `json:"start"`
	End                time.Time        `json:"end"`
	Observations       int64            `json:"observations"`
	Bytes              int64            `json:"bytes"`
	Connections        int64            `json:"connections"`
	Protocols          []ActivityBucket `json:"protocols"`
	Destinations       []ActivityBucket `json:"destinations"`
	UniqueDestinations int              `json:"uniqueDestinations"`
}

// SummarizeActivity is bounded in output: at most 50 destination rows. No evidence
// or raw observations are included; exact per-protocol totals cover [start,end).
func SummarizeActivity(ctx context.Context, reader ObservationReader, id string, start, end time.Time) (ActivitySummary, error) {
	if fast, ok := reader.(interface {
		ActivitySummary(context.Context, string, time.Time, time.Time) (ActivitySummary, error)
	}); ok {
		return fast.ActivitySummary(ctx, id, start, end)
	}
	result := ActivitySummary{DeviceID: id, Start: start.UTC(), End: end.UTC(), Protocols: []ActivityBucket{}, Destinations: []ActivityBucket{}}
	obs, err := reader.ListObservations(ctx, id, start, end)
	if err != nil {
		return result, err
	}
	protocols, destinations := map[string]ActivityBucket{}, map[string]ActivityBucket{}
	for i, o := range obs {
		if i%1024 == 0 && ctx.Err() != nil {
			return result, ctx.Err()
		}
		result.Observations++
		result.Bytes += o.Bytes
		result.Connections += int64(o.Connections)
		for _, entry := range []struct {
			m    map[string]ActivityBucket
			name string
		}{{protocols, o.Protocol}, {destinations, o.Destination}} {
			v := entry.m[entry.name]
			v.Name = entry.name
			v.Observations++
			v.Bytes += o.Bytes
			v.Connections += int64(o.Connections)
			entry.m[entry.name] = v
		}
	}
	for _, v := range protocols {
		result.Protocols = append(result.Protocols, v)
	}
	for _, v := range destinations {
		result.Destinations = append(result.Destinations, v)
	}
	sort.Slice(result.Protocols, func(i, j int) bool { return result.Protocols[i].Name < result.Protocols[j].Name })
	sort.Slice(result.Destinations, func(i, j int) bool {
		a, b := result.Destinations[i], result.Destinations[j]
		if a.Bytes == b.Bytes {
			return a.Name < b.Name
		}
		return a.Bytes > b.Bytes
	})
	result.UniqueDestinations = len(result.Destinations)
	if len(result.Destinations) > 50 {
		result.Destinations = result.Destinations[:50]
	}
	return result, nil
}

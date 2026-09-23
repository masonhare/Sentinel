# Initial baseline builder (W2-06)

`internal/baseline` supplies two functions:

1. `ExtractFeatures(observations, start, end)` converts a batch into sorted
   `core.DeviceFeatures` values, one per observed device in `[start, end)`.
2. `Build(features, builtAt)` derives sorted `core.BaselineSnapshot` values,
   one per device, from features the caller has designated as normal.

For several measurement intervals, call extraction separately for each interval
and pass the combined features to the builder. All intervals must have the same
duration. Overlapping intervals for a device (including duplicates) are rejected.
The builder accepts adjacent intervals and gaps; missing history is not evidence
of inactivity. An explicitly supplied zero-traffic feature window contributes zero
to the ranges. Empty extraction returns no devices; empty baseline input fails.

## Initial learning rules

- Sum bytes and connections within each device's measurement interval. Reject
  invalid/out-of-window observations and totals that would overflow.
- Union destinations across normal feature windows, using exact case-sensitive
  values, and sort them. Extraction also deduplicates and sorts protocols.
- Use the observed minimum and maximum per-window byte and connection totals.
  Do not compare these totals with intervals of a different duration.
- Represent each raw observation as a point of activity. Do not infer continuous
  activity between unrelated samples.
- Learn recurring activity using UTC hour buckets touched by the feature's
  activity intervals. Merge adjacent buckets; split overnight activity at midnight.
  Inclusive activity endpoints on an hour boundary also mark the new hour.
- Record the earliest feature start, latest feature end, and caller-supplied
  creation timestamp. Inputs are not modified or reused as output slices.

These are initial implementation choices, not statistically established normal
behavior. One feature window produces equal minima and maxima. More normal
history is needed for useful ranges. Hour buckets provide explicit timing
granularity but do not model weekdays, local time, or seasonal behavior.

## Fixture example

For `collect.NormalEvaluationScenario()` within 09:00–10:00 UTC on 2026-09-21:

| Device | Bytes | Connections | Normal activity (UTC) |
| --- | --- | --- | --- |
| camera-front | 12,500,000 | 8 | 09:00–10:00 |
| laptop-a | 7,000,000 | 40 | 09:00–10:00 |
| printer-office | 900,000 | 4 | 09:00–10:00 |

`go test ./internal/baseline -v` checks this example plus multiple-window ranges,
input validation, ordering, output independence, and activity boundaries.

Storage, anomaly thresholds, detection, and application wiring remain separate
Week 2 tasks. Starting Sentinel does not yet invoke this builder.

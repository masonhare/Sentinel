# First change detector (W2-09)

`internal/detect` implements the four change types named in Week 2. The plan
does not prescribe thresholds or risk assignments; the following are explicit
initial policies to evaluate and refine with the team.

## Calling the detector

Create it with `detect.New(reader, detect.DefaultConfig())`, where reader
implements `core.BaselineReader` (SQLite or a test substitute). Call
`Detect(ctx, observations, start, end, now)` for a complete `[start, end)` window.
The measurement duration must match the baseline's duration for known devices.
The caller supplies the creation timestamp so evaluations are reproducible.
Missing observations are not synthesized; completeness of a collection window
is the caller's responsibility. Invalid/out-of-window observations are errors.

## Rules

| Rule | Trigger | Evidence |
| --- | --- | --- |
| New device | Baseline lookup returns ErrBaselineNotFound | All device observations in the window |
| New destination | Exact destination absent from NormalDestinations | Observations to that destination; one change per new destination |
| Volume spike | Total bytes strictly exceed VolumeMultiplier times NormalVolume.Max | All device observations in the window |
| Unusual timing | Observation UTC time is outside all NormalActivity windows | Only the out-of-hours observations |

The default volume multiplier is 3 and must be at least 1. Equality is not a
spike. With a zero maximum, any positive volume triggers the rule. Multiplication
is guarded against overflow. Totals are not compared across unequal durations.
Timing windows include their start and exclude their end, using the builder's
UTC activity-hour convention. Empty normal destinations/activity allow no known
destinations/times.

A device with no baseline generates only a new-device finding, since its other
normal behavior is unknown. On an empty baseline database, all observed devices
are therefore new; populate normal baselines before normal-vs-changed evaluation.
Other storage errors abort detection rather than generating false new-device alerts.

## Results and boundaries

- Findings are valid `core.BehavioralChange` records, status `detected`, risk
  `medium`: reviewable deviations, not declarations of malicious behavior.
- Output order is device ID, then new destination(s), volume, timing; missing
  devices have a single new-device finding. Evidence has consistent ordering.
- IDs use a SHA-256 key of rule, exact device ID, measurement window, and (for
  destination findings) destination. Retrying the same rule/window reuses its ID.
  A later window has a different ID. This is not cross-window alert suppression.
- Each finding owns its evidence copy. Inputs and stored baselines are not updated.
- On validation, duration, cancellation, or storage errors, no partial results
  are returned. The detector does not save results or change baseline history.
- There is no look-ahead enforcement: the caller chooses the baseline and test
  windows. Replaying training fixtures is a smoke test, not independent accuracy
  measurement. Threshold calibration and held-out evaluation remain future work.

`go test ./internal/detect -v` verifies the initial rules, normal/changed fixture
smoke cases, threshold equality, zero baselines, timing boundaries, evidence,
repeatability and error handling with an in-memory baseline reader.



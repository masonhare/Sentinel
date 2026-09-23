# Baseline store contract (W2-07)

`internal/core/baseline_store.go` defines storage independently of SQLite:

- `BaselineReader.GetCurrent(ctx, deviceID)` retrieves a device's current snapshot.
  Detector code can accept this read-only interface.
- `BaselineStore` includes that method and `Save(ctx, snapshot)`. The builder's
  caller can save snapshots through this interface.

## Current snapshot and updates

There is one current snapshot per exact device ID. Each successful Save replaces
that snapshot atomically. "Current" means the last successful save, not the
largest BuiltAt timestamp. This permits intentional rollback to an older baseline.
This is an initial contract decision; Week 2 does not specify version history.
The measurement duration remains part of the snapshot: callers must compare
feature totals over the same duration, as documented by the baseline model.

Validate before replacing data. An invalid snapshot must not destroy an existing
baseline. Save owns independent copies of the destination and activity slices;
GetCurrent returns independent copies. Callers update records through Save.
Implementations support concurrent calls and serialize replacements for a device.

## Errors and cancellation

| Situation | Result |
| --- | --- |
| Unknown device | Error matching `core.ErrBaselineNotFound` |
| Empty or whitespace-only lookup ID | Error matching `core.ErrInvalidDeviceID` |
| Snapshot fails Validate | Error matching `core.ErrInvalidBaseline`, with validation details |
| Context already canceled or expired | `ctx.Err()`, with no write performed |
| Storage failure | Propagated error, not disguised as a missing baseline |

Use `errors.Is` to check wrapped errors. GetCurrent returns a zero snapshot on
error. Implementations pass contexts through storage calls. Cancellation during
a write can race with commit; callers can retrieve the current snapshot if the
outcome is uncertain. A pre-canceled call must not change data.

## Implementation checks for W2-08

Verify save/read round trips, missing and invalid IDs, invalid replacement
preserving prior data, explicit replacement (including older BuiltAt), device
isolation, independent slices, cancellation, and concurrent access. Verify SQLite
persistence across closing and reopening the database. The same interface can be
implemented in memory for detector tests.

This task defines a contract only. It adds no SQLite dependency, schema, store
implementation, detector, or application wiring.

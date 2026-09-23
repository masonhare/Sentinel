# Persistence Strategy

## Decision

Project Sentinel will start with SQLite for observations, baseline snapshots, and detected behavioral changes.

## Rationale

- The project targets small controlled networks, so an embedded relational database keeps deployment simple.
- SQLite is available as a single local file, which fits local development and lab evaluation.
- Relational tables are a natural fit for time-stamped observations, device identifiers, baseline snapshots, and change records.
- Go has mature SQLite driver support when Week 2 introduces a concrete storage implementation.
- The current in-memory change store remains useful for tests and early wiring, but it should not be the long-term source of historical behavior.

## Initial Data Areas

| Area | Purpose |
| --- | --- |
| Observations | Store normalized device, destination, protocol, volume, connection count, and observation time. |
| Baseline snapshots | Store derived normal behavior by device and feature window. |
| Behavioral changes | Store detected deviations, risk, status, evidence references, and review timestamps. |

## Week 2 Direction

Week 2 should add storage interfaces before binding the application to a specific SQLite driver. That keeps detector code testable with in-memory stores while allowing a SQLite-backed implementation to be introduced behind the same contracts.

## Baseline Implementation (W2-08)

The baseline store now implements `core.BaselineStore` using `modernc.org/sqlite`,
a pure-Go driver pinned in `go.mod`. Current snapshots are saved atomically by
device ID in the `baseline_snapshots` table. See `docs/sqlite-baseline-store.md`
for the data format, connection ownership, and verification instructions.
Observation storage and application wiring remain separate tasks.

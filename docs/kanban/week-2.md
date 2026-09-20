# Week 2 Kanban

Week 2 turns the Week 1 scaffold into a repeatable behavioral analysis loop: ingest observations, persist them, derive baselines, detect controlled changes, and expose enough state for later UI work.

## Goal

Implement the first end-to-end path from fixture collection through observation storage, baseline construction, and change detection.

## Ready

| ID | Task | Outcome |
| --- | --- | --- |
| W2-01 | Add observation ingestion service | A service accepts `collect.Collector` output, validates observations, and writes them through an observation store interface. |
| W2-02 | Define observation store contract | Core code can save and query observations by device and time window without depending on SQLite directly. |
| W2-03 | Add SQLite observation store | Observation history survives process restarts in the initial local database. |
| W2-04 | Add feature extraction model | Device activity windows, destinations, protocols, volume, and connection frequency can be represented separately from raw observations. |
| W2-05 | Add baseline snapshot model | Normal destinations, volume ranges, activity windows, and connection counts can be represented per device. |
| W2-06 | Implement baseline builder | Baseline snapshots can be derived from extracted features in normal fixture observations. |
| W2-07 | Define baseline store contract | Detector code can retrieve current baseline snapshots without knowing the persistence implementation. |
| W2-08 | Add SQLite baseline store | Baseline snapshots can be saved and loaded from the local database. |
| W2-09 | Implement first change detector | New devices, new destinations, volume spikes, and unusual timing are converted into behavioral changes. |
| W2-10 | Add fixture-based evaluation tests | Normal and changed scenarios validate expected detector behavior repeatably. |
| W2-11 | Add evaluation metrics report | Fixture evaluation reports expected changes, detected changes, false positives, false negatives, and detection latency. |
| W2-12 | Wire ingestion and detection in app layer | The application can run fixture collection, update storage, and report detected changes through existing core types. |

## Acceptance Criteria

- `go test ./...` passes.
- Normal evaluation fixtures produce no high-risk changes.
- Changed evaluation fixtures produce at least one change for device, volume, destination, and timing deviations.
- Evaluation output includes expected-vs-detected changes and false positive/false negative counts.
- Observation and baseline storage are hidden behind interfaces.
- SQLite-backed stores can be replaced by in-memory stores in unit tests.

# Week 1 Kanban

This board establishes the core foundation for Project Sentinel: a small-network monitoring and behavioral-analysis system that highlights meaningful changes against historical behavior.

## Goal

Create a buildable Go foundation with clear domain models, readiness checks, tests, and a Week 2 path toward collection, baselines, and change detection.

## Backlog

None

## Ready

None

## In Progress

| ID | Task | Outcome |
| --- | --- | --- |
| W1-08 | Select persistence strategy | Choose an initial database for observations, baselines, and change events. |
| W1-09 | Define evaluation fixtures | Create normal and changed-network scenarios for device, volume, destination, and timing changes. |
| W1-10 | Draft Week 2 implementation plan | Break collection, feature extraction, baseline storage, and detection into concrete tasks. |
| W1-11 | Review PDF requirements against scaffold | Confirm that Week 1 code and Week 2 tasks match the project brief. |

## Done

| ID | Task | Outcome |
| --- | --- | --- |
| W1-00 | Initialize repository skeleton | Source, tests, and docs directories exist. |
| W1-01 | Bootstrap Go module | Repository builds as a Go module. |
| W1-02 | Define behavioral-change model | Changes capture device, risk, evidence, status, and timestamps. |
| W1-03 | Add in-memory change store | Core behavior can be tested before selecting permanent storage. |
| W1-04 | Add application entry point | `cmd/sentinel` starts the core and reports readiness. |
| W1-05 | Add configuration loader | Environment-based config has defaults for local development. |
| W1-06 | Add health check | Core readiness can be verified before adding integrations. |
| W1-07 | Define network collection adapter | Week 2 starts with imported fixture observations behind a `Collector` interface, keeping packet, flow-log, and ARP/device discovery adapters as later sources. |
| W1-12 | Add foundation tests | Core and store behavior are covered by unit tests. |
| W1-13 (KAN-36) | Verify and ensure deterministic ordering of stored behavioral changes | List changes by creation time, with ascending ID as a tie-breaker; regression tests cover equal timestamps and different insertion orders. |
| W1-14 (KAN-37) | Reject whitespace-only required fields in behavioral changes | Validate required change fields consistently, including direct construction and storage; regression tests confirm invalid records are rejected and valid values remain unchanged. |
| W1-15 (KAN-38) | Prevent accidental modification of stored evidence | Save, Get, and List use independent evidence copies; regression tests verify isolation and intentional updates through Save. |
| W1-16 (KAN-39) | Add automated Go build and test checks | GitHub Actions builds and tests pushes and pull requests using the Go version in go.mod and read-only permissions; README documents the checks, and a successful GitHub run is confirmed. |

## Acceptance Criteria

- `go test ./...` passes.
- `go run ./cmd/sentinel` prints a readiness line.
- Core types validate required fields, evidence, and allowed enum values.
- Change storage supports save, get, and deterministic listing.
- Week 2 planning covers collection, feature extraction, baseline storage, and change detection.

## Week 2 Candidate Tasks

| ID | Task | Outcome |
| --- | --- | --- |
| W2-01 | Add observation ingestion interface | Fixture collection code can pass normalized metadata into the core. |
| W2-02 | Add persistent observation store | Historical device and traffic metadata survives process restarts. |
| W2-03 | Implement baseline snapshot model | Normal behavior can be represented independently from raw observations. |
| W2-04 | Implement first change detector | The system can flag new destinations, unusual activity times, and volume increases. |
| W2-05 | Add fixture-based evaluation | Controlled normal and changed scenarios can be tested repeatably. |

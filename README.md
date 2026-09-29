# Project Sentinel

Project Sentinel is a Go-based small-network monitoring and behavioral analysis project. Its goal is to help users answer: what changed on this network, and is there enough evidence to investigate?

The project focuses on metadata and behavior rather than encrypted payload inspection. It is not intended to replace Wireshark, Zabbix, ntopng, an IDS, or a SIEM. The core value is comparing current observations against historical baselines and surfacing meaningful deviations.

## Core Workflow

1. Collect network device and traffic metadata.
2. Extract features such as device activity, destinations, protocols, volume, timing, and connection frequency.
3. Store historical observations.
4. Build a behavioral baseline for a controlled small network.
5. Detect meaningful changes from the baseline.
6. Present evidence and risk context for user review.

## Architecture and Milestones

- **Week 1**: Domain models (`core.Observation`, `core.BehavioralChange`), in-memory change store, health checks, environment configuration, and fixture adapter.
- **Week 2**: Observation ingestion pipeline (`ingest.Service`), feature extraction (`baseline.ExtractFeatures`), baseline modeling and learning (`baseline.Build`), SQLite and in-memory observation and baseline stores (`store.SQLiteObservationStore`, `store.SQLiteBaselineStore`), multi-rule change detector (`detect.Detector`), controlled scenario evaluation with scoring metrics (`evaluate.Run`, `cmd/evaluate`), and end-to-end application wiring (`app.App`).
- **Week 3 (Planned)**: HTTP REST API for observations, baselines, devices, and changes; review triage endpoints; frontend dashboard integration; and live network collection adapters.

## Repository Layout

| Path | Purpose |
| --- | --- |
| `cmd/sentinel` | Application entry point. |
| `cmd/evaluate` | Evaluation report runner for controlled fixtures. |
| `internal/app` | Application layer wiring ingestion, storage, baselines, and detection. |
| `internal/baseline` | Feature extraction and baseline builder. |
| `internal/collect` | Collection interfaces, fixture replays, and canonical evaluation scenarios. |
| `internal/config` | Environment-backed runtime configuration. |
| `internal/core` | Domain types and storage interfaces for observations, baselines, and changes. |
| `internal/detect` | Behavioral change detector across device, volume, destination, and timing rules. |
| `internal/evaluate` | Fixture scoring, confusion matrix metrics, and report formatting. |
| `internal/health` | Service readiness checks. |
| `internal/ingest` | Metadata ingestion service persisting collector output. |
| `internal/store` | SQLite and in-memory implementations of observation, baseline, and change stores. |
| `frontend/` | React/Vite web dashboard scaffold. |

## Run

```powershell
go run ./cmd/sentinel
```

To run a controlled fixture scenario through the application:

```powershell
cmd.exe /c "set SENTINEL_FIXTURE_SCENARIO=volume-spike&& go run ./cmd/sentinel"
```

## Test

```powershell
go test ./...
```

## Fixture Metrics Report

Run the normal fixture and four controlled change scenarios:

```powershell
go run ./cmd/evaluate
```

The JSON report includes expected and detected findings, false positives, false
negatives, and detector execution time per scenario, plus overall finding counts.
See `docs/evaluation-report.md` for scoring and timing definitions.

## Automated Checks

The GitHub Actions workflow in `.github/workflows/go.yml` runs `go build ./...`
and `go test ./...` on pushes and pull requests. It uses the Go version declared
in `go.mod` and read-only repository permissions. A build or test failure fails
the check. View results in the repository's Actions tab or the pull request checks.

The workflow runs on GitHub after it is committed and pushed; creating the file
locally does not start a GitHub run. To run the same checks locally:

```powershell
go build ./...
go test ./...
```

## Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `SENTINEL_SERVICE_NAME` | `sentinel` | Service name used in readiness output. |
| `SENTINEL_ENV` | `development` | Runtime environment label. |
| `SENTINEL_PORT` | `8080` | Planned service port. |
| `SENTINEL_TIMEOUT` | `5s` | Default operation timeout. |
| `SENTINEL_DATABASE_PATH` | `""` (in-memory) | Optional SQLite database path. |
| `SENTINEL_FIXTURE_SCENARIO` | `""` | Optional fixture scenario to replay on startup (`normal`, `new-device`, `volume-spike`, `new-destination`, `unusual-timing`). |

When a database path is configured, both SQLite stores must initialize successfully.
If either fails, startup reports the database initialization error and exits without
falling back to memory. The parent directory must already exist. Without a database
path, the application uses in-memory stores.

Go callers must handle the error returned by `app.New` and call `App.Close` when
finished. Failed database initialization releases connections already opened;
`Close` releases application-opened stores, while stores supplied through options
remain the caller's responsibility.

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

## Week 1 Foundation

Week 1 establishes a buildable core that later collection, baseline, detection, and dashboard work can build on:

- executable service entry point in `cmd/sentinel`
- environment-backed configuration in `internal/config`
- readiness checks in `internal/health`
- observation and behavioral-change domain models in `internal/core`
- fixture-backed collection adapter in `internal/collect`
- in-memory behavioral-change storage in `internal/store`

## Repository Layout

| Path | Purpose |
| --- | --- |
| `cmd/sentinel` | Application entry point. |
| `internal/app` | Application wiring. |
| `internal/config` | Environment-backed runtime configuration. |
| `internal/collect` | Collection interfaces and imported fixture collector. |
| `internal/core` | Domain types for observations and behavioral changes. |
| `internal/health` | Readiness checks. |
| `internal/store` | Initial in-memory storage implementation. |

## Run

```powershell
go run ./cmd/sentinel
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

## Collection Adapter

Week 2 starts with imported fixture observations. The `internal/collect` package defines a `Collector` interface and a fixture collector that validates and replays normalized `core.Observation` values. Packet metadata, flow logs, and ARP/device discovery can be added later as additional adapters behind the same interface.

## Next Milestones

- Add persistent storage for observations, baselines, and detected changes.
- Create repeatable test fixtures for normal behavior and controlled deviations.
- Implement the first baseline and change-detection pass.

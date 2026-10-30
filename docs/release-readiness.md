# Week 6 release verification

Prerequisites: Go 1.26, supported Node/npm, frontend dependencies (`npm ci` in
`frontend` for a fresh checkout), and a running Docker engine for full checks.

```powershell
powershell -File .\scripts\check-release-week6.ps1
```

```sh
sh scripts/check-release-week6.sh
```

The shared Node runner checks JavaScript regressions, uncached Go tests, frontend
lint/build, native CLIs and static cross-builds of all commands for linux/amd64,
linux/arm64 and windows/amd64. An isolated fixture backend verifies the packaged
website, diagnostics, JSON/Markdown audit exports and preview/apply pruning on a
temporary database. It removes inherited SENTINEL configuration, sends no real
webhook, and stops only its own child. Real captures, live databases and existing
services are not used. Cross-build success is not execution validation on those
operating systems or architectures.

Docker checks build the image, then run a fixture container without host
networking, published ports, capture/device mounts or extra capabilities. API
health, website and SQLite diagnostics are checked on container loopback. This
validates packaging, not live capture visibility/performance on every Docker host.
The image includes `sentinel-prune`. Production Compose still defaults to a
NetFlow v5 receiver requiring an exporter; it does not capture the entire LAN.

Reports and disposable artifacts are saved in ignored `.sentinel/release-week6-*`
folders. `release.json` records passed steps, Docker status and `complete`.
Command failure returns a nonzero status. Missing Docker fails a full run before
other checks. Explicitly partial checks are available:

```powershell
powershell -File .\scripts\check-release-week6.ps1 -SkipDocker
```

```sh
sh scripts/check-release-week6.sh --skip-docker
```

Partial success prints **LOCAL CHECKS PASSED; DOCKER NOT VERIFIED** and records
`complete:false`. It is not a complete container release. Images created by full
runs remain available for inspection; containers use `--rm`. The scripts do not
install Docker or alter host firewall settings.

## Retention and telemetry

Retention defaults to 30 days, at startup and every 24 hours. Disable with
`SENTINEL_RETENTION_DAYS=0`; change cadence with `SENTINEL_RETENTION_INTERVAL`.
Only raw observations strictly before the cutoff are removed. CLI pruning
previews by default; `-apply` performs bounded transactions (default 1,000 rows,
maximum 10,000). Cancellation stops future batches and reports committed progress.
Deleted raw rows cannot be restored through Sentinel. Baseline versions, findings
with embedded evidence, review notes, labels, discovery/DNS metadata and import
deduplication remain intact. Learning and historical summaries can only query
remaining raw observations. Freed pages are reused; no full VACUUM is performed.

Diagnostics are process-lifetime samples, not an atomic cross-store snapshot.
Row counts and sizes may change during collection. Connection waits measure pool
waits, not SQLite lock-wait duration. PCAP ingestion counts attributed packets;
NetFlow counts flow records rather than their contained packets. Capacity
rejections can be recovered by flush/retry. `droppedRecords` counts unrecoverable
retry rejections. Flush failures may involve additional unquantified loss.
OS/Npcap/socket drops are not measured. Webhook success means successful HTTP
response, not proof a person received the notification. Telemetry discloses no
secrets, webhook URLs or filesystem paths and follows configured read auth.

## Validation status

Full release verification passed October 29, 2026 (local time), using the
PowerShell entry point with Docker enabled. JavaScript and Go regression suites,
frontend lint/build, native binaries, Linux amd64/arm64 and Windows amd64
cross-builds, fixture API/static website/diagnostics, audit JSON/Markdown exports,
and pruning preview/apply passed. Docker image build and isolated container
API/static website/SQLite diagnostics checks also passed.

Report: `.sentinel/release-week6-2026-10-30T04-31-02-196Z-24776/release.json`
records `docker: passed` and `complete: true`. W6-07 is done.

The verified image runs as its non-root user without baked-in file capabilities.
Requiring NET_ADMIN file capabilities prevented startup with Docker's default
capability bounding set (`operation not permitted`); capture privileges should
be granted by deployment configuration only when needed. This fixture check does
not establish live host-interface capture or whole-network visibility.

Cross-build success does not establish execution on every target OS or device.
Tests use isolated fixture databases; the live network database is not pruned.

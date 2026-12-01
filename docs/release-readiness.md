# Week 8 unified release verification

Prerequisites: the Go version required by `go.mod`, supported Node/npm, frontend
dependencies (`npm ci` in `frontend` for a fresh checkout), and a running Docker
engine with Buildx and ARM64 emulation/native support for full checks. Base-image
pulls and uncached dependencies may require Internet access. No host capture is
required for these fixture checks.

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\check-release-week8.ps1
```

```sh
sh scripts/check-release-week8.sh
```

The shared Node runner works from any current directory. It performs:

1. Docker preflight (full mode) and toolchain version recording.
2. All JavaScript regression tests in `scripts/`.
3. Uncached Go tests across `./...`, with a five-minute per-package timeout.
4. Frontend lint, **Vitest (`npm test`)**, and production build as separate stages.
5. Native CLI builds and static cross-builds of **all** `cmd/` tools for
   Linux AMD64, Linux ARM64 and Windows AMD64.
6. An isolated fixture backend on a temporary loopback port: health, SQLite
   diagnostics, static website, JSON/Markdown/HTML audit exports and pruning
   preview/apply against the run's disposable database.
7. The shared edge packaging check: builds and loads AMD64/ARM64 images, runs
   each architecture's fixture service, API/static website/SQLite diagnostics
   and HTML export, then exports a two-platform OCI archive. Containers have no
   external network, host mounts, published ports or additional capabilities.
   The unified check also rejects images with root/unspecified configured users.

Inherited `SENTINEL_*` settings are removed from fixture subprocesses, preventing
real capture sources, credentials and webhook configuration from entering the
smoke server. Inherited Go cross-compilation settings are removed before tests;
build targets are selected explicitly. Only the checker-owned fixture process and
containers are stopped. Live databases, existing services and router settings are
not modified. Images and evidence archives remain available after the checks.

## Reports and failure handling

Each invocation writes a new ignored `.sentinel/release-week8-*/release.json`.
It includes platform/tool versions, per-step `running`/`passed`/`failed`/`skipped`
state, timestamps, durations, step log filenames, Docker status and `complete`.
Logs retain test output and build warnings for diagnosis. Edge results/archive
paths are linked through `edge` in the successful full report.

A missing/stopped Docker engine fails full mode early and produces a failed
preflight record. Command failures/timeouts return nonzero and preserve partial
results. A failed stage is not a pass. The command timeout is ten minutes, with
separate shorter readiness/runtime limits in fixture/edge checks. Allow several
minutes for initial compilation and multi-platform image builds.

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\check-release-week8.ps1 -SkipDocker
```

```sh
sh scripts/check-release-week8.sh --skip-docker
```

Partial success prints **LOCAL CHECKS PASSED; DOCKER NOT VERIFIED**, records
`docker: skipped`, an explicitly skipped edge stage, and `complete: false`.
Only a successful full run prints **FULL RELEASE CHECK PASSED** and records
`docker: passed` / `complete: true`. Legacy `check-release-week6.ps1`, `.sh` and
`.mjs` delegate to this suite and accept the same skip option. Their reports now
use the Week 8 directory/schema; consumers expecting a list of step-name strings
must adapt to the structured `steps` objects (`schemaVersion: 2`).

A full pass establishes regression and packaging checks on this host. It does not
establish physical Raspberry Pi performance, live whole-network visibility,
lossless capture, real-world detection accuracy or independent accessibility
certification. ARM64 may execute under emulation. `physicalHardwareTested` remains
false. Inspect warnings and the evidence limitations before declaring deployment
readiness. See [edge deployment](edge-deployment.md).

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
response, not proof a person received the notification. Telemetry follows configured read auth. Backend webhook URL sanitization is
tracked separately in W8-01; do not expose diagnostics publicly before that
work is verified.

## Validation status

Week 8 full verification passed November 10, 2026 (America/Los_Angeles), using
PowerShell with Docker enabled. All Go and JavaScript regressions, all 40 frontend
tests, lint/build, native and three-target cross-builds, fixture exports/storage
smoke, AMD64 and emulated ARM64 container runtime, non-root image checks and the
multi-platform OCI archive passed.

Report: `.sentinel/release-week8-2026-11-11T02-37-53-996Z-26620/release.json`
records `docker: passed` / `complete: true`. The legacy PowerShell command with
`-SkipDocker` also passed and correctly recorded partial status in
`.sentinel/release-week8-2026-11-11T02-40-19-302Z-26232/release.json`.
An initial full run with Docker stopped failed preflight as intended and retained
its failure report. POSIX wrapper syntax was checked in an isolated Linux shell;
the complete orchestration was executed on Windows, not a native Linux host.

The historical >500 kB chunk warning was eliminated during Week 9 (W9-01), with
all production chunks strictly under 400 kB. Physical ARM64 deployment and live
capture visibility/performance remain separate field checks. The image runs as
its configured non-root user with all capabilities dropped during fixture smoke.
These ignored machine-local report files must be attached separately if distributing
verification evidence outside this checkout.

## Week 9 final-demo verification

Use `powershell -File scripts/check-release-week9.ps1` or
`sh scripts/check-release-week9.sh`. `-SkipDocker` / `--skip-docker` is an explicit
partial run. `-LiveCapture` / `--live-capture` additionally tests real local capture
in disposable Windows test databases; no actual workspace is reset or mailed.

Prepare pinned error/comment checkers once with `node scripts/check-static.mjs --install-tools`.
The Week 9 runner extends the packaging suite with those audits, `go vet`, stricter typed frontend
lint, Windows shared-portal/collector reset/restart/sign-out checks, and a non-root
Linux simulation launcher container. Windows and Linux use the same launcher engine.
The Linux test has no external network, host mounts, or capture capabilities and
therefore does not verify physical interface permissions or Pi hardware.

Reports are under `.sentinel/release-week9-*/release.json`. The Linux tooling check
also writes `.sentinel/linux-launcher-*/report.json` and build/run logs. Failed stages
remain failures; partial runs never assert complete container verification.

`complete` means the configured verification stages passed. `distributionReady`
additionally requires a clean Git tree and an actual project license file. At the recorded verification time, this
checkout had uncommitted development work and no project license file. No licensing
terms were invented and no user artifacts were deleted. Committing reviewed source
afterward does not supply the still-missing project license. Dependency licenses still apply. A public release
requires team decisions and a reviewed, clean source snapshot.

The Week 9 cleanup split chart loading into production chunks below 400 kB without
raising the warning threshold, superseding the earlier November 11 bundle warning.
Task W9-04 completed comprehensive UI copy harmonization, contextual technical
tooltips, and WCAG 2.1 AA accessibility compliance across all interactive panels and modals.
The complete backend/frontend suites and native/cross-platform builds remain the
regression gate. See [troubleshooting](troubleshooting.md) and [code quality](code-quality.md).

### November 20, 2026 verification evidence

- Full packaging and Windows shared-portal/live-capture verification passed:
  `.sentinel/release-week9-1795169511358-9536/release.json` (`complete: true`).
- Non-root, network-isolated Linux simulation and actual shell-entrypoint startup,
  collision refusal, missing-Go handling and SIGTERM cleanup passed:
  `.sentinel/linux-launcher-1795169680097-9536/report.json` (`complete: true`).
- Pinned errcheck and revive checks passed, as did `go vet` and the complete backend suite.
- All 158 frontend tests passed; typed lint and the production build had no warnings.
- `gofmt -l internal cmd` returned no files after formatting cleanup.
- `distributionReady: false` accurately records the working-tree/license gates.
  No physical Linux/Pi live-capture claim is made. No business workspace was reset.

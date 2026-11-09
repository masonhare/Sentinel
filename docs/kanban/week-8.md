# Week 8 - Release Candidate Hardening, Demonstration Verification, and Semester Delivery

## Overview

Week 8 represents the culmination of Project Sentinel's semester delivery roadmap,
transitioning the system from an experimentally validated, containerized prototype
(established across Weeks 1 through 7) into a turnkey release candidate ready for
oral thesis defense, peer evaluation, and reproducible operational deployment.

While Week 7 achieved operational notification telemetry, frontend testing and WCAG
accessibility compliance, real-time collector diagnostics, continuous baseline drift
re-learning, edge container packaging, and defense evidence synthesis, Week 8 focuses
on hardening and unifying all system components. Specifically, it resolves visual and
operational polish across the frontend dashboard, establishes a unified release validation
and smoke runner, provides a one-command deterministic demo scenario seeder for live
presentation defense, hardens Linux edge capture supervision, executes end-to-end
workflow regression tests, finalizes user and operations documentation, and packages
defense evaluation assets.

### Milestone Scope & Boundaries

- **Focus**: UI visual consistency and design polish, backend diagnostic secret sanitization,
  unified multi-platform release verification runner (`scripts/check-release-week8.ps1`),
  turnkey offline demo scenario seeder (`cmd/sentinel-demo-seed`), Linux edge capture
  supervision with heartbeat generation, full-loop integration testing (ingest -> baseline
  -> drift -> finding -> alert -> audit export), and final thesis defense materials.
- **Out of Scope for Week 8**: Active packet blocking, firewall rule injection, or in-line
  traffic shaping. Sentinel remains strictly committed to passive, non-intrusive metadata
  observation. Advanced bundle code-splitting and deep edge-case chaos resilience are
  planned for the Week 9 polishing milestone.

## Prioritization Rationale

- **Highest — W8-01 (UI Polish, Visual Consistency, & Diagnostic Telemetry Sanitization) & W8-02 (Unified Release Verification & Smoke Suite):**
  - **W8-01:** Directly fulfills Week 8 frontend milestone FE-W8-01 (`docs/kanban/frontend-weekly-plan.md`),
    ensuring spacing, typography, badge contrast, and empty states are cohesive across all views.
    Critically sanitizes backend diagnostic endpoints (`GET /api/health/diagnostics`) by stripping
    sensitive webhook query parameters and authorization secrets before API serialization,
    resolving the operational disclosure gap noted in `docs/project-synthesis.md`.
  - **W8-02:** Replaces the legacy `scripts/check-release-week6.ps1` runner with a comprehensive
    `scripts/check-release-week8.ps1` runner that executes uncached Go unit/integration tests,
    frontend Vitest suites (`npm test`), production asset builds, cross-compilation matrix
    (`linux/amd64`, `linux/arm64`, `windows/amd64`), isolated container smoke, and edge packaging checks.
- **High — W8-03 (Deterministic Defense Demo Seeder & Evaluator Mode) & W8-04 (Linux Edge Capture Supervision & Heartbeat Synthesis):**
  - **W8-03:** Directly fulfills FE-W8-03. Provides a dedicated CLI tool (`cmd/sentinel-demo-seed`)
    and startup flag (`--demo-seed`) that populates an isolated SQLite database with canonical
    device baselines and all four modeled behavioral anomalies (new device, new destination,
    volume spike, off-hours timing), enabling immediate, reliable walkthroughs during the 10-minute
    presentation without requiring multi-minute live network capture.
  - **W8-04:** Closes the edge deployment limitation identified in W7-06/W7-07 where Linux edge file
    and NetFlow feed modes lacked verified capture heartbeats for website-controlled learning,
    implementing collector supervisor heartbeats and separating recoverable buffer capacity
    rejections from true packet drops.
- **Medium — W8-05 (End-to-End System Workflow Integration Harness) & W8-06 (Operations Manuals, Defense Walkthrough Assets, & Documentation Finalization):**
  - **W8-05:** Establishes an end-to-end automated workflow integration test exercising the full
    operational pipeline: streaming ingestion -> covered-window learning -> drift proposal ->
    analyst approval -> anomaly detection -> webhook alert delivery -> review note persistence ->
    executive HTML audit export.
  - **W8-06:** Fulfills FE-W8-02 and FE-W8-04. Polishes top-level `README.md`, `docs/demo.md`,
    `docs/deployment.md`, and `docs/presentation-demo.md`, ensuring clean checkout instructions,
    architecture diagrams, and operational guidance are completely up to date.
- **Low — W8-07 (Semester Synthesis, Academic Deliverables, & Week 9 Polishing Plan):**
  - Consolidates final project deliverables, defense slides outline, and establishes the project
    polishing and hardening plan in `docs/kanban/week-9.md`.

## Backlog

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W8-01 | Highest | UI Polish, Visual Consistency, & Diagnostic Telemetry Sanitization | Unified visual hierarchy, spacing, badge density, and empty states across all screens; server-side sanitization of webhook URLs and secrets in diagnostic API responses. |
| W8-02 | Highest | Unified Week 8 Release Verification & Multi-Platform Smoke Runner | Master release validation script (`scripts/check-release-week8.ps1` / `.sh`) verifying Go tests, frontend Vitest component tests, cross-compilation, container images, and CLI tools. |
| W8-03 | High | Deterministic Defense Demo Seeder & Evaluator Mode | CLI seeder and `--demo-seed` mode pre-populating verified baselines and all 4 deviation scenarios for instantaneous, reproducible oral defense walkthroughs. |
| W8-05 | Medium | End-to-End System Workflow Integration Harness | Automated end-to-end integration test validating the entire Sentinel lifecycle from continuous streaming capture to HTML audit report generation. |
| W8-06 | Medium | Operations Manuals, Defense Walkthrough Assets, & Documentation Finalization | Complete, verified documentation covering installation, configuration, container deployment, demo execution, and defense presentation scripts. |
| W8-07 | Low | Semester Synthesis, Academic Deliverables, & Week 9 Polishing Plan | Final semester retrospective, artifact packaging for academic defense, and roadmap definition for Week 9 project polishing in `docs/kanban/week-9.md`. |

## Ready

None

## In Progress

None

## Done

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W8-04 | High | Linux Edge Capture Supervision & Heartbeat Synthesis | Supervised capture process management on Linux appliances, generating coverage heartbeats for headless learning, and separating recoverable buffer retries from packet drops. |

---

### W8-01 task details

Description: Polish user interface consistency across all dashboard screens (Alerts, Devices, Behavioral Analysis, Network, Diagnostics, and Settings) and sanitize sensitive telemetry data in backend diagnostic endpoints.

Acceptance criteria:
- Visual polish aligns table padding, typography scales, risk color tokens, and button hierarchies across all views:
  - Severity badge treatments (`critical`, `high`, `medium`, `low`) maintain consistent contrast and border-radius tokens.
  - Empty states across Alerts, Devices, Baseline Candidates, and Diagnostics provide helpful guidance and contextual action links.
  - Review modals (`ReviewDialog`, `NotesEditor`, `BaselineComparison`) render cleanly on mobile (375px), tablet (768px), and desktop (1280px+) viewports.
- Telemetry secret sanitization:
  - `GET /api/health/diagnostics` scrubs sensitive query parameters (e.g. `?token=...`, `?secret=...`, `?key=...`) and userinfo credentials from webhook target URLs at the backend serializer level before transmitting JSON to the client.
  - Webhook URL display in the frontend Diagnostics panel renders masked targets (e.g., `https://hooks.slack.com/services/****`) while preserving domain and path context for operator verification.
- Unit and component tests verify sanitized JSON serialization and UI empty-state rendering.

Files expected:
- `internal/health/diagnostics.go`
- `internal/health/diagnostics_test.go`
- `internal/httpapi/health.go`
- `internal/httpapi/health_test.go`
- `frontend/src/DiagnosticsPanel.tsx`
- `frontend/src/DiagnosticsPanel.css`
- `frontend/src/pages.tsx`
- `frontend/src/pages.css`
- `frontend/src/Settings.tsx`
- `docs/kanban/week-8.md`

---

### W8-02 task details

Description: Build the unified Week 8 release verification suite consolidating all unit, component, container, cross-platform build, and evaluation checks into a single repeatable runner.

Acceptance criteria:
- PowerShell script `scripts/check-release-week8.ps1` and POSIX shell script `scripts/check-release-week8.sh` execute cleanly from the repository root:
  - Runs uncached Go regression tests across all packages (`go test -count=1 ./...`).
  - Runs frontend linting (`npm run lint`) and frontend Vitest component/integration test suite (`npm test`).
  - Builds production frontend static bundle (`npm run build`).
  - Cross-compiles all backend CLI commands (`sentinel`, `sentinel-prune`, `report-summary`, `benchmark-stream`, `evaluate-benchmark`) for `linux/amd64`, `linux/arm64`, and `windows/amd64`.
  - Verifies multi-stage Docker build producing non-root container image and validates containerized health, diagnostics, and static asset serving in isolated container loopback.
  - Executes isolated storage tests, verifying database pruning and HTML audit export generation.
  - Generates a timestamped JSON summary report in `.sentinel/release-week8-*/release.json` recording execution status, platform info, and step outcomes.
- Legacy `check-release-week6.ps1` maintains backward-compatibility or redirects to `check-release-week8.ps1`.
- `-SkipDocker` / `--skip-docker` flag allows rapid local-only validation while explicitly recording partial container validation.

Files expected:
- `scripts/check-release-week8.ps1`
- `scripts/check-release-week8.sh`
- `scripts/release-week8.test.mjs`
- `docs/release-readiness.md`
- `docs/kanban/week-8.md`

---

### W8-03 task details

Description: Create a deterministic defense demonstration seeder and CLI mode that initializes Sentinel with realistic baselines and controlled anomaly scenarios for flawless oral presentations.

Acceptance criteria:
- Dedicated CLI command `cmd/sentinel-demo-seed/main.go` and server flag `--demo-seed` (or `--demo-mode`):
  - Automatically initializes a temporary, isolated SQLite database (e.g. `.sentinel/demo-defense.db`) with pre-approved behavioral baselines for simulated typical devices (workstation, printer, IoT sensor, laptop).
  - Populates evidence for all four canonical deviation scenarios described in `Sentinel.pdf`:
    1. New unapproved device joining the LAN.
    2. Known workstation contacting a suspicious external destination.
    3. High-volume traffic spike exceeding 3x the active-window P95 threshold.
    4. Off-hours activity occurring outside learned UTC activity windows.
  - Generates mock webhook delivery records and pre-configured investigation notes illustrating completed and open triage states.
- Presenters can run a single command (`.\\start.cmd --demo-seed`) and immediately display populated Dashboard, Alerts, Devices, Diagnostics, and HTML Audit export without requiring live traffic generation or waiting for analysis flush cycles.
- Offline-safe: operates completely without network access, external LLM connectivity, or live PCAP capture devices.
- Unit and integration tests verify fixture data generation, database isolation, and API responsiveness.

Files expected:
- `cmd/sentinel-demo-seed/main.go`
- `cmd/sentinel-demo-seed/main_test.go`
- `internal/demo/seeder.go`
- `internal/demo/seeder_test.go`
- `docs/demo-script.md`
- `docs/presentation-demo.md`
- `docs/kanban/week-8.md`

---

### W8-04 task details

Description: Implement capture process supervision and coverage heartbeat synthesis for headless Linux edge deployments, resolving edge learning limitations and refining collector drop metrics.

Acceptance criteria:
- [x] Edge capture supervisor:
  - [x] On headless Linux environments (systemd or Docker), a supervisor routine monitors PCAP streams or NetFlow listener health and generates authenticated coverage heartbeats to `internal/learning`.
  - [x] Enables website-driven live baseline learning and drift analysis in edge environments without requiring the Windows desktop launcher.
- [x] Refined collector telemetry:
  - [x] In `internal/collect/streaming_packet.go` and `internal/health/diagnostics.go`, explicitly separates recoverable capacity backpressure retries from unrecoverable dropped records.
  - [x] Exposes `bufferRetries` (transient backpressure resolved by flush) alongside `droppedRecords` (permanent observation loss due to capacity ceiling).
- [x] Field guide in `docs/edge-deployment.md` updated with end-to-end instructions for edge capture supervisor setup on Raspberry Pi OS (64-bit) and small-office appliances.
- [x] Tests verify heartbeat emission during active PCAP streaming, supervisor recovery upon pipeline pause, and telemetry counter accuracy.

Files expected:
- `internal/collect/supervisor.go`
- `internal/collect/supervisor_test.go`
- `internal/collect/streaming_packet.go`
- `internal/health/diagnostics.go`
- `internal/health/diagnostics_test.go`
- `docs/edge-deployment.md`
- `docs/kanban/week-8.md`

---

### W8-05 task details

Description: Implement an automated end-to-end integration test suite exercising the entire Project Sentinel operational pipeline from packet ingestion to audit report export.

Acceptance criteria:
- Automated end-to-end test harness (`internal/app/e2e_workflow_test.go`):
  1. Starts an in-memory/isolated SQLite backend instance with token authentication enabled.
  2. Streams synthetic PCAP packets representing 30 covered minutes of normal baseline traffic.
  3. Triggers baseline learning candidate generation and approves baseline version 1 via authenticated API.
  4. Injects anomalous packet streams (volume burst and new destination).
  5. Executes scheduled detector evaluation, asserting behavioral changes are detected with correct risk levels and evidence attachments.
  6. Asserts alert dispatcher fires webhook notifications with valid payload format and delivery status is recorded.
  7. Simulates analyst triage: updates finding status to `explained` and attaches investigation notes via `PATCH /api/changes/{id}`.
  8. Exports executive audit summary in HTML format via `GET /api/reports/summary?format=html`, verifying report contains finding counts, risk breakdown, and analyst annotations.
  9. Executes pruning CLI preview and apply, verifying raw observations older than retention are safely pruned while baseline version 1 and finding notes are preserved.
- Test runs in under 30 seconds and requires no external network or live packet devices.

Files expected:
- `internal/app/e2e_workflow_test.go`
- `docs/kanban/week-8.md`

---

### W8-06 task details

Description: Finalize all project documentation, presentation walkthrough scripts, deployment guides, and evaluator materials for the end-of-semester release.

Acceptance criteria:
- Update `README.md` to reflect the complete Week 8 architecture, supported deployment modes (Windows desktop launcher, Linux systemd, Docker Compose, Raspberry Pi edge), and verified capabilities.
- Polished operations guide in `docs/deployment.md` covering token authentication, data retention schedules, webhook configurations, and SQLite maintenance.
- Defense presentation guide in `docs/presentation-demo.md` updated with exact timed milestones (0:00 to 10:00), fallback paths, seeder mode instructions, and model defense question answers.
- Updated `docs/demo.md` and `docs/demo-script.md` ensuring all CLI flags, paths, and environment variable references match Week 8 code.
- Verification that all markdown links across `docs/` resolve correctly.

Files expected:
- `README.md`
- `docs/demo.md`
- `docs/demo-script.md`
- `docs/deployment.md`
- `docs/presentation-demo.md`
- `docs/kanban/week-8.md`

---

### W8-07 task details

Description: Consolidate semester synthesis findings against `Sentinel.pdf` requirements and map the project polishing plan in Week 9.

Acceptance criteria:
- Update `docs/project-synthesis.md` with final Week 8 verification metrics, test coverage statistics, and packaging confirmation.
- Author `docs/kanban/week-9.md` detailing the comprehensive project polishing roadmap:
  - Frontend bundle optimization, code-splitting with `React.lazy`, and resolving the Vite chunk size advisory.
  - Backend SQLite composite index tuning, prepared statement caching, and collector idle footprint reduction.
  - Edge case resilience for network interface drops, sleep/wake recovery, and defensive PCAP decoding.
  - UI copy harmonization, contextual technical tooltips, and deep WCAG 2.1 AA accessibility audit.
  - CLI suite ergonomics, ANSI terminal formatting, progress indicators, and standardized exit codes.
  - Codebase hygiene, dead code retirement, and an operational troubleshooting matrix in `docs/troubleshooting.md`.
- Document known research limitations and recommendations for future academic extensions.

Files expected:
- `docs/project-synthesis.md`
- `docs/kanban/week-8.md`
- `docs/kanban/week-9.md`

---

## Week 8 Acceptance Criteria

- User interface features unified styling, responsive layouts, and sanitized diagnostic telemetry.
- Master release script (`scripts/check-release-week8.ps1`) verifies Go, Vitest, Docker, and cross-compilation targets.
- Deterministic demo seeder (`cmd/sentinel-demo-seed`) enables immediate offline evaluation and defense walkthroughs.
- Linux edge capture supervisor generates verified heartbeats for headless baseline learning.
- Automated end-to-end integration test passes the complete lifecycle from packet ingestion to audit HTML export.
- Documentation and defense demonstration materials are complete, accurate, and reproducible.

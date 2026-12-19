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
    polishing and hardening plan in `docs/kanban/COMP-490/week-9.md`.

## Backlog

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W8-01 | Highest | UI Polish, Visual Consistency, & Diagnostic Telemetry Sanitization | Unified visual hierarchy, spacing, badge density, and empty states across all screens; server-side sanitization of webhook URLs and secrets in diagnostic API responses. |

## Ready

None

## In Progress

None

## Done

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W8-07 | Low | Semester Synthesis, Academic Deliverables, & Week 9 Polishing Plan | Comprehensive evaluation synthesis against `Sentinel.pdf` requirements, final Week 8 release verification metrics (406 Go tests / 818 subtests, 77 Vitest tests, 22 CLI tests, 100% pass), cross-platform packaging confirmation, research limitations and academic extensions in `docs/project-synthesis.md`, and Week 9 project polishing roadmap established in `docs/kanban/COMP-490/week-9.md`. |
| W8-06 | Medium | Operations Manuals, Defense Walkthrough Assets, & Documentation Finalization | Comprehensive, verified documentation across README.md, deployment guide, presentation walkthrough, demo script, and edge operations, with 100% valid markdown links. |
| W8-05 | Medium | End-to-End System Workflow Integration Harness | Continuous PCAP decoding and real application scheduler, authenticated learning/review/approval APIs, webhook payload/delivery persistence, analyst triage, drift approval, snapshot HTML export, and pruning CLI preview/apply preserving baseline and review history. |
| W8-10 | High | Clear discovery, identity and capture-history workflows | Dynamic identification workload instead of misleading completed subnet bars; one all-known-addresses total with capture-history coverage and linked exceptions; persisted discovery evidence presented separately from training traffic; OS-confirmed multi-adapter host grouping without merging unrelated devices. |
| W8-08 | Highest | Live monitoring integrity, network identification and measured telemetry | Evidence-based risk and persisted reasons; explicit delivery-policy exclusions and controlled webhook verification; cross-network identity/presence validation; local OS identity and independent bounded endpoint checks; SSDP/DNS-SD/UPnP metadata and preserved evidence; measured subnet progress and responders; reset generations cancelling stale workers; supported socket-loss counters; consistent SQLite audit snapshots. |
| W8-09 | High | Automatic shared application workflows and progressive live simulation | One-second automatic updates with serialized requests and preserved filters/drafts; clear repeat-search status; visible per-profile/bulk approvals; one imported UI/backend/discovery/classifier path with injectable input providers; empty isolated startup, tapered arrivals and bursts, explicit training, evidence-driven event rates, real bounded buffer fill/flush, measured local webhook/digest delivery and meaningful unavailable/zero states. |
| W8-03 | High | Deterministic Defense Demo Seeder & Evaluator Mode | Standalone deterministic historical reference seeder for evaluator fixtures plus the isolated shared-application launcher; interactive startup now uses empty progressive live input as documented under W8-09. |
| W8-02 | Highest | Unified Week 8 Release Verification & Multi-Platform Smoke Runner | Unified Go/JavaScript/frontend tests, lint/build, all-CLI cross-builds, isolated storage/export smoke, non-root AMD64/ARM64 runtime and edge archive checks. Structured reports and legacy delegation; full and explicit partial modes verified. |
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
- `docs/kanban/COMP-490/week-8.md`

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
- `docs/kanban/COMP-490/week-8.md`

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
- `docs/kanban/COMP-490/week-8.md`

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
- `docs/kanban/COMP-490/week-8.md`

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
- `docs/kanban/COMP-490/week-8.md`

---

### W8-06 task details

Description: Finalize all project documentation, presentation walkthrough scripts, deployment guides, and evaluator materials for the end-of-semester release.

Acceptance criteria:
- [x] Update `README.md` to reflect the complete Week 8 architecture, supported deployment modes (Windows desktop launcher, Linux systemd, Docker Compose, Raspberry Pi edge), and verified capabilities.
- [x] Polished operations guide in `docs/deployment.md` covering token authentication, data retention schedules, webhook configurations, and SQLite maintenance.
- [x] Defense presentation guide in `docs/presentation-demo.md` updated with exact timed milestones (0:00 to 10:00), fallback paths, seeder mode instructions, and model defense question answers.
- [x] Updated `docs/demo.md` and `docs/demo-script.md` ensuring all CLI flags, paths, and environment variable references match Week 8 code.
- [x] Verification that all markdown links across `docs/` resolve correctly.

Files expected:
- `README.md`
- `docs/demo.md`
- `docs/demo-script.md`
- `docs/deployment.md`
- `docs/presentation-demo.md`
- `docs/kanban/COMP-490/week-8.md`

---

### W8-07 task details

Description: Consolidate semester synthesis findings against `Sentinel.pdf` requirements and map the project polishing plan in Week 9.

Acceptance criteria:
- [x] Update `docs/project-synthesis.md` with final Week 8 verification metrics, test coverage statistics, and packaging confirmation.
- [x] Author `docs/kanban/COMP-490/week-9.md` detailing the comprehensive project polishing roadmap:
  - [x] Frontend bundle optimization, code-splitting with `React.lazy`, and resolving the Vite chunk size advisory.
  - [x] Backend SQLite composite index tuning, prepared statement caching, and collector idle footprint reduction.
  - [x] Edge case resilience for network interface drops, sleep/wake recovery, and defensive PCAP decoding.
  - [x] UI copy harmonization, contextual technical tooltips, and deep WCAG 2.1 AA accessibility audit.
  - [x] CLI suite ergonomics, ANSI terminal formatting, progress indicators, and standardized exit codes.
  - [x] Codebase hygiene, dead code retirement, and an operational troubleshooting matrix in `docs/troubleshooting.md`.
- [x] Document known research limitations and recommendations for future academic extensions.

Files expected:
- `docs/project-synthesis.md`
- `docs/kanban/COMP-490/week-8.md`
- `docs/kanban/COMP-490/week-9.md`

---

## Week 8 Acceptance Criteria

- User interface features unified styling, responsive layouts, and sanitized diagnostic telemetry.
- Master release script (`scripts/check-release-week8.ps1`) verifies Go, Vitest, Docker, and cross-compilation targets.
- Deterministic demo seeder (`cmd/sentinel-demo-seed`) enables immediate offline evaluation and defense walkthroughs.
- Linux edge capture supervisor generates verified heartbeats for headless baseline learning.
- Automated end-to-end integration test passes the complete lifecycle from packet ingestion to audit HTML export.
- Documentation and defense demonstration materials are complete, accurate, and reproducible.


### W8-02 implementation and verification

- New shared `scripts/check-release-week8.mjs` with PowerShell/POSIX entry points. Week 6 entry points delegate to it, preserving `-SkipDocker` / `--skip-docker`. No live database or capture is used.
- Runs all script regression tests, `go test -count=1 -timeout 5m ./...`, frontend lint, Vitest and production build, native CLI builds and all `cmd/` cross-builds for Linux AMD64/ARM64 and Windows AMD64.
- Fixture smoke verifies temporary-loopback health/SQLite/static website, JSON/Markdown/HTML exports and pruning preview/apply in a unique disposable database. Inherited Sentinel configuration and Go cross-build settings are removed from fixture/test environments.
- Full mode reuses edge checks for both image architectures, isolated runtime/HTML export and a multi-platform OCI archive; additionally rejects root/unspecified image users. ARM64 is emulated on this verification host, not physical-device qualification.
- `release.json` schema 2 records platform/tool versions, per-step statuses, durations, log paths, failure details, Docker/edge results and completeness. Failed stages remain visible. Explicit Docker skipping records `complete: false`, including a skipped container stage.
- Verified November 10, 2026 local time: full PowerShell run passed, including all 40 frontend tests and both container runtimes. Report: `.sentinel/release-week8-2026-11-11T02-37-53-996Z-26620/release.json` (`docker: passed`, `complete: true`).
- Legacy PowerShell entry point with `-SkipDocker` also passed and correctly recorded partial status: `.sentinel/release-week8-2026-11-11T02-40-19-302Z-26232/release.json`. Initial stopped-Docker preflight failure correctly produced a failed report and nonzero exit. Regression tests cover compatibility, step failure reporting and non-root enforcement; POSIX wrapper syntax checked in isolated Linux shell.
- Existing frontend bundle-size warning remains tracked by W9-01. No live whole-network, physical Raspberry Pi or independent accessibility qualification is claimed.


### W8-03 implementation and verification

Historical implementation record: the fixed CLI dataset remains available; interactive launcher behavior is superseded by the progressive shared-application implementation under W8-09.

- `internal/demo` seeds a new SQLite path exclusively (existing files refused). Four authored example profiles, seven generated days of normal activity and five synthetic device identities. The actual detector generates new-device, new-destination, >3x-volume and unusual-timing findings. Fixed reference time produces identical records/IDs, including across UTC midnight.
- Seeded notes/statuses illustrate open and completed triage. Notification statuses are explicitly simulated; no receiver is contacted. Authored profiles/data do not establish real capture coverage or detection accuracy.
- `cmd/sentinel-demo-seed` supports a new `-database` path and optional RFC3339 `-at`. Default generates a fresh `.sentinel/demo-defense-*` directory. `cmd/sentinel --demo-seed` seeds another fresh DB, binds loopback, disables collectors/discovery/scheduler/retention/AI/webhook/digest settings and serves prepared static assets.
- `.\start.cmd --demo-seed` builds and launches one backend serving the website at `http://127.0.0.1:8080/`; no Vite/capture process. Uses installed/cached dependencies with Go proxy and npm online behavior disabled. Explicit live-database/interface/capture options are rejected. Missing prerequisites fail with setup guidance.
- Runtime exposes `demoMode`, and the website prominently labels synthetic data and simulated notification outcomes. No live collector telemetry is fabricated; Diagnostics displays real SQLite data with collection unavailable. Demo state survives refresh within its own database; relaunch starts a new scenario.
- `docs/demo-script.md` provides setup, walkthrough, CLI and verification commands; README/demo/presentation guides link it.
- Verified November 10, 2026: all Go regressions passed, 12 launcher tests passed, all 40 frontend tests plus lint/build passed. Actual launcher smoke verified five devices/four findings, health/static website, HTML audit simulation labels, ignored inherited live DB/provider/webhook settings, local explanation fallback and owned process-tree cleanup. Evidence: `.sentinel/demo-launch-smoke.json` / `.log`; latest launch logs `.sentinel/demo-launch-1794365725001-26956`.
- Existing frontend bundle-size warning remains W9-01. This demo intentionally does not simulate live learning coverage or persistent three-hour drift proposals.

- Follow-up blank-page fix: same-origin browser module requests are accepted by CORS while mismatched origins/ports remain blocked. Demo readiness now requests built JS/CSS with the browser Origin header and checks status/content type before announcing ready. Regression tests cover the rejection and correct asset serving. The dashboard was visually verified in a browser with five devices, four findings and four baselines after this fix.

- Demo baseline visibility follow-up: Dashboard now displays saved pre-approved profiles in a dedicated Baseline training (demo) panel, with generated history/window counts, version, median/P95, thresholds, destinations/protocols and UTC schedule. Device names navigate to details; the fifth identity remains explicitly untrained. Baseline API metadata is additive; no live learning or approval is fabricated. Component tests cover actual profile loading, missing-baseline handling, navigation and API failure.

- Demo completeness follow-up: 12 dated findings retain the four medium-severity detector scenarios and add explicitly illustrative severity examples for all risk filters/statuses; normal history now contains multiple destinations/protocols and varying volume. Five synthetic identities include private IPs, MACs, classifications/model/service hints and presence examples, with no network probing. Eight saved versions, domain context and an authored actionable drift proposal populate the learning repository; real approval creates version nine. No coverage heartbeat is fabricated.
- Demo sessions isolate view preferences by opaque database-session hash before mounting the website. New runs start without stale filters, while refresh and live-mode preferences are preserved. Preset selection clears conflicting device/risk/status choices. Risk selection clears an incompatible preset. Dashboard recent findings are ordered newest first.
- Browser walkthrough verified Dashboard, populated Alerts, preset reset (medium/laptop to high-only returns four findings), Devices, device detail, destination map, analysis/protocol timeline, local explanation, actual demo drift approval and Settings/storage diagnostics. Frontend tests cover session isolation, preset conflicts and drift interaction. Offline/live operations are distinguished explicitly in Settings and the guide.

- Final demo checks: all Go regressions passed and frontend lint/build plus 45 tests passed. Metadata tests assert private synthetic IPs and simulated classifications; labels and isolated reset are exercised on disposable databases. Settings enables reset with demo-specific wording; restart reseeds after clearing. External collection/AI/delivery counters are intentionally not fabricated.

- Inventory coverage follow-up: demo catalog expanded to 9 identities/8 approved profiles, including a phone, router, smart TV and NAS. Every inventory category has at least one real seeded record with synthetic IP/MAC, service evidence and history; profile/version/domain fixtures scale to 16 versions and 9 domain records. Backend tests assert each category is nonempty and every known identity has supporting baseline/protocol data. Production classification logic and real inventory counts are unchanged.

### W8-08 — Live monitoring integrity, network identification and measured telemetry

Consolidates the former W8-08 through W8-12. Their detailed implementation and verification record is retained below.

#### Severity, delivery, capture quality and snapshot audits

Acceptance: (1) deterministic versioned risk factors and reasons, with conservative critical criteria; (2) explicit notification policy exclusion and consistent defaults; (3) real loopback HTTP success/rejection/timeout/cooldown tests; (4) network-independent identity/presence regressions; (5) ingestion/learning/approval/detection/review/drift/export integration; (6) measured socket losses where supported, unavailable driver counters explicit; (7) transaction-consistent SQLite audit reads and site/report consistency tests. Automated packet fixtures are verification inputs, not evidence of physical adapter capture on every network. Physical deployment checks must be reported separately.

W8-08 implementation and controlled verification completed November 10, 2026 (Pacific): shared Medium notification default and preserved launcher webhook configuration; Low/Medium/High/Critical evidence policy with persisted reasons; explicit policy-exclusion badges; real local webhook success/rejection/timeout/cooldown tests; multiple private IPv4/private IPv6 identity/presence cases; accelerated streaming-PCAP → standard learning → approval → detection → webhook → review → three-hour drift → approval → restart → export regression; dedicated SQLite read snapshots with concurrent writes/label changes; Linux `SO_RXQ_OVFL` receiver counters with wrap handling. Added `scripts/check-live.mjs` / PowerShell entry point and the live verification guide.

Validation: all backend packages passed; Node inventory/learning/launcher checks passed; frontend lint, 51 tests and build passed; real Windows Npcap loopback capture decoded 176 observations / 12,944 captured bytes; Linux socket measurement tests passed in Docker; Linux ARM64 CLI cross-build passed. Latest combined run: `.sentinel/live-check-1794373255771/result.json`.

Scope of evidence: the physical capture was four seconds on a filtered local HTTP port. Multi-hour learning/drift was accelerated, not claimed as a multi-hour physical field test. Unknown device models remain unknown without evidence; unsuccessful probes do not establish powered-off state. Windows live capture-driver losses remain unavailable; Linux receiver overflow and dumpcap's final capture log counters are separate measurements. Whole-network visibility and deployment accuracy still need appropriate capture placement and field evaluation.


#### Responsive live identification and categories (former W8-09)

Completed November 10, 2026 (Pacific). A full native subnet sweep previously preceded all endpoint fingerprinting, leaving even the local computer unclassified while a large sweep ran. Discovery now publishes the operating system's own interface/profile evidence first and runs the broader sweep independently. Observed endpoints are identified in bounded concurrent batches, newest activity first. Status exposes completed/pending identification checks and background sweep activity. The website refreshes pending identities every five seconds without changing page, filters or the general auto-refresh setting.

UPnP discovery tries direct requests and then standard SSDP multicast on the route's local interface. Only responses from the target address are accepted; description URLs must point to that same numeric address, redirects are refused and requests remain bounded. Advertised device roles/models feed the existing classifier. Interface manufacturer alone is not a product category, and generic names or silence still do not establish a device type.

Validation includes a blocked-sweep regression with immediate local computer classification and independent endpoint fingerprinting on three distinct private subnets; interface attribution; controlled SSDP UDP response/URL validation; and a browser-component regression proving categories update without losing the selected page or enabling general refresh. These tests establish pipeline behavior, not complete identification on every physical network. Restart the launcher to use the new discovery engine; no database reset is required.

Verification result: all Go backend/CLI package tests passed; frontend lint, all 52 tests and production build passed. The existing bundle-size warning remains tracked separately. The pictured live service was not reachable during this verification, so exact models/categories on that physical network require checking after restart.


#### Identification progress and evidence clarity (former W8-10)

Completed November 10, 2026 (Pacific). Discovery status adds current-batch total/completed counts and active target addresses independently from cumulative process counters and the subnet-sweep flag. Dashboard and Devices show an accessible labeled progress bar for actual address checks, plus indeterminate network search while its total remains unknown. A completed check explicitly does not mean successful product identification. Inventory summaries distinguish first checks still pending from completed checks with insufficient category evidence. Device names/categories reload when subsequent identification checks finish, preserving page/filter preferences and the general refresh setting.

The explanatory section names actual metadata sources (local OS, reverse DNS, multicast DNS, UPnP and service/model evidence). Product-specific advertised names can outrank generic AirPlay/media capabilities; generic TV product terms cover different brands without storing customer IPs, MACs or personal device names in rules. Exact hardware identity remains qualified when supported only by a name. Generic hostnames and interface vendors still do not fabricate categories.

Validation: backend/CLI regression suite passed; frontend lint, component suite and production build passed. Progress tests cover measured batch totals/active targets, separate indeterminate search, completed-but-unknown messaging, result refresh events, API errors and preparation without fabricated percentages. Backend tests assert progress states across three subnet layouts and TV evidence precedence without inventing model strings. Physical unknown devices require further available metadata; these changes do not claim every device can be identified.


#### Measured search and broader metadata (former W8-11)

Completed November 10, 2026 (Pacific). The indeterminate native progress element previously appeared empty under the custom styling, then disappeared after the sweep. Native subnet discovery now emits actual completed/total address-check counts. The UI retains finished/limited results and responder counts; an animated indicator is used only before a count is available. Counts measure address checks, not how many physical devices exist or have been identified.

Discovery improvements: individual DNS-SD service questions rather than a combined request; multicast queries/listening on the routed LAN interface with bounded time/packet limits; sender and SRV/address ownership checks; correlated PTR/SRV/TXT/address records across separate response messages; service instance names when no friendly-name TXT field exists; additional workstation/file-sharing/web metadata questions; routed reverse-mDNS queries; service-port inspection alongside slow DNS/UPnP work; bounded nested UPnP profile selection and model-number retention. Partial advertisements are merged rather than replacing independent previous evidence. Self-signed certificate subjects are recorded as explicitly unverified clues when TLS validation fails; no HTTP content is fetched through that failed TLS connection. Unknown inventory rows can expand actual service clues.

Physical spot-checks on the active Wi-Fi /22 used bounded read-only inspection without writing the live database. Previously unknown 192.168.4.243 and 192.168.4.29 returned eero-rfa4.local / eero-q765.local and qualified mesh-router classifications. 192.168.4.44 returned android_6h76uy9v.local and a qualified Android-device classification, not an invented phone model. 192.168.4.48 exposed lighttpd, an HTTP 403 page and an unverified certificate subject naming pvs.local / SunStrong Management LLC; no exact category/model was asserted. 192.168.5.7 and 192.168.4.23 did not provide supported product identity during the checks and remain unresolved. Evidence: ignored .sentinel/w8-11-probe/results.json and results-extra.json. The local addresses are test inputs only, not classification rules.

Automated verification covers split-response association, unrelated sender rejection, cancellation, nested descriptions, metadata preservation across restart, generic certificate non-classification and TLS rejection without HTTP content, plus measured/limited/retained progress and visible service clues. Whole-network product-identification completeness is not claimed: hidden/locked metadata, randomized identifiers, sleeping devices and unsupported protocols can require user-confirmed identity or additional accessible device information.

W8-11 verification result: all backend/CLI regressions passed; frontend lint, all 59 tests and production build passed. Existing bundle-size warning remains tracked separately. Live spot checks were read-only and did not alter the running database; restart the launcher to apply the updated collector/discovery implementation.


#### Reset workers and progress together (former W8-12)

Completed November 10, 2026 (Pacific). Network reset previously cleared the persisted identities and current status while discovery's existing sweep/probe goroutines continued publishing their pre-reset counters. Discovery now runs per-reset generations: a reset cancels and joins the old generation, creates new check caches/queues/counters, and starts fresh discovery after the reset cutover boundary. Status includes the reset marker; the learning service rejects late status from older generations atomically against its current reset marker. Reset immediately clears batch/search totals, completed/pending counts, targets, responders, errors and timestamps, and exposes a resetting stage until the new scan starts. Previously observed local OS identity is republished only after the new cutover.

The UI describes the fresh-scan state and distinguishes a completed batch with additional queued addresses from a completed identification pass. The existing reset confirmation/reload remains unchanged. New collection can legitimately increase counters immediately after reset; process-lifetime operational telemetry is a separate measurement.

Validation includes a reset while both sweep and endpoint checks are blocked, cancellation/join and restart with zero counters, late pre-reset progress/results not restoring state, a service-level reset clearing every discovery field and rejecting the old generation, and a frontend regression replacing old filled bars with the fresh-scan state. User databases were not reset for verification; isolated test stores were used.


#### Current telemetry corrections and W8-08 revalidation

A first subnet sweep can legitimately finish before newly arriving devices exist. Input-change notifications now also request a new production-engine sweep, so the completed-pass responder result is refreshed instead of remaining at zero for ten minutes. It remains the measured result for that pass, not a copy of the inventory count. Regression coverage starts empty, observes a real zero-result pass, releases nine endpoints and verifies a new pass reports nine responders.

Synthetic observations now enter the production bounded StreamingBuffer with one-second conversation buckets and five-second flushes. Capacity is measured as 10,000 entries; pending entries grow and drain, preserving comparable-window evidence. Zero occupancy immediately after a flush is valid. Sources without buffer telemetry render Not available rather than a misleading 0/0 gauge. Buffer, reset and risk-distribution regressions cover the new flush behavior.

The simulation bootstrap creates a process-owned loopback webhook receiver and configures the existing alert dispatcher and digest scheduler to use it. Real payloads, HTTP responses and elapsed latency populate saved outcomes and diagnostics. The controlled receiver returns 204 normally and 503 on every fifth valid request, exposing real measured success/failure paths without external delivery. Digests run every minute in this isolated configuration through the existing scheduler/report generator. Retention uses the real 30-day/24-hour policy. Empty initial baselines, no loss or failures yet, insufficient-history Critical and unmeasured physical-driver/socket drops remain legitimate empty/unavailable states; no fabricated nonzero counters are inserted. The global source banner identifies local test delivery.

### W8-09 — Automatic shared application workflows and progressive live simulation

Saved discovery evidence (November 11): device details now present latest persisted discovery response, name evidence source and identification-check time beside captured traffic availability, totals and latest captured source packet. OS-owned interface confirmation is explicitly distinguished from a network response. The display describes latest evidence rather than promising a complete probe event log. Detailed classification/service evidence is collapsible; labels remain directly editable. Regression checks verify metadata survives a database restart without creating observation rows or a baseline, and that the shared UI distinguishes discovery-only, local OS and captured-history cases.

Capture-history UX clarification (November 11): the main count remains all known addresses, with probable-device grouping qualified beneath it. A separate Traffic analysis coverage panel partitions that same list into capture history available and no capture history. Its expandable address list links to details and explicitly explains that discovery responses can establish presence without being saved as capture observations; absence of capture history establishes neither silence nor offline/unidentified status. Baseline coverage is labeled as approved traffic profiles and explains the capture-history requirement. Shared live/simulation presentation and existing counters remain data-driven.

Dynamic identification workload (November 11): supersedes the initial-subnet progress display. The main bar now measures completed checks over currently observed addresses, not possible subnet slots. Newly pending addresses increase its denominator immediately through shared live updates; active checks remain outstanding, and completion returns to a monitoring state without a permanently full bar. Checked-but-unknown counts as a finished check, not a successful category assignment. Subnet pass counts, triggers, response counts and next scheduled search remain in optional activity details. No fake address counts or delayed discovery are introduced. Regression coverage follows a completed 1,022-slot sweep through a new arrival, active identification, and unknown completion.

Discovery presentation simplification (November 11): the common panel now has one progress bar for an active subnet search. Identification uses disjoint observed-address counts (waiting, being checked, type identified, checked but unknown). Repeated current/last batch counters and active targets remain available in collapsed activity details rather than appearing as another whole-network progress bar. Copy explains that addresses are not physical-device counts and that checked-but-unknown is a result, not unfinished work. The same component supplies Dashboard/Devices in live and simulation modes.

Local multi-adapter identity correction (November 11): the previous grouping key was per-interface MAC, so an OS-confirmed virtual IPv6 adapter appeared as another copy of the scanner computer. Current OS-assigned addresses now share one host group across different interface MACs, retaining each interface MAC, related address and address-specific traffic/baseline history. This uses current operating-system ownership, not Hyper-V vendor prefixes, hostnames, customer addresses or a blanket merge of shared MACs. Historical local profiles still require matching recorded interface evidence without conflicting endpoint ownership; remote gateway EUI-64 correlation and proxy safeguards remain unchanged. Regression fixtures cover unrelated subnets, distinct adapter MACs, an unrelated peer sharing the name/frame MAC, grouped presentation and the ungrouped address view.

Consolidates former W8-13 through W8-17. The following historical subsections retain the complete implementation descriptions and validation; later entries supersede earlier design limitations.

#### Automatic live updates (former W8-13)

Implemented November 10, 2026 (Pacific). Removed the optional 30-second refresh setting and the main manual refresh controls. Visible mounted views now share one one-second update clock, with per-request-group serialization, abort on unmount and prompt catch-up when the tab becomes visible again. This is automatic polling rather than a claim of zero-latency server push. Capture flush/analysis intervals still determine when newly collected data becomes available through the API.

Automatically refreshed views include root inventory/findings/health/runtime, dashboard overview and traffic, discovery progress, learning/drift, selected finding details, device baseline/history, network-map activity, behavioral analysis, historical query results within the selected query, diagnostic telemetry and opened digest schedules. Simulation baseline/workflow views use the same cycle. Successful API review/note mutations and learning actions trigger immediate revalidation. AI generation, exports and destructive actions remain explicitly user initiated. Filters, selected devices, historical query ranges and unsaved note drafts are preserved. Unedited notes can reflect newer saved server notes. Unchanged device traffic avoids repeatedly downloading the same raw history.

Verification covers shared clock cleanup, non-overlap while a slow response is pending, immediate post-mutation updates, tab visibility recovery, inventory updates after classification completes, dashboard totals changing without a refresh prop or user action, and server-note updates without overwriting unsaved work. No live database reset or capture configuration changes were needed.

W8-13 verification result: frontend lint, all 66 tests and production build passed. The existing bundle-size warning remains tracked separately. UI data refreshes automatically approximately once per second after the API exposes it; this does not shorten the backend capture flush or analysis intervals.


#### Accessible approvals and clear rechecks (former W8-14)

Removed the obsolete inventory-refresh button. Discovery increments a scan-pass counter within each reset generation. Each search now publishes its actual trigger (initial search, newly observed addresses, or scheduled recheck) and next scheduled time. The shared Dashboard/Devices panel shows progress bars only while work is active, retains finished search counts as a summary, and explains why a new pass restarts its own counter. Idle identification displays checks completed since reset and the last batch result instead of a permanently full current-batch bar. New pending identities replace stale completion with a queued state; active batches have numbered, measured progress. Fast checks can finish between screen updates without fabricated delays. Rechecking preserves existing inventory. Regression coverage includes active-to-complete-to-new-address transitions and production-engine arrival-triggered searches.

Live learning now exposes each address's approval control outside expandable evidence. A selection toolbar allows selecting all ready profiles and approving selected profiles sequentially using the existing validation API. Ineligible, approved and still-learning profiles cannot be selected/approved. Partial successes remove successful selections and retain failures with an error for retry; new learning/cancel actions clear selection and operation messages. Profiles are not approved automatically merely by being selected or discovered.

Validation covers visible approval placement, ready-only bulk requests, partial failure/retry selection, periodic search labeling, and removal of the obsolete refresh button. Discovery, learning and API regression tests passed; frontend lint/component tests and build were run. User live baselines were not approved during verification.


#### Shared continuing input and selection (former W8-15)

Replaced the separate static simulation baseline/workflow panels with the same LearningPanel used by live capture. Removed the simulation-specific device API wrapper and fabricated diagnostics/digest responses. The simulator now implements the collector interface: it supplies synthetic observations and identity evidence every second, source coverage heartbeats, normal traffic during training, and repeating volume/destination deviations outside training. The existing App ingestion, stored-window aggregation, learning, review, approval, detection, risk policy, review, drift and reports process this input. Completed live windows always read stored observations, including for a non-streaming collector.

A visible selection list above baseline cards provides individual checkboxes synchronized with the card controls. Removed the remaining Diagnostics refresh action; telemetry updates through the shared automatic update clock. Seeded historical scenarios remain reproducible, while newly generated findings use the actual detector and severity policy. Actual process diagnostics are not replaced by historical notification examples.

Simulation stays isolated from the user's live database and network. Identity and traffic input are authored; source coverage is synthetic, not evidence of physical packet capture. External AI, webhook delivery and LAN probes remain disabled by the isolated launch configuration. Digest status now reflects that actual configuration rather than a fabricated schedule. Existing history can illustrate outcomes, but new external deliveries are not claimed. The shared drift evaluator retains the live three-hour requirements; it is not accelerated or separately reimplemented.

Validation: accelerated-clock collector integration exercises real training, review, approval, subsequent detector-generated volume findings, and fresh collection after reset. Frontend regression checks individual selection synchronization and diagnostics updating without a manual control. Full checks recorded after implementation.

W8-15 verification result: all Go backend/CLI regression packages passed. Frontend lint, 65 component/helper tests and production build passed (existing bundle-size warning remains). An isolated built server served the website with HTTP 200, advanced synthetic observations from 9 to 36 in three seconds, and accepted the real learning-start API with healthy synthetic source coverage. The test server was stopped; no user live data was reset or approved.

W8-15 launcher/helper validation: all 22 inventory, learning-grouping, launcher and release-helper Node tests passed with local HTTP test ports enabled.


#### One engine and renderer with input injection (former W8-16)

The previous implementation still synthesized discovery progress in the collector and used simulation checks to change feature text, hide the subnet-search block and change settings/reset/digest rendering. Those shortcuts did not satisfy the single-application requirement.

Discovery now exposes an Inputs boundary for OS/network responses. Native discovery and the simulator both enter RunWithInputs, which invokes the same runEngine/runEpoch implementation for subnet-search progress, endpoint batching, rechecks, cancellation, reset generations and persistence. Synthetic input implements a bounded fixture network/probe responder; it does not publish engine status. Fixtures supply protocol-shaped advertisements/models to the production classifier. Removed the demo-only classification override.

Feature components no longer read demoMode or synthetic-engine flags. The only frontend demoMode branch is the global provenance banner. Capability data determines whether the shared discovery/reset features are available, as it does for any source. Dashboard, Devices, learning, diagnostics, settings, digest status and reset use their existing common components and styles. View storage is isolated by session without injecting a different default selected address. Menu expansion remains a saved user preference; URL-specific browser zoom is outside the application's rendering path.

Verification compares complete Dashboard/Settings feature markup and the Devices page (including expanded saved filters) with identical data/preferences and either runtime mode. A backend integration test runs the actual discovery engine with synthetic responses and verifies intermediate search progress, completed search, completed nine-address batch and advertised printer classification. Full regression results recorded after execution.

W8-16 verification result: all Go backend/CLI packages passed; frontend lint, 67 tests and production build passed. New parity tests compare identical feature markup across modes for Dashboard, Settings and Devices with saved expanded filters. An isolated rebuilt-server smoke check confirmed the production discovery engine completed 254 fixture address slots, found nine responders, completed nine endpoint checks, exposed the common collection capability and classified the printer as advertised through the normal device API. Test server stopped afterward; user network databases were untouched. Existing bundle-size warning remains.


#### Empty progressive simulation and actual risk assignment (former W8-17)

The --demo-seed launcher now starts the common application on a fresh empty database instead of invoking the historical seeder. Initial inventory, findings, approvals and learning history are empty. A deterministic input timeline releases nine endpoints in the first six seconds, then slower arrivals and occasional bursts, up to 72 endpoints. Observations and discovery responses use the same timeline. New input addresses wake the shared discovery engine via an input-change notification; the engine still owns checks, progress, rechecks and reset generations. Reset restarts the arrival epoch with no pre-approved baselines. Process-lifetime diagnostic counters remain process-lifetime measurements.

Users must start, review and approve learning using the shared live controls. Normal input is used during learning; after approval, rotating novelty, moderate excursions, large transfers and rare extreme novel transfers are emitted at progressively lower rates. The production detector and behavioral-risk-v1 policy assign severity. No findings or risk values are inserted by the generator. Critical still requires a mature approved schedule and off-hours evidence; short learning cannot legitimately demonstrate that state. Its candidate opportunity is every thirty minutes, versus eight-minute large-transfer, two-minute moderate-volume and thirty-second novelty cadences. Window aggregation and approvals determine actual counts; a fixed ratio is not promised.

The fixed historical CLI seeder remains available for repeatable evaluation fixtures but is no longer part of normal simulation startup. The guide now documents fresh discovery, manual training, event rates and Critical prerequisites. Tests exercise zero startup, taper/bursts, absence of automatic training/approval, shared learning-to-monitoring integration, low > medium > high generated findings with no premature Critical, fresh post-reset arrivals, and rare extreme input producing Critical only when the real mature-schedule conditions are supplied in an isolated test fixture.

W8-17 verification result: all Go backend/CLI packages and all 22 launcher/helper tests passed. The accelerated integration checks confirmed the requested ordering of low/medium/high finding counts after real approval and no premature Critical. A rebuilt isolated server was checked from startup through progressive arrivals and untrained baseline state; no user live database or approvals were changed. Frontend component code and styles were unchanged for this task.


### W8-05 implementation and verification

Completed the authenticated integration harness in `internal/app/e2e_workflow_test.go`. A single continuous PCAP pipe supplies normal traffic for 31 replayed covered minutes and three hours of changed destination/volume activity. The production application ingests those packets, learning review/approval and drift approval pass through authenticated HTTP handlers, and the production scheduled analysis loop creates evidence-bearing findings and dispatches real loopback webhooks. Unauthorized reads and mutations are rejected. The test persists an analyst explanation/note through PATCH, downloads snapshot HTML through GET, then executes the actual pruning CLI twice (preview and apply). Current/previous baseline versions, embedded evidence and review notes remain intact after raw data pruning. Replay clocks are injectable at the API/scheduler boundary; production defaults remain wall time. First successful run completed in 7.31 seconds with 360 findings and 7 measured deliveries, within the 30-second target. Fixture timestamps/receivers do not qualify physical field capture.


### Final consolidated verification

W8-05 and the expanded W8-08 are complete. Full Go backend/CLI regressions passed, including the authenticated PCAP-to-learning-to-drift-to-review-to-HTML workflow and actual pruning CLI preview/apply. The targeted harness passed again with explicit Low novelty / Medium volume severity assertions in 4.54 seconds. Frontend lint, all 68 tests and production build passed; all 22 launcher/helper checks passed. Existing Vite bundle-size advisory remains tracked separately.

An isolated rebuilt server confirmed nonzero measured occupancy with 10,000-entry capacity, nonzero responders after new arrivals, and an enabled digest schedule that successfully sent a real HTTP report to its process-owned loopback receiver. Persisted schedule records confirm sent == attempted, zero failures and no delivery error. The initial PowerShell probe falsely reported digest failure because automatic JSON date parsing produced a DateTime rather than a string; verification was corrected against the stored timestamp. Evidence: `.sentinel/monitoring-audit-bd8bd4c9a95f4851902526279442f723/result.json`. The test service was stopped. No user live network database was cleared, pruned, trained or approved.

Zero-state audit: an empty startup, no baselines before explicit approval, no failed delivery before a failed HTTP response, no packet loss under normal load, no Critical without mature evidence, a just-drained buffer and unavailable physical driver/socket measurement are legitimate states. They are not filled with authored counters. All ten former backlog rows W8-08 through W8-17 now exist as two combined task rows, W8-08 and W8-09; detailed implementation and verification history remains in the grouped subsections above.


### W8-10 — Clear discovery, identity and capture-history workflows

Discovery-only simulation and optional AI follow-up: three protocol-response endpoints enter the shared discovery inventory without traffic observations; two subsequently emit captured input after 45/90 seconds while one remains discovery-only. Actual storage/API totals drive coverage transitions and learning eligibility. The simulation launcher and isolated config preserve explicitly supplied AI credentials, endpoint, model and timeouts for the existing user-triggered explanation service, while excluding live databases, physical capture and external notification destinations. Tests exercise discovery-to-capture API transitions and AI authentication/model forwarding against a local controlled provider; real provider availability is not implied by the fixture test.

Simulation timing follow-up: simulated identity responses now take a deterministic 3–5 seconds instead of 100 milliseconds. Search replies carry presence evidence only, leaving name/model classification pending until its actual simulated query returns. The shared four-worker engine, cancellation and progress renderer remain unchanged. Integration checks verify early batches contain both queued and active addresses without premature metadata; live network timing is unaffected.

Status: Done. Completed November 11, 2026 (Pacific).

Problem: subnet-search completion, repeated identification batches, traffic-only totals and discovery-only inventory totals looked contradictory. The local computer could also appear twice because its physical and virtual adapters had different MACs. Device details did not clearly distinguish saved discovery evidence from traffic available for behavioral analysis.

Delivered:
- Identification progress uses known addresses with outstanding checks. New arrivals expand the denominator; finished checks return to monitoring instead of leaving a permanently full bar. Waiting, active, identified and checked-but-unknown states remain distinct. Subnet slot counts, triggers, schedule and batch counters are optional details.
- The main dashboard count and identification use the same known-address list. Probable device groups remain qualified because one device can have several addresses. A separate coverage panel shows capture history available versus unavailable, with links to each address lacking capture history.
- Coverage text explains that captured packets and network discovery can both establish addresses, while discovery replies need not become saved capture observations. No capture history does not establish silence, offline state or failed identification.
- Device details show latest persisted discovery response, name source and identification-check time alongside captured totals and latest captured source packet. Local OS confirmation is distinguished from a discovery reply. Detailed service evidence is collapsible. This is latest evidence, not a complete request-by-request event log.
- Current OS-confirmed adapters share one computer group even with different physical/virtual MACs. Each MAC and address history is retained. Hostnames, manufacturer prefixes and incidental frame MACs cannot establish ownership; existing remote IPv4/IPv6 and shared-proxy safeguards remain.
- Live and simulation use the same components and identity pipeline. No fabricated progress, baseline approvals or capture observations were added.

Verification: all 73 frontend tests, lint and production build passed. Targeted backend identity/grouping checks and six inventory helper checks passed. A persistence regression confirms discovery metadata survives restart without creating traffic rows or a baseline. UI regressions cover 29 traffic addresses versus 31 known addresses, linked no-history exceptions, new identification work after a completed subnet sweep, OS confirmation and discovery-only evidence. Tests used isolated fixtures and did not reset user network data. The existing frontend bundle-size warning remains outside this task.

The November 11 follow-up notes retained under W8-09 provide chronological implementation context; this task records their final combined deliverable. References labeled “former W8-10” through “former W8-17” describe tasks consolidated into W8-08/W8-09. The current board uses consecutive numbering, with this new follow-up assigned W8-10.

Explanation continuity follow-up: Alerts review and Behavioral Analysis now retain generated explanations by stable finding ID, rather than remounting and discarding them whenever live evidence or notification updates change the finding timestamp. Pending generation survives updates; newer finding information produces a visible regenerate notice. Failed regeneration retains the prior answer, and changing findings never displays another finding's answer. Regression checks cover live updates during and after generation, switching findings, reopening the shared component and provider failure.

Review-dialog regression follow-up: the explanation and notes editor now have distinct, stable React keys. Using the same finding ID as both sibling keys caused repeated live updates to leave duplicate explanation sections. A regression exercises 20 successive API updates in the actual Alerts dialog, asserting one explanation, one notes editor, retained generated text and no duplicate-key warnings.


### W8-06 implementation and verification

- **README.md Overhaul**:
  - Replaced outdated in-progress milestones with complete chronology through Week 8 RC.
  - Dedicated architectural matrix documenting the four verified operational deployment modes: Windows Desktop Launcher (`start.cmd`, `start.cmd --demo-seed`), Linux Systemd Appliance (`packaging/systemd/sentinel.service`), Docker & Compose multi-platform containerization, and Raspberry Pi Edge Appliance (`docs/edge-deployment.md`).
  - Summarized all 8 verified capabilities: passive metadata ingestion, non-parametric baseline profiling, 4 canonical anomaly rules, reversible drift proposals, decoupled AI explanations with local fallback, operational alerting and weekly digests, automated SQLite maintenance, and high-integrity 1-second auto-sync UI.
  - Full CLI utility mapping (`cmd/sentinel`, `cmd/sentinel-demo-seed`, `cmd/sentinel-prune`, `cmd/report-summary`, `cmd/import-pcap`, `cmd/train-baseline`, `cmd/evaluate`, `cmd/evaluate-benchmark`).
  - Exhaustive environment variables reference matching `internal/config/config.go`.

- **Operations & Deployment Guide (`docs/deployment.md`)**:
  - Detailed token authentication operational lifecycle: `SENTINEL_AUTH_ENABLED`, `SENTINEL_AUTH_TOKEN`, `SENTINEL_AUTH_REQUIRE_READ`, HTTP `Authorization: Bearer <token>` headers, frontend Settings modal integration, and server-side secret sanitization in `GET /api/health/diagnostics`.
  - Comprehensive data retention schedules: `SENTINEL_RETENTION_DAYS`, `SENTINEL_RETENTION_INTERVAL`, `cmd/sentinel-prune` preview vs apply modes, transaction batching (`-batch`), and exact data boundaries (pruned raw observations vs permanently preserved baselines, findings, triage notes, and device identities).
  - Real-time and scheduled webhooks: `SENTINEL_ALERT_*` notification payloads, 1-hour deduplication cooldown, severity escalation bypass, reopened finding bypass, and `SENTINEL_DIGEST_*` weekly HTML digest delivery with idempotency and retry semantics.
  - SQLite maintenance: `WAL` journal mode concurrency, POSIX/NTFS filesystem locking requirements, freelist page reuse post-pruning, online hot backup APIs, and offline `VACUUM` compaction.

- **Defense Presentation Guide (`docs/presentation-demo.md`)**:
  - Rigorously structured exact timed milestones (0:00 to 10:00):
    - `0:00 - 1:30`: Problem Definition & Passive Metadata Architecture.
    - `1:30 - 3:00`: Turnkey Launch & Seeder Mode (`start.cmd --demo-seed`).
    - `3:00 - 5:00`: Device Inventory, Multi-Adapter Grouping & Accessible Baseline Approval.
    - `5:00 - 7:00`: The 4 Canonical Anomalies & Live Triage/Investigation Notes.
    - `7:00 - 8:30`: Executive HTML Audit Reports, Baseline Drift & System Diagnostics.
    - `8:30 - 10:00`: Packaging, Edge Architecture, Evaluation Metrics & Q&A.
  - Four contingency fallback paths: port collisions, Wi-Fi isolation blocks, AI provider timeouts/failures, and Docker unavailability.
  - Detailed operational instructions for both `cmd/sentinel-demo-seed` (deterministic fixed reference generator) and `start.cmd --demo-seed` (progressive live timeline simulation).
  - Deep-dive model defense answers to 8 tough evaluator questions addressing passive metadata vs DPI, explicit human approval vs blind trust, statistical baselines vs black-box AI, anomaly vs attack semantics, alert fatigue mitigation, MAC randomization, ARM64 emulation vs hardware qualification, and data retention guarantees.

- **Demo & Walkthrough Harmonization (`docs/demo.md` and `docs/demo-script.md`)**:
  - Eliminated hardcoded developer filesystem paths in favor of standard repository paths.
  - Synchronized all CLI flags, paths, environment variables, and REST endpoints to Week 8 code.
  - Documented progressive arrival curves, event generation cadences, real Critical finding prerequisites, and memory buffer diagnostics.

- **Markdown Link Verification**:
  - Automated recursive link validator audited all markdown files across `docs/` and root `README.md`. Verified that 100% of relative links resolve to existing files and valid anchors (0 broken links).

### W8-07 implementation and verification

- **Semester Synthesis & Academic Requirements Consolidation**:
  - Directly reviewed and evaluated the system against `Sentinel.pdf` requirements in `docs/project-synthesis.md`.
  - Re-articulated the core research question: *"Can historical behavioral analysis make significant changes in a small network easier to identify and understand than conventional network monitoring alone?"*
  - Documented complete architectural alignment across target users (small-office administrators, non-specialist IT staff), the behavioral analysis layer focus ("what changed relative to historical behavior"), non-malicious anomaly triage posture, decoupled AI explanation architecture with local fallback, and passive Layer 3/Layer 4 metadata observation boundaries.
  - Preserved the canonical 5-seed comparative experiment results (Seeds 42–46: 1.00 Precision, 1.00 Recall, 1.00 F1 on behavioral detectors vs. 0.20 / 0.25 / 0.222 on static threshold comparator) and comparator threshold sensitivity analysis.

- **Final Week 8 Verification Metrics**:
  - Go Backend Test Suite: 406 test functions (818 subtests) across 15 packages (100% passing, 0 failures).
  - Frontend Vitest Suite: 77 tests across 16 test files (100% passing).
  - CLI & Launcher Suite: 22 tests across 4 test files (100% passing).
  - End-to-end Integration Harness (`internal/app/e2e_workflow_test.go`): passes in 4.54s (well under the 30s target), verifying the complete pipeline from packet streaming to learning, drift proposal, authenticated approval, detection, webhook delivery, triage note persistence, HTML audit export, and CLI pruning.
  - Frontend static analysis: ESLint with strict TypeScript rules passes with 0 errors and 0 warnings. Production Vite build completes in ~0.4s.

- **Cross-Platform Packaging Confirmation**:
  - Full cross-compilation matrix validated for all 5 CLI binaries across `linux/amd64`, `linux/arm64`, and `windows/amd64`.
  - Multi-stage Docker packaging confirmed for `linux/amd64` and `linux/arm64` producing non-root container images (`UID 10001:10001`).
  - Diagnostic endpoint secret sanitization confirmed (`GET /api/health/diagnostics` scrubs query parameters and userinfo credentials).

- **Research Limitations & Future Academic Extensions**:
  - Fully documented known limitations: single-adapter physical capture visibility vs full-network mirror ports, encrypted payload boundaries (TLS 1.3/ECH), MAC address randomization dynamics, synthetic workload scope vs longitudinal enterprise deployments, and absence of formal human-subject cognitive usability studies.
  - Outlined four concrete future academic directions: router/gateway firmware probes (OpenWrt/pfSense/eBPF), enterprise RADIUS/802.1X/DHCP correlation, multi-sensor federated edge aggregation, and formal HCI user studies on analyst decision efficiency and alert fatigue mitigation.

- **Week 9 Polishing Plan Definition**:
  - Formulated the comprehensive Week 9 roadmap in `docs/kanban/COMP-490/week-9.md` encompassing 8 detailed tasks:
    - W9-01: Frontend bundle optimization, code-splitting with `React.lazy`, and Vite chunk size resolution.
    - W9-02: Backend concurrency, SQLite composite index tuning, prepared statement caching, and collector idle footprint reduction.
    - W9-03: Edge case resilience for network interface drops, sleep/wake recovery, and defensive PCAP parsing.
    - W9-04: UI copy harmonization, contextual technical tooltips, and deep WCAG 2.1 AA accessibility audit.
    - W9-05: CLI suite ergonomics, ANSI terminal formatting, progress indicators, and standardized exit codes.
    - W9-06: Codebase hygiene, dead code retirement, and static analysis hardening.
    - W9-07: Operational troubleshooting matrix in `docs/troubleshooting.md` and packaging verification.
    - W9-08: Configurable email alerts, grouped finding digests, and scheduled audit delivery.

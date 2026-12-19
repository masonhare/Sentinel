# Week 7 - Operational Observability, Quality Assurance, and Release Synthesis

## Overview

Week 7 elevates Project Sentinel from a containerized, token-authenticated prototype
into an operationally observable, accessibility-compliant, and empirically defended
network behavioral monitoring system.

While previous milestones established metadata capture, baseline learning, multi-day
comparative evaluation, operational webhook alerting, and production packaging, Week 7
closes critical operational feedback loops. Specifically, it exposes alert dispatch
telemetry and delivery status indicators to operators, hardens frontend triage UX with
rigorous component tests and WCAG accessibility compliance, visualizes real-time collection
and storage diagnostics, supports non-destructive baseline drift re-learning, and synthesizes
all evaluation metrics into final release demonstration artifacts.

### Milestone Scope & Boundaries

- **Focus**: Operational notification delivery feedback (API and UI badges), automated
  frontend test suites (component, integration, accessibility), live diagnostics dashboard,
  continuous baseline drift detection, executive HTML audit reporting, edge appliance
  packaging (`linux/arm64`), and final thesis defense materials.
- **Out of Scope for Week 7**: Active in-line packet filtering or firewall modifications.
  Sentinel strictly adheres to its design philosophy as a passive, privacy-preserving,
  non-intrusive behavioral observer.

## Prioritization Rationale

- **Highest — W7-01 (Operational Notification Delivery Status API & UI Indicators):**
  Directly closes the alert feedback loop identified during Week 5 and 6 triage reviews.
  The alert dispatcher previously tracked deliveries in internal memory; operators need
  clear visibility into whether an alert was successfully delivered, throttled by cooldown,
  or failed due to endpoint errors.
- **High — W7-02 (Frontend Quality, Accessibility, & Workflow Test Suite) & W7-03 (Live System Diagnostics & Telemetry Dashboard):**
  - **W7-02:** Fulfills the Week 7 frontend milestone (`docs/kanban/frontend-weekly-plan.md`)
    by establishing automated unit/component tests, end-to-end review workflow coverage,
    keyboard navigation focus traps, and WCAG 2.1 AA accessibility standards.
  - **W7-03:** Connects the W6-06 backend diagnostics endpoint (`GET /api/health/diagnostics`)
    to an intuitive operator telemetry interface showing buffer saturation, packet drop rates,
    SQLite WAL metrics, and webhook latencies in real time.
- **Medium — W7-04 (Automated Baseline Drift Detection & Re-baselining Proposals) & W7-05 (Executive Audit HTML Export & Scheduled Digest Dispatch):**
  - **W7-04:** Accommodates legitimate, gradual evolution in device behavior (e.g., expanded
    work hours or new cloud vendor endpoints) through reviewable re-baselining suggestions
    without requiring disruptive full network resets.
  - **W7-05:** Transforms raw finding statistics into presentation-ready HTML/PDF audit
    summaries and automated weekly digest webhooks for non-technical administrators.
- **Low — W7-06 (Edge Appliance Packaging & Field Deployment Guide) & W7-07 (Project Synthesis, Empirical Validation Defense, & Demo Script):**
  - **W7-06:** Expands platform readiness to ARM64 appliances (Raspberry Pi 4/5, small-office
    appliances) with dedicated port-mirroring / SPAN tap guides.
  - **W7-07:** Consolidates multi-day benchmark data and detection accuracy metrics into
    conclusive documentation defending the core research question in `Sentinel.pdf`..

## Backlog

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
None

## Ready

None

## In Progress

None

## Done

| ID | Priority | Task | Outcome | Completed |
| --- | --- | --- | --- | --- |
| W7-07 | Low | Project Synthesis, Empirical Validation Defense & Demo Script | Evidence-backed synthesis, five-seed/sensitivity and streaming snapshot, repeatable evidence command, qualified metrics and timed presentation/demo with failure fallbacks. | Week 7 |
| W7-06 | Low | Edge Appliance Packaging (ARM64 / Raspberry Pi) & Field Guide | Explicit AMD64/ARM64 builds, tested runtime images and multi-platform OCI archive; authenticated edge Compose templates and mirror/TAP field guide. Physical appliance performance remains unqualified. | Week 7 |
| W7-05 | Medium | Executive Audit HTML Export & Scheduled Digest Dispatch | Standalone printable HTML with inline charts, dashboard/API/CLI exports and opt-in durable weekly JSON/HTML webhook digests with retries and status. | Week 7 |
| W7-04 | Medium | Automated Baseline Drift Detection & Re-baselining Proposals | Covered-window drift analyzer with durable proposals, dashboard review/approve/dismiss, version-preserving approval and stale/expired guards. | Week 7 |
| W7-01 | Highest | Operational Notification Delivery Status API & UI Indicators | Persists alert dispatch outcomes (`delivered`, `suppressed_cooldown`, `failed`, `queued`, `none`) in core types and SQLite database with backward-compatible schema migration; exposes notification fields across `GET /api/changes` endpoints; implements `POST /api/alerts/test` for live sink validation; renders status badges with hover tooltips in finding review modals and table rows; activates interactive "Send test alert" control in Settings. | Week 7 |
| W7-02 | High | Frontend Quality, Accessibility & Workflow Test Suite | Automated component and triage workflow test harness using Vitest, React Testing Library, and jsdom (29 test cases across 4 suites); unit coverage for `NotesEditor`, `BaselineComparison`, and `ExplanationCard`; end-to-end triage integration testing with reviewer persistence; WCAG 2.1 AA color contrast compliance (muted text ratio raised to 5.51:1/6.01:1); keyboard focus trap and Escape dismissal in `ReviewDialog`; dynamic ARIA live regions and labels; responsive layout verification across mobile, tablet, and desktop breakpoints. | Week 7 |
| W7-03 | High | Live System Diagnostics & Operational Telemetry Dashboard | Real-time diagnostics dashboard embedded into Service Settings and Topbar navigation; streams collection buffer capacity gauge with >80% warning state, packet ingestion & drop rates per second, live flush cadence and failures; visualizes SQLite database size, WAL growth indicator, row counts by table, freelist page vacuum status, and retention policy; monitors webhook dispatcher delivery counters, HTTP latency, and sanitized webhook URL preview; clean 5-second polling cadence with automatic pause on document visibility change and zero polling leak. | Week 7 |

---

### W7-01 task details

Description: Add persistent tracking and API exposure for operational alert delivery outcomes, providing operators with visual feedback in the finding review interface and settings.

Acceptance criteria:
- Extends the alert dispatcher and finding store to track notification lifecycle state: `NotificationStatus` (`none`, `queued`, `delivered`, `suppressed_cooldown`, `failed`), `NotifiedAt` timestamp, and `NotificationError` details.
- SQLite finding schema migration adds notification audit columns preserving backward compatibility with existing databases.
- `GET /api/changes` and `GET /api/changes/{id}` serialize notification fields in camelCase JSON.
- `POST /api/alerts/test` triggers a controlled test alert to all configured sinks with validation feedback, activating the disabled "Send test alert" control in Settings.
- Finding detail modal in `frontend/src/pages.tsx` renders a visual notification status badge with tooltip details (e.g., "Delivered to alert sinks at ...", "Suppressed by cooldown period", "Delivery failed: ...").
- Unit and HTTP integration tests verify notification persistence, retry handling, status serialization, and UI rendering.

Files expected:
- `internal/core/change.go`
- `internal/alert/dispatcher.go`
- `internal/alert/dispatcher_test.go`
- `internal/store/sqlite_change.go`
- `internal/httpapi/changes.go`
- `internal/httpapi/alerts.go`
- `internal/httpapi/alerts_test.go`
- `frontend/src/api/types.ts`
- `frontend/src/api/client.ts`
- `frontend/src/pages.tsx`
- `frontend/src/Settings.tsx`
- `docs/kanban/COMP-490/week-7.md`

---

### W7-02 task details

Description: Build a comprehensive automated test and quality assurance suite for the frontend application covering critical triage flows, accessibility standards, and responsive viewports.

Acceptance criteria:
- Setup automated component and integration testing harness in `frontend/` (Vitest, React Testing Library, jsdom).
- Test coverage for core triage components:
  - `NotesEditor`: verifies note saving, character limit warnings, empty note clearing, and disabled preview mode.
  - `BaselineComparison`: verifies expected vs. observed diff rendering for volume spikes, destination anomalies, and off-hours activity.
  - `ExplanationCard`: verifies AI vs. template source attribution and local fallback warnings.
- End-to-end triage integration tests: verifies selecting a finding, inspecting evidence, transitioning review status (`reviewing` -> `explained`), and persisting reviewer identity.
- Accessibility verification:
  - Keyboard navigation: complete focus order traversal, modal focus trapping in `ReviewDialog`, and `Escape` key dismissal.
  - ARIA attributes: `aria-expanded`, `aria-label`, and `aria-live` announcements for dynamic filter updates and save operations.
  - Contrast audit ensuring all text and severity badge tones meet WCAG 2.1 AA ratios (4.5:1 for normal text).
- Responsive breakpoint checks verifying usable layout across mobile (375px), tablet (768px), and desktop (1280px).

Files expected:
- `frontend/src/test/setup.ts`
- `frontend/src/components/BaselineComparison/baselineHelpers.ts`
- `frontend/src/components/NotesEditor/NotesEditor.test.tsx`
- `frontend/src/components/BaselineComparison/BaselineComparison.test.tsx`
- `frontend/src/ExplanationCard.test.tsx`
- `frontend/src/pages.test.tsx`
- `frontend/package.json`
- `frontend/vite.config.ts`
- `docs/kanban/COMP-490/week-7.md`

---

### W7-03 task details

Description: Build an interactive operational diagnostics and telemetry view in the frontend consuming real-time pipeline metrics from `GET /api/health/diagnostics`.

Acceptance criteria:
- New System Diagnostics panel accessible via Service Settings or Topbar navigation.
- Collection telemetry:
  - Streaming buffer gauge indicating capacity usage (e.g., 2,450 / 10,000 entries) and warning states when exceeding 80%.
  - Total packets ingested and dropped observation counter with rate per second.
  - Live capture flush cadence and latency metrics.
- Storage telemetry:
  - SQLite database size and WAL file growth indicators.
  - Total row counts for observations, baselines, and findings.
  - Incremental vacuum and retention status.
- Alert dispatcher telemetry:
  - Webhook delivery counters (total queued, delivered, failed).
  - Last delivery timestamp, target URL preview (sanitized), and HTTP response latency.
- Clean polling cadence (e.g., 5s refresh) with automatic pause when the browser tab is hidden.

Files expected:
- `frontend/src/DiagnosticsPanel.tsx`
- `frontend/src/DiagnosticsPanel.css`
- `frontend/src/ServiceSettings.tsx`
- `frontend/src/api/types.ts`
- `frontend/src/api/client.ts`
- `docs/kanban/COMP-490/week-7.md`


### W7-04 implementation and verification

- Runs at startup and every 15 minutes for live-capture learning services. Skips active learning. Reads the three most recent complete UTC hours, ending before the capture flush grace period. Queries have a two-minute deadline; failed scans retry and expose a generic error in learning status.
- Each hour requires at least 54 fully covered one-minute windows and five active minutes. Evidence must be later than the current baseline's training and build times. Only identities within the selected capture LAN qualify.
- Proposes new destinations/protocols present in all three hours, or an active-window P95 byte rate at least 1.5x (or at most 1/1.5x) the approved rate in every hour. Byte rates normalize different measurement-window sizes. Isolated spikes and missing coverage do not qualify.
- Proposals are evidence of persistence, not proof that activity is legitimate. The candidate includes all covered training-window destinations/protocols; users must review its full contents. Three hours are insufficient for relearning weekly schedules, so current activity-hour rules remain unchanged.
- Dashboard > Live baseline learning > Baseline drift review shows old/proposed volume, window durations, candidate evidence, reasons and decision history. GET `/api/live/learning` exposes `drift`, `driftCheckedAt`, and `driftError`.
- POST `/api/live/learning/drift-approve` or `/drift-dismiss` accepts `{"target":"proposal-id"}` and follows configured mutation auth. Approval atomically writes the replacement and appends history through the existing learning repository; previous versions, observations, findings and notes are retained. Dismissal changes no baseline.
- Changed baselines/identity links, active learning and proposals older than 24 hours block approval. Pending proposals are frozen and must be dismissed before replacing them. Identical reasons for a given baseline are deduplicated per UTC day, including dismissed decisions; continued drift can produce a new proposal on a later day.
- Memory/SQLite tests cover coverage gaps, isolated spikes, proposal deduplication, explicit approval, previous versions, restart persistence, stale/expired rejection and dismissal; HTTP tests verify auth and request validation; frontend tests verify explicit actions and rejected approvals.


### W7-05 implementation and verification

- HTML uses the existing audit summary, preserving its historical-period and capture-visibility limitations. Includes executive totals, an inline SVG risk chart, resolution metrics, inventory, baseline drift and findings/review notes. Network/analyst strings are escaped by html/template. No JavaScript or external resources. Print CSS supports browser Print > Save as PDF; a native PDF renderer is not included.
- GET `/api/reports/summary?format=html` supports the existing start/end parameters and read-auth policy, with attachment/no-store/CSP headers. `cmd/report-summary -format html` exports the same format; `SENTINEL_AUTH_TOKEN` supplies CLI bearer auth. Dashboard's Export audit HTML uses the selected overview period.
- Digests are disabled by default. Set `SENTINEL_DIGEST_WEBHOOK_URL` explicitly to an HTTP(S) receiver and restart. This is separate from finding-alert webhooks. `SENTINEL_DIGEST_INTERVAL` defaults to `168h` (one week); valid range is 1 minute to 366 days. Delivery includes network addresses, names and analyst notes.
- The first due time is one interval after enabling. The worker checks every minute. SQLite stores schedule state in `digest_schedule`; memory mode retains it only until restart. Endpoint and interval determine schedule identity, without storing the endpoint in schedule rows.
- Each digest covers [scheduled due minus interval, scheduled due). JSON body is `{id, summary, html}`; compatible receivers must accept that schema. Success requires HTTP 2xx. Redirects are rejected; delivery body is capped at 8 MiB, HTTP timeout is 30 seconds, whole generation/delivery has a two-minute deadline. Generic errors/status avoid disclosing webhook secrets.
- Failure retries after 15 minutes with the same period and Idempotency-Key. A five-minute SQLite lease avoids simultaneous sends by cooperating processes. Delivery is at-least-once: a crash after the receiver accepts but before saving success may resend. Receivers should deduplicate by ID. After success the next due is one interval later than processing time; long downtime produces one overdue report, not a catch-up storm.
- GET `/api/reports/digest` returns enabled/due/retry/last attempt/last success/failure state under configured read auth. Dashboard's Check digest schedule displays it. This state is separate from individual finding-notification metrics. Clear the digest URL and restart to disable delivery.
- Tests cover HTML escaping/inline chart/print markup, authenticated API/CLI export, disabled schedules, persistence across restart, due-time selection, retries, stable delivery ID, duplicate prevention, redirects and cancellation. Release fixture smoke now exports HTML alongside JSON/Markdown.


### W7-06 implementation and verification

- Docker build stages use BUILDPLATFORM with explicit TARGETOS/TARGETARCH Go cross-compilation. Runtime images include backend, static website, pruning and audit-export CLIs and retain the non-root runtime. An optional binaries target exports native Linux executables.
- `scripts/check-edge.ps1` / `scripts/check-edge.sh` build and load Linux AMD64/ARM64 images, inspect architecture and run isolated fixture containers without host mounts/ports/network or extra capabilities. Health, SQLite diagnostics, static website and HTML CLI exports are verified. A two-platform OCI archive is exported locally; no registry push occurs.
- `packaging/edge/compose.yml` receives a configured NetFlow v5 exporter. `compose-pcap.yml` follows a host-produced classic-PCAP feed. Both require API tokens, default API exposure to loopback, drop capabilities, mount persistent databases, and bound service logs. They do not create a live packet capture process or publish artificial coverage heartbeats.
- `docs/edge-deployment.md` covers 64-bit Pi OS prerequisites, image transfer/native artifacts, actual NetFlow/SPAN/TAP wiring, separate management/capture interfaces, PCAP format/permissions, capture visibility, storage/backup/recovery and field acceptance. Coverage-aware Linux capture supervision is explicitly separate from these receive/file-feed deployment modes.
- Validation November 4, 2026: AMD64 and emulated ARM64 image builds and runtime smoke passed; Compose configuration validation passed; OCI archive contents independently confirmed to include AMD64 and ARM64. Report: `.sentinel/edge-2026-11-05T02-52-06-595Z-29520/report.json`. `complete: true`, `physicalHardwareTested: false`. Physical Raspberry Pi runtime, real mirror traffic and line-rate throughput are not claimed.


### W7-07 implementation and verification

- `docs/project-synthesis.md` consolidates controlled detection, comparator threshold sensitivity, 1/7/14/30 generated-day scaling, streaming measurements and prior release/edge checks. Clearly separates simulations, desktop visibility, emulation and unperformed field/user studies.
- `scripts/collect-defense-evidence.mjs` builds isolated evaluation tools, runs canonical fixtures, seeds 42–46, two alternative comparator thresholds and eight buffer/PCAP scenarios. Creates a unique ignored evidence directory and fails on subprocess errors; no live database access or network delivery.
- `docs/evidence/w7-07-summary.json` records fresh numeric results, environment, source hashes and dirty-tree provenance. All five seeds: behavioral 4 TP / 0 FP / 0 FN; default comparator 1 TP / 4 FP / 3 FN. These are controlled cases, not real-world accuracy guarantees.
- Documents timer fallback values, derived lookup estimates, different matching granularity, offered versus received rate, sampled heap limits and missing end-to-end latency/driver-loss measurement. Replaces older overbroad evaluation prose.
- `docs/presentation-demo.md` provides a ten-minute walkthrough, expected outcomes, AI/provider fallback, coverage/identity limitations, defense questions and verification commands. README and demo guide link the material.

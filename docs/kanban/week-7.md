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
    conclusive documentation defending the core research question in `Sentinel.pdf`.

## Backlog

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W7-02 | High | Frontend Quality, Accessibility & Workflow Test Suite | Automated component and triage workflow test suite with Vitest / Testing Library, WCAG 2.1 AA accessibility verification, and keyboard navigation. |
| W7-03 | High | Live System Diagnostics & Operational Telemetry Dashboard | Frontend diagnostics view consuming `GET /api/health/diagnostics` displaying streaming buffer capacity, packet drop rates, SQLite WAL checkpoints, and webhook latency. |
| W7-04 | Medium | Automated Baseline Drift Detection & Re-baselining Proposals | Background drift analyzer identifying legitimate device behavior evolution and generating reviewable re-baselining candidates without network resets. |
| W7-05 | Medium | Executive Audit HTML Export & Scheduled Digest Dispatch | Generates self-contained printable HTML audit reports with inline visual charts and dispatches scheduled weekly digest summaries to webhook sinks. |
| W7-06 | Low | Edge Appliance Packaging (ARM64 / Raspberry Pi) & Field Guide | Multi-arch Docker container builds (`linux/arm64`) and documented operational procedures for passive SPAN / mirror port network deployments. |
| W7-07 | Low | Project Synthesis, Empirical Validation Defense & Demo Script | Comprehensive evaluation summary document consolidating scaling benchmarks, detection latency, accuracy metrics, and updated project presentation script. |

## Ready

None

## In Progress

None

## Done

| ID | Priority | Task | Outcome | Completed |
| --- | --- | --- | --- | --- |
| W7-01 | Highest | Operational Notification Delivery Status API & UI Indicators | Persists alert dispatch outcomes (`delivered`, `suppressed_cooldown`, `failed`, `queued`, `none`) in core types and SQLite database with backward-compatible schema migration; exposes notification fields across `GET /api/changes` endpoints; implements `POST /api/alerts/test` for live sink validation; renders status badges with hover tooltips in finding review modals and table rows; activates interactive "Send test alert" control in Settings. | Week 7 |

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
- `docs/kanban/week-7.md`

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
- `frontend/src/components/NotesEditor/NotesEditor.test.tsx`
- `frontend/src/components/BaselineComparison/BaselineComparison.test.tsx`
- `frontend/src/ExplanationCard.test.tsx`
- `frontend/src/pages.test.tsx`
- `frontend/package.json`
- `docs/kanban/week-7.md`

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
- `docs/kanban/week-7.md`

---

### W7-04 task details

Description: Implement an automated baseline drift analyzer that detects sustained, legitimate changes in device activity and proposes reviewable candidate baseline updates.

Acceptance criteria:
- Drift evaluation algorithm compares recent observation windows (e.g. 7 days) against the active baseline snapshot:
  - Detects benign destination growth (e.g. routine cloud CDN shifts).
  - Detects schedule shifts (e.g. permanent changes in business hours).
  - Differentiates transient spikes from sustained structural behavioral shifts.
- Generates a "Baseline Re-learning Candidate" when drift criteria are met, without modifying the active baseline automatically.
- Surfaces proposed changes in `LearningPanel.tsx` with side-by-side metric comparison (current baseline vs. proposed candidate).
- Operators can approve the candidate with one click, preserving version history and provenance (`core.BaselineVersion`).
- Re-baselining operates without requiring database wipes or network resets.

Files expected:
- `internal/baseline/drift.go`
- `internal/baseline/drift_test.go`
- `internal/httpapi/learning.go`
- `internal/httpapi/learning_test.go`
- `frontend/src/LearningPanel.tsx`
- `docs/kanban/week-7.md`

---

### W7-05 task details

Description: Expand behavioral audit reporting to produce self-contained printable HTML executive summaries and automated periodic webhook digests.

Acceptance criteria:
- `GET /api/reports/summary?format=html` and `cmd/report-summary -format html` generate a standalone, responsive HTML report with embedded CSS and vector SVG charts.
- HTML report sections:
  - Executive Risk Overview (monitored devices, total volume, open finding count, baseline coverage).
  - Risk & Deviation Breakdown (distribution by severity and detection rule).
  - Triage Resolution Metrics (closure rate, explained vs. dismissed breakdown, average review turnaround).
  - Monitored Device Inventory and active baseline drift observations.
- Scheduled digest dispatcher (`SENTINEL_DIGEST_INTERVAL="168h"` / weekly) compiles summary metrics and posts a concise executive briefing payload to configured alert webhook sinks.
- Tests verify HTML rendering, SVG generation, date boundary filtering, and digest dispatching.

Files expected:
- `internal/report/html.go`
- `internal/report/html_test.go`
- `internal/report/digest.go`
- `internal/report/digest_test.go`
- `cmd/report-summary/main.go`
- `internal/httpapi/reports.go`
- `docs/kanban/week-7.md`

---

### W7-06 task details

Description: Create production packaging and operational field guides for headless edge appliances (ARM64 / Raspberry Pi) capturing from mirror or SPAN ports.

Acceptance criteria:
- Multi-architecture container build workflow supporting `linux/amd64` and `linux/arm64`.
- Docker Compose configuration optimized for edge appliances (`packaging/docker/docker-compose.arm64.yml`) with bounded memory limits and host network capture mode.
- Operational guide in `docs/edge-deployment.md` detailing:
  - Managed switch SPAN / port mirroring configuration for passive capture.
  - Dedicated capture interface configuration without IP assignment (`promiscuous mode`).
  - Low-power hardware tuning (SD card write minimization via WAL tuning, tmpfs capture buffers).
- Verification of cross-compiled Go binaries and Docker images on ARM64 environments.

Files expected:
- `Dockerfile`
- `packaging/docker/docker-compose.arm64.yml`
- `docs/edge-deployment.md`
- `docs/kanban/week-7.md`

---

### W7-07 task details

Description: Consolidate empirical validation results, multi-day benchmark data, and presentation walkthroughs into final project defense documentation and demo guides.

Acceptance criteria:
- Final evaluation document (`docs/evaluation-report.md`) updated with comprehensive data from `cmd/evaluate-benchmark` and `cmd/benchmark-stream`:
  - Quantifies detection accuracy, false positive / false negative rates across 1-day, 7-day, 14-day, and 30-day baseline windows.
  - Contrasts conventional threshold-based network monitoring against Project Sentinel's historical behavioral baseline model.
  - Documents streaming collection throughput scaling (up to 95,000 pkts/sec) and bounded memory ceilings.
- End-to-end demonstration script (`docs/demo-script.md`) providing step-by-step presentation commands for live capture, baseline training, anomaly injection, triage review, and AI explanation.
- Final release smoke check script (`scripts/check-release-week7.ps1` / `scripts/check-release-week7.sh`) validating all binaries, test suites, container images, and documentation links.

Files expected:
- `docs/evaluation-report.md`
- `docs/demo-script.md`
- `docs/demo.md`
- `scripts/check-release-week7.ps1`
- `README.md`
- `docs/kanban/week-7.md`

---

## Week 7 Acceptance Criteria

- Alert notification delivery status and errors are persisted and displayed as visual indicators in the triage review UI.
- Frontend test suite passes cleanly with automated component tests, triage workflow coverage, and verified WCAG 2.1 AA accessibility.
- Live telemetry dashboard provides real-time visibility into collection buffers, database metrics, and webhook delivery latency.
- Non-destructive baseline drift re-baselining enables seamless long-term adaptation to evolving device behavior.
- Executive audit reports export cleanly to standalone HTML with visual charts, and scheduled digest summaries dispatch to webhooks.
- Multi-architecture edge container deployment (`linux/arm64`) is documented and validated.
- All Go tests, benchmarks, frontend tests/builds, and release smoke scripts pass with zero failures.

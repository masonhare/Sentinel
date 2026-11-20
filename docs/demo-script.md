# Live Simulation Walkthrough & Demo Script (W8-17)

This walkthrough guides operators through the turnkey, offline defense simulation mode. It runs the complete production Sentinel engine (discovery, classification, learning, detector, review triage, diagnostics, and HTML report export) over an isolated, progressive synthetic timeline without requiring live packet capture or internet access.

Companion Reference: [Defense Presentation Guide](presentation-demo.md) | [Operations & Deployment Guide](deployment.md) | [Demo Guide](demo.md)

---

## 1. Quickstart: One-Command Simulation Launcher

Prepare dependencies once before presenting offline:

```powershell
go mod download
npm --prefix frontend ci
```

Stop any existing Sentinel launcher using port 8083, then launch the simulation:

```powershell
.\start.cmd --demo-seed
```

Open `http://127.0.0.1:8083/`. The launcher builds the website, starts the shared account portal and simulation collector, and retains saved accounts and evidence. On first use, sign in on the host computer; the launcher connects your owned workspace automatically.
*(Note: `--demo-seed` accepts optional flags such as `--no-open` to prevent automatically launching the default browser, or `--check` to verify offline build prerequisites).*

---

## 2. Walkthrough Sequence

### Step 1: Endpoint Discovery (0:00 - 1:00)
- A newly connected simulation source starts empty with no approved baselines. Restarting preserves its saved evidence and baselines.
- The first endpoints appear within 2 seconds. Exactly 9 devices arrive in the first 6 seconds.
- Endpoint additions taper, with a burst around 3 minutes and another around 12 minutes, arriving up to 72 fixture endpoints.
- Identity checks execute in the production discovery engine using fixture probe responses instead of live network I/O. Endpoints are classified into workstations, mobile devices, IoT, and IPP printers.

### Step 2: Manual Baseline Learning & Bulk Approval (1:00 - 3:00)
- On the **Dashboard**, locate **Live baseline learning**.
- Select the **10-second learning window** (provisional demo mode).
- Click **Start baseline learning**. Allow ~90 seconds for sufficient covered and active measurement windows to accumulate.
- Click **Review proposed baselines**.
- Review candidate destination sets, P95 byte rates, and active intervals.
- Use the selection toolbar to select ready profiles and click **Approve selected**.
- *Zero-trust guarantee*: Profiles are never approved automatically. Late-arriving devices require their own active traffic and explicit operator approval.

### Step 3: Anomaly Detection Across the 4 Canonical Rules (3:00 - 5:00)
- Once approved, devices resume post-training traffic emissions.
- The production detector evaluates windows against the approved baseline:
  - **Volume Spike**: Deviations exceeding 3x historical P95 byte rate.
  - **New Destination**: Endpoints communicating with unprofiled external addresses.
  - **New Device**: Unprofiled endpoints observed on the subnet.
  - **Timing Deviation**: Traffic occurring outside approved historical UTC operational intervals.
- Traffic generation cadences:
  - Low-risk novelty: 30-second cadence across rotating devices.
  - Moderate volume: 2-minute cadence.
  - Large transfers: 8-minute cadence.
  - Extreme transfers: 30-minute cadence.
- *Critical Prerequisites*: The production policy requires at least 100 MB, 50x approved volume, 5 observations, a novel destination, and off-hours activity outside a mature schedule. Because short demo training cannot establish a 7-day schedule, Critical remains zero, preserving strict policy integrity.

### Step 4: Review Triage, Notes & Decoupled AI Explanation (5:00 - 7:00)
- Open **Alerts**. Select an active anomaly finding.
- Open **Inspect & review**. Change the status to `reviewing` and add an investigation note (e.g. `"Verified with user: scheduled offsite backup"`). Save the note.
- Verify that notes and status survive automatic 1-second UI clock updates.
- Under **Behavioral Analysis**, select the finding and click **Generate explanation**:
  - If `SENTINEL_LLM_API_KEY` was configured, it queries the external provider and displays an **AI-GENERATED** badge with the model identifier.
  - If offline or unconfigured, Sentinel cleanly displays the deterministic **LOCAL TEMPLATE** summary with `fallback: true`.

### Step 5: Executive HTML Audit Report Export (7:00 - 8:30)
- Click **Export audit HTML** on the Dashboard.
- Open the downloaded file in any browser.
- Point out the prominent **SIMULATED NETWORK DATA** qualification banner at the top of the report.
- Inspect the embedded device inventory, baseline coverage, finding summaries, and analyst review notes.
- Use **Print > Save as PDF** to demonstrate executive distribution.

### Step 6: Isolated Reset (8:30 - 10:00)
- Navigate to **Settings** > **Reset network data...**.
- Type `RESET NETWORK` and confirm.
- The isolated simulation database is purged; endpoint arrivals restart from zero.
- No live user databases, captures, logs, or exports are touched.

---

## 3. Alternative: Deterministic Reference CLI Generator

For automated regression scoring, CI pipelines, or evaluator repeatability where a pre-populated static database is desired:

```powershell
go run ./cmd/sentinel-demo-seed -database .sentinel/demo-reference.db -at "2026-10-12T15:00:00Z"
```

- Accepts `-database <path>` (refuses to overwrite existing files) and optional `-at <RFC3339>` timestamp.
- Immediately writes 9 devices and 12 canonical findings covering all four deviation rules.
- The resulting database can be served using:
  ```powershell
  $env:SENTINEL_DATABASE_PATH = ".sentinel/demo-reference.db"
  go run ./cmd/sentinel
  ```

---

## 4. Measured Diagnostics

The simulator exercises the production bounded memory buffer (`collect.StreamingBuffer`):
- **Buffer Capacity**: 10,000 entries ceiling.
- **Aggregation Cadence**: 1-second buckets, flushed to SQLite every 5 seconds.
- **Driver/Socket Drops**: Explicitly reported as `Not measured` because physical Npcap/raw-socket drivers are not attached.
- **Discovery Workload**: Tracks queued, active, and completed identification checks through the shared discovery pipeline.

---

## 5. End-to-End Workflow Verification

Run the automated integration and regression suites to verify the complete pipeline:

```powershell
# Authenticated continuous streaming workflow test (PCAP pipe -> learning -> drift -> review -> HTML export -> pruning CLI)
go test -v -count=1 -timeout 45s ./internal/app -run TestEndToEndAuthenticatedStreamingWorkflow

# Backend regression packages
go test -count=1 -timeout 120s ./internal/demo ./internal/alert ./internal/detect ./internal/discovery ./internal/store ./internal/httpapi
```

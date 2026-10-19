# Sentinel demo: start to finish

## Quick start: one terminal for live capture and the website (W5-09)

run from the project folder:

```powershell
.\start.cmd
```

The launcher automatically selects active Wi-Fi/Ethernet, builds Go, installs frontend dependencies if missing, starts capture/backend/Vite, waits for the API and website, and opens [localhost:5173](http://localhost:5173/). Leave this one terminal open. **Ctrl+C stops the launcher-owned processes.** It refuses occupied ports rather than killing existing services.

On the website select **Live API**, **Last 24 hours (current time)**, and **Refresh every 30s**. Browse websites or download a file to see traffic arrive. Live capture uses its own persistent database, **`.sentinel/live.db`**. Existing demo databases and inherited database environment variables are not used by this launcher. Only an explicit argument changes the live database:

```powershell
.\start.cmd --database .\my-live-network.db
```

Capture files, logs, and the compiled backend are stored in ignored `.sentinel/` run folders. Provider settings are inherited from this terminal, so existing AI configuration still works. External alert webhooks are disabled for this launcher. Wireshark/Npcap, Go, and Node/npm must already be installed. Normal first-use installation may require Internet access.

### Desktop demonstration scope

Use desktop capture this semester. Docker packaging is planned for the end of the
semester; mobile collection is next semester. The unfinished router setup and
source-switching interface have been removed.

If an older process is still waiting for router records, stop its launcher with
Ctrl+C, then run:

```powershell
.\start.cmd
```

Startup always selects desktop capture, regardless of old router preferences.
The dashboard shows captured traffic and baseline learning. Controlled fixture scores are available only through developer tools, not the website. They remain
under Behavioral Analysis. Existing databases and captures are preserved.

### Baselines for live traffic (W5-10 through W5-13)

Keep `start.cmd` running. Use the dashboard; no second terminal or timestamps are required.

1. Select **Live API**. In **Live baseline learning**, choose **Demo** for a short functionality test or **Standard** for longer collection.
2. Click **Start baseline learning**. Browse normally and let representative device activity accumulate. Missing baselines stay in learning rather than generating new-device alerts.
3. Wait until the devices you want say **Ready for review**. Demo requires at least six fully covered 10-second windows and three with device activity; allow about two minutes or longer for quiet devices. Standard requires thirty covered minute windows and five active windows. The last ten seconds are excluded to allow pending capture flushes to arrive.
4. Click **Review proposed baselines**. Check destinations, protocols, active-window traffic statistics, coverage, and timing maturity. A short sample is provisional, even if it meets the minimum.
5. Click **Approve this baseline** for each eligible device you have reviewed. Monitoring uses those fixed profiles. Other candidates remain unapproved. The approved history lists versions and training periods.
6. Browse a different service or generate more traffic. Wait for a complete measurement window, the flush allowance, and the next analysis cycle. Select **Refresh every 30s** or click **Refresh**. Check **Alerts**, device details, and **Behavioral Analysis** for findings and supporting evidence.
7. In Behavioral Analysis select a finding and click **Generate explanation**. **AI** means the configured provider answered; **Local template** means no provider was configured or a labeled fallback occurred. AI explains findings; it does not build the baseline. Configure AI in this same launcher terminal before startup using the optional setup below.
8. Use **Relearn baseline** to explicitly start a replacement training period. Existing approved profiles continue monitoring until replacements are approved. **Cancel learning** discards candidates, not approved versions. Restarting `start.cmd` preserves sessions, approvals, findings, and history in `.sentinel/live.db`.

**Capture coverage:** launcher heartbeats record when its capture process is alive. Restart or heartbeat gaps break continuity. Uncovered or partial intervals are excluded from training and monitoring; covered idle intervals are tracked separately from active traffic. Heartbeats do not prove that every packet was captured.

**Thresholds:** profiles record active-window median, 95th percentile, and median absolute deviation. The current volume rule requires more than three times the active-window 95th percentile for an equal-duration window. Timing stays disabled until at least seven days of training history with six days of recorded coverage. These gates support testing; they are not a guarantee of a representative production baseline.

**Identity and destinations:** expand **Device identity and destination context** to review observed MAC/IP and DHCP evidence. Explicit links require shared, unambiguous observed MAC evidence; old records remain intact. Links are operator decisions, not authenticated identity. Domain context uses matching observed plaintext UDP DNS queries/responses, TTLs, and the same client. Exact approved domains can explain changing service IPs; unknown domains, encrypted/TCP DNS, IPv6 extension cases, or missing evidence use exact addresses. This is not an automatic trust decision or a whole-domain wildcard. Your adapter only sees traffic visible at its capture point.

Findings retain the baseline snapshot/version used at detection. Older findings without that context still use the current baseline and are labeled accordingly. Training does not erase historical findings. Review statuses and investigation notes remain independent of baseline approval.

The remaining sections cover baseline training and individual feature checks. You do not need their separate capture/backend/frontend terminals while the launcher is running. To test the existing two-PCAP workflow, stop the launcher and follow those sections instead.

Use **Windows PowerShell** in three terminals. If your prompt starts with `C:\...>` instead of `PS C:\...>`, run `powershell` first. Replace the project paths below with yours.

## 1. Prepare two captures

Capture traffic on a network you may monitor. In Wireshark, stop and save each capture as **Wireshark/tcpdump/... - pcap**, **Uncompressed**, in the project folder:

- `sentinel-test.pcap`: representative normal traffic.
- `sentinel-test-2.pcap`: later traffic with changes to investigate.

Use the same devices where possible. New destinations, devices, activity hours, or sufficient extra traffic can produce findings; findings are not guaranteed for every capture.

## 2. Terminal 1: import normal traffic and train

Stop any existing backend with **Ctrl+C**. Use the same database throughout. Existing observations and findings remain in this database.

```powershell
cd "C:\path\to\Project-Sentinel"

go version
node --version
npm --version

go run ./cmd/import-pcap -file .\sentinel-test.pcap -db .\baseline-demo.db
if ($LASTEXITCODE -ne 0) { throw "Import failed. Stop here." }
```

**Change these timestamps to cover your first capture.** This example is October 12, 2026, 2-3 PM Los Angeles time. Use explicit UTC times with whole-hour boundaries; do not substitute the current time unless it matches the capture.

```powershell
go run ./cmd/train-baseline -db .\baseline-demo.db -start "2026-10-12T21:00:00Z" -end "2026-10-12T22:00:00Z"
if ($LASTEXITCODE -ne 0) { throw "Training failed. Stop here." }
```

Check that `trained` lists devices. Training saves normal profiles; it does not generate change findings.

## 3. Terminal 1: configure analysis and optional AI

```powershell
Remove-Item Env:SENTINEL_FIXTURE_SCENARIO, Env:SENTINEL_FIXTURE, Env:SENTINEL_FLOW_PATH, Env:SENTINEL_FLOW_LOG_PATH, Env:SENTINEL_ALERT_WEBHOOK_URL -ErrorAction SilentlyContinue

$env:SENTINEL_DATABASE_PATH = ".\baseline-demo.db"
$env:SENTINEL_COLLECTOR_SOURCE = "pcap"
$env:SENTINEL_PCAP_PATH = ".\sentinel-test-2.pcap"
$env:SENTINEL_ANALYSIS_INTERVAL = "0s"
$env:SENTINEL_PORT = "8080"
$env:SENTINEL_TIMEOUT = "60s"
$env:SENTINEL_ALERT_MIN_RISK = "medium"
```

**For AI explanations**, run this before starting Go. Paste your own Gemini key at the hidden prompt, then press Enter. This sends limited finding evidence to Google when you generate an explanation. Keep the key and private captures out of Git.

```powershell
$secureKey = Read-Host "Paste your Gemini API key, then press Enter" -AsSecureString
$env:SENTINEL_LLM_API_KEY = [System.Net.NetworkCredential]::new("", $secureKey).Password
Remove-Variable secureKey

$env:SENTINEL_LLM_ENDPOINT = "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions"
$env:SENTINEL_LLM_MODEL = "gemini-3.5-flash-lite"
$env:SENTINEL_LLM_TIMEOUT = "20s"
```

**For local templates instead**, skip the AI block and run:

```powershell
Remove-Item Env:SENTINEL_LLM_API_KEY -ErrorAction SilentlyContinue
```

Start the backend and leave this terminal running:

```powershell
go run ./cmd/sentinel
```

Expect ingestion/detection output and HTTP port **8080**. The second capture adds observations; it does not replace the first capture or retrain the baseline. Medium-risk findings also produce structured alert logs with these settings.

## 4. Terminal 2: start the website

```powershell
cd "C:\path\to\Project-Sentinel\frontend"
npm ci
if ($LASTEXITCODE -ne 0) { throw "Dependency installation failed. Stop here." }
npm run dev
```

Leave this terminal running. Open [http://localhost:5173/](http://localhost:5173/), or the URL Vite prints.

## 5. Website: check the PCAP results

Select **Live API**, click **Refresh**, and choose **24 hours ending at latest stored activity** for older captures.

1. **Dashboard:** device counts, baseline coverage, stored traffic graph, device-status wheel.
2. **Devices:** select a device; inspect its observations, baseline, and findings.
3. **Alerts:** filter findings and open **Inspect & review**. Save a review decision.
4. **Network Map:** select a device to inspect recorded destinations. This is a logical view, not physical topology.
5. **Behavioral Analysis:** select a device with findings, choose **Finding to explain**, then click **Generate explanation**. Expect **AI-GENERATED** with a model, or **LOCAL TEMPLATE** with any fallback reason. Changing the finding clears the previous explanation.
7. **Settings / Service details:** inspect service configuration. Configure collection and AI in Terminal 1, then restart Go.
8. **Design preview:** check the sample layouts, then return to **Live API**. Preview interactions do not update the backend.

## 6. Terminal 3: select a saved finding

Run all remaining API commands in this same PowerShell terminal. These commands edit one demo finding. If no finding exists, stop here and analyze a capture that differs from the baseline.

```powershell
$api = "http://localhost:8080/api"
Invoke-RestMethod "$api/health"
Invoke-RestMethod "$api/runtime" | Format-List
Invoke-RestMethod "$api/overview" | Format-List

$response = Invoke-WebRequest -UseBasicParsing "$api/changes"
$findings = ConvertFrom-Json -InputObject $response.Content
$findings | Select-Object id, deviceId, status
$finding = $findings | Select-Object -First 1

if ([string]::IsNullOrWhiteSpace($finding.id)) {
    throw "No finding selected. Check the database and detection output before continuing."
}

$changeId = [Uri]::EscapeDataString($finding.id)
$deviceId = [Uri]::EscapeDataString($finding.deviceId)
Invoke-RestMethod "$api/baselines/$deviceId" | Format-List
```

A new-device finding may have no baseline (HTTP 404); choose a trained device to inspect its profile.

## 7. Terminal 3: save notes and change review status (W5-02)

```powershell
$body = @{
    notes = "Demo investigation: checking this destination with the device owner."
    reviewedBy = "x"
} | ConvertTo-Json

Invoke-RestMethod -Method Patch -Uri "$api/changes/$changeId" -ContentType "application/json" -Body $body |
    Select-Object id, status, notes, reviewedBy, notesUpdatedAt | Format-List

Invoke-RestMethod -Method Patch -Uri "$api/changes/$changeId" -ContentType "application/json" -Body '{"status":"reviewing"}' |
    Select-Object status, notes, reviewedBy, notesUpdatedAt | Format-List

Invoke-RestMethod "$api/changes/$changeId" |
    Select-Object status, notes, reviewedBy, notesUpdatedAt | Format-List
```

Expect `reviewing`, the saved note, reviewer, and timestamp. Other review decisions are `explained` and `dismissed`. Notes currently use the API; the website notes editor is W5-07.

## 8. Terminal 3: test explanations (W5-04)

```powershell
Invoke-RestMethod "$api/changes/$changeId/explanation" | Format-List

```

AI success: `source: ai`, `fallback: False`. No key: `source: template`. Provider failure: `fallback: True` with a reason. Restart Go after changing its environment settings. AI explains findings; it does not train baselines or detect changes.

## 9. Restart and verify persistence

**Terminal 1:** press **Ctrl+C**, then restart in that same terminal to retain its settings:

```powershell
go run ./cmd/sentinel
```

**Terminal 3:** after the backend starts:

```powershell
Invoke-RestMethod "$api/changes/$changeId" |
    Select-Object status, notes, reviewedBy, notesUpdatedAt | Format-List
```

Expect the same review and notes after replay/restart. Refresh the website too.

## 10. Optional: scheduled analysis and webhooks

**Terminal 1:** press **Ctrl+C**. Set a repeat interval to reanalyze the configured file:

```powershell
$env:SENTINEL_ANALYSIS_INTERVAL = "30s"
$env:SENTINEL_ALERT_MIN_RISK = "medium"
go run ./cmd/sentinel
```

This rereads a file; it does not capture live packets. Dispatch deduplication/cooldown limits repeated notifications during the process lifetime.

To test delivery to a webhook **you control**, stop Go, configure its URL, and restart:

```powershell
$env:SENTINEL_ALERT_WEBHOOK_URL = Read-Host "Your test webhook URL"
go run ./cmd/sentinel
```

Check the receiver for delivered alerts. Default risk threshold is `high`; this demo uses `medium` because current detection rules produce medium findings.

## 11. Optional: regression tests and multi-day evaluation

**Terminal 3:** these checks use test data and temporary stores, separate from your PCAP demo database.

```powershell
cd "C:\path\to\Project-Sentinel"
go test ./...
go build ./...
go run ./cmd/evaluate
go run ./cmd/evaluate-benchmark -baseline-days 7 -eval-days 1 -seed 42

cd frontend
npm run lint
npm run build
```

The benchmark compares conventional monitoring with historical analysis on simulated scenarios; it does not score your captured traffic.

## 12. Stop

Press **Ctrl+C** in Terminals **1 and 2**. In **Terminal 1**, clear the provider key from this session:

```powershell
Remove-Item Env:SENTINEL_LLM_API_KEY -ErrorAction SilentlyContinue
```

Keep the SQLite database to retain observations, baselines, findings, and reviews. Do not commit captures, databases, keys, or webhook secrets.

## 13. W5-09: continuous capture on Windows

Prefer `start.cmd` above for one-terminal startup. These separate-terminal commands are available for troubleshooting.

Use this instead of the completed second-PCAP analysis. Stop the previous backend first. Wireshark/Npcap must be installed. Dumpcap captures packets; Sentinel follows its file. Existing saved baselines are used without retraining.

**Terminal 1: capture.** The script automatically selects an active physical Wi-Fi/Ethernet adapter, preferring the default route with the lowest combined route/interface metric. It matches Windows and dumpcap adapters by GUID, not interface number. Only capture a network you may monitor. This sees traffic visible to that adapter, not automatically every device's traffic.

```powershell
cd "C:\path\to\Project-Sentinel"
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\start-live-capture.ps1
```

The script prints the adapter and capture-file path, then starts dumpcap. It refuses to overwrite an existing capture. `-ExecutionPolicy Bypass` applies only to this PowerShell process.

Optional checks/override (run instead of starting the automatic capture):

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\start-live-capture.ps1 -CheckOnly
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\start-live-capture.ps1 -ListInterfaces
# Replace 4 with the interface number from the list if overriding selection:
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\start-live-capture.ps1 -Interface 4
```

**Terminal 2: backend.** Paste the printed capture path without quotes. Use the dedicated live database; its baselines must be trained from live observations.

```powershell
cd "C:\path\to\Project-Sentinel"
Remove-Item Env:SENTINEL_FIXTURE_SCENARIO, Env:SENTINEL_FIXTURE, Env:SENTINEL_FLOW_PATH, Env:SENTINEL_FLOW_LOG_PATH, Env:SENTINEL_NETFLOW_LISTEN_ADDR, Env:SENTINEL_ALERT_WEBHOOK_URL -ErrorAction SilentlyContinue

New-Item -ItemType Directory -Path .\.sentinel -Force | Out-Null
$env:SENTINEL_DATABASE_PATH = ".\.sentinel\live.db"
$env:SENTINEL_COLLECTOR_SOURCE = "pcap"
$env:SENTINEL_PCAP_PATH = Read-Host "Paste the capture path printed in Terminal 1"
$env:SENTINEL_PCAP_STREAM = "true"
$env:SENTINEL_STREAM_FLUSH_INTERVAL = "5s"
$env:SENTINEL_ANALYSIS_INTERVAL = "10s"
$env:SENTINEL_PORT = "8080"
go run ./cmd/sentinel
```

**Terminal 3: frontend.** Skip if Vite is already running.

```powershell
cd "C:\path\to\Project-Sentinel\frontend"
npm run dev
```

Browse a few websites or perform a normal download. Open [localhost:5173](http://localhost:5173/), select **Live API**, **Last 24 hours (current time)**, and enable **Refresh every 30s**. Traffic and devices should update as dumpcap writes data. Alerts depend on differences from the saved baselines, not merely on receiving packets.

`scheduled analysis skipped: no observations collected` means there is no new flushed activity for that cycle. The reader stays attached at EOF and resumes on appends. Capture-tool buffering can add delay. An incomplete baseline interval is compared using the recorded bytes so far; missing packets are not reconstructed.

Press **Ctrl+C in Terminal 1** to stop capture. Allow the backend another flush/analysis cycle, then stop Terminals 2 and 3. Each run uses a new capture filename: do not rotate, truncate, or overwrite a file Sentinel is following. Restarting on an old file reads it from the beginning; different aggregation boundaries can duplicate historical traffic, so this is not a persisted resume cursor.

Regression check (any separate terminal, from the project folder):

```powershell
go test -count=1 ./internal/collect ./internal/app
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\test-live-capture.ps1
```

W5-14: Fixture Evaluation & Export was removed from the website. The browser no longer requests /api/evaluation. Developer regression scores remain available through cmd/evaluate, cmd/evaluate-benchmark, and the diagnostic API. They are not live network accuracy scores; live FP/FN rates require independently labeled outcomes.

W5-15: After restarting `start.cmd`, click a device name in the live baseline cards or approved history to open its device page. Devices and device details show observed MAC addresses and advertised DHCP/mDNS/LLMNR names. Enable refresh or click Refresh for new inventory metadata. Names appear only after a matching announcement is captured; devices that do not advertise a name retain their IP. Multiple observed MACs are shown as evidence rather than silently choosing one. Existing learning identity records are reused; no database reset is needed.

W5-16: Restart `start.cmd` once for active identification. Observed on-link devices receive neighbor-table, system/reverse-DNS, mDNS reverse-PTR, UPnP and selected TCP-service checks. New devices are checked within the next scan cycle (30 seconds, plus probe time); retries are five minutes apart. Click **Refresh** or enable auto-refresh to see results. Manufacturer lookup uses the bundled offline IEEE registry. Private MACs and inferred device types are labeled accordingly. Open a device and use **Device label → Save label** to give it a stable name; saving a blank label restores the discovered name. Identification does not expose other devices' otherwise invisible traffic. The probes themselves generate small amounts of local traffic.

W5-17: Choose **24 hours ending at latest stored activity**, then reload the browser: the selected window remains. Repeat with device filters/sorting/search, a selected device, expanded baseline sections, observation query forms and finding selections. Page and control choices are stored in this browser; scroll is restored in the same tab. Live data is fetched again. Refresh does not approve a baseline, submit a review or trigger an AI request. Clearing browser storage resets view preferences; server labels and baselines remain in the database.

W5-18: Restart `start.cmd` for built-in subnet discovery. The dashboard shows scan phase, scope and responding-host count. Discovery-only devices have no captured traffic until real observations arrive. There is no external scanner to install.

W5-19: Open **Devices** after identification finishes, then click **Refresh** (or enable auto-refresh). The list shows category, advertised model and evidence confidence. The local computer uses hardware/chassis information; printers use IPP Get-Printer-Attributes and mDNS model records. Android/eero/YoLink hostname classifications are labeled as inferences. Open a device for the supporting evidence and save a manual label if desired. An exact model is not invented when a device does not expose it. Laptop/IoT filters use the resulting classification groups.
## W5-20 — Check address grouping

1. Stop the launcher with Ctrl+C, then run `.\start.cmd` again.
2. Open **Devices**. Keep **Group IPv4/IPv6 addresses** checked.
3. Search for a device name. Expand **Related addresses** to open its individual address history.
4. Uncheck grouping to inspect individual records. Shared bridge/proxy MAC evidence stays separate.
5. Check **Name source**, model, and classification evidence in device details. Categories inferred from hostnames are not verified models.

## W5-06 — Behavioral audit reports

1. Restart `.\start.cmd` after updating the code. Keep it running.
2. In another PowerShell terminal, from the project folder, export the last 24 hours:

```powershell
go run ./cmd/report-summary -out audit.md
go run ./cmd/report-summary -format json -out audit.json
```

3. To choose a historical period (UTC), replace the dates:

```powershell
go run ./cmd/report-summary -start "2026-10-19T00:00:00Z" -end "2026-10-20T00:00:00Z" -out historical-audit.md
```

4. Read the same data directly from the API:

```powershell
Invoke-RestMethod "http://localhost:8080/api/reports/summary" | ConvertTo-Json -Depth 12
Invoke-WebRequest -UseBasicParsing "http://localhost:8080/api/reports/summary?start=2026-10-19T00:00:00Z&end=2026-10-20T00:00:00Z&format=markdown" -OutFile api-audit.md
```

Use a new filename for each CLI export; it refuses to overwrite an existing file.
Reports use the running backend's real stores; no additional capture or demo import
is started. Periods are start-inclusive/end-exclusive, up to 366 days. Review
outcomes and baseline comparisons use current saved state, not historical state
reconstructed as of the report's end. Missing observations do not prove inactivity.

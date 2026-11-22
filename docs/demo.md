# Sentinel demo: start to finish

## Quick start: one terminal for live capture and the website (W5-09)

run from the project folder:

```powershell
.\start.cmd
```

The launcher automatically selects active Wi-Fi/Ethernet, builds Go, installs frontend dependencies if missing, starts capture/backend/Vite, waits for the API and website, and opens [localhost:5173](http://localhost:5173/). Leave this one terminal open. **Ctrl+C stops the launcher-owned processes.** It refuses occupied ports rather than killing existing services.

On the website choose **Last 24 hours (current time)**; values update automatically. Browse websites or download a file to see traffic arrive. Live capture uses its own persistent database, **`.sentinel/live.db`**. Existing demo databases and inherited database environment variables are not used by this launcher. Only an explicit argument changes the live database:

```powershell
.\start.cmd --database .\my-live-network.db
```

Capture files, logs, and the compiled backend are stored in ignored `.sentinel/` run folders. Provider settings are inherited from this terminal, so existing AI configuration still works. External alert webhooks are disabled for this launcher. Wireshark/Npcap, Go, and Node/npm must already be installed. Normal first-use installation may require Internet access.

### Desktop demonstration scope

Use desktop capture this semester. Docker packaging and Linux systemd appliances are supported in Week 8;
host-specific capture validation is still required. Mobile collection belongs to future work. The unfinished router setup and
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
6. Browse a different service or generate more traffic. Wait for a complete measurement window, the flush allowance, and the next analysis cycle. The displayed values update automatically. Check **Alerts**, device details, and **Behavioral Analysis** for findings and supporting evidence.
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

go run ./cmd/import-pcap -file .\.sentinel\demo\captures\sentinel-test.pcap -db .\.sentinel\demo\manual\baseline-demo.db
if ($LASTEXITCODE -ne 0) { throw "Import failed. Stop here." }
```

**Change these timestamps to cover your first capture.** This example is October 12, 2026, 2-3 PM Los Angeles time. Use explicit UTC times with whole-hour boundaries; do not substitute the current time unless it matches the capture.

```powershell
go run ./cmd/train-baseline -db .\.sentinel\demo\manual\baseline-demo.db -start "2026-10-12T21:00:00Z" -end "2026-10-12T22:00:00Z"
if ($LASTEXITCODE -ne 0) { throw "Training failed. Stop here." }
```

Check that `trained` lists devices. Training saves normal profiles; it does not generate change findings.

## 3. Terminal 1: configure analysis and optional AI

```powershell
Remove-Item Env:SENTINEL_FIXTURE_SCENARIO, Env:SENTINEL_FIXTURE, Env:SENTINEL_FLOW_PATH, Env:SENTINEL_FLOW_LOG_PATH, Env:SENTINEL_ALERT_WEBHOOK_URL -ErrorAction SilentlyContinue

$env:SENTINEL_DATABASE_PATH = ".\.sentinel\demo\manual\baseline-demo.db"
$env:SENTINEL_COLLECTOR_SOURCE = "pcap"
$env:SENTINEL_PCAP_PATH = ".\.sentinel\demo\captures\sentinel-test-2.pcap"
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

Choose **24 hours ending at latest stored activity** for older captures.

1. **Dashboard:** device counts, baseline coverage, stored traffic graph, device-status wheel.
2. **Devices:** select a device; inspect its observations, baseline, and findings.
3. **Alerts:** filter findings and open **Inspect & review**. Save a review decision.
4. **Network Map:** select a device to inspect recorded destinations. This is a logical view, not physical topology.
5. **Behavioral Analysis:** select a device with findings, choose **Finding to explain**, then click **Generate explanation**. Expect **AI-GENERATED** with a model, or **LOCAL TEMPLATE** with any fallback reason. Changing the finding clears the previous explanation.
7. **Settings / Service details:** inspect service configuration. Configure collection and AI in Terminal 1, then restart Go.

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

Browse a few websites or perform a normal download. Open [localhost:5173](http://localhost:5173/), choose **Last 24 hours (current time)**. Values update automatically. Traffic and devices should update as dumpcap writes data. Alerts depend on differences from the saved baselines, not merely on receiving packets.

`scheduled analysis skipped: no observations collected` means there is no new flushed activity for that cycle. The reader stays attached at EOF and resumes on appends. Capture-tool buffering can add delay. An incomplete baseline interval is compared using the recorded bytes so far; missing packets are not reconstructed.

Press **Ctrl+C in Terminal 1** to stop capture. Allow the backend another flush/analysis cycle, then stop Terminals 2 and 3. Each run uses a new capture filename: do not rotate, truncate, or overwrite a file Sentinel is following. Restarting on an old file reads it from the beginning; different aggregation boundaries can duplicate historical traffic, so this is not a persisted resume cursor.

Regression check (any separate terminal, from the project folder):

```powershell
go test -count=1 ./internal/collect ./internal/app
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\test-live-capture.ps1
```

W5-14: Fixture Evaluation & Export was removed from the website. The browser no longer requests /api/evaluation. Developer regression scores remain available through cmd/evaluate, cmd/evaluate-benchmark, and the diagnostic API. They are not live network accuracy scores; live FP/FN rates require independently labeled outcomes.

W5-15: After restarting `start.cmd`, click a device name in the live baseline cards or approved history to open its device page. Devices and device details show observed MAC addresses and advertised DHCP/mDNS/LLMNR names. Inventory metadata updates automatically. Names appear only after a matching announcement is captured; devices that do not advertise a name retain their IP. Multiple observed MACs are shown as evidence rather than silently choosing one. Existing learning identity records are reused; no database reset is needed.

W5-16: Restart `start.cmd` once for active identification. Observed on-link devices receive neighbor-table, system/reverse-DNS, mDNS reverse-PTR, UPnP and selected TCP-service checks. New devices are checked within the next scan cycle (30 seconds, plus probe time); retries are five minutes apart. Identification results update automatically. Manufacturer lookup uses the bundled offline IEEE registry. Private MACs and inferred device types are labeled accordingly. Open a device and use **Device label → Save label** to give it a stable name; saving a blank label restores the discovered name. Identification does not expose other devices' otherwise invisible traffic. The probes themselves generate small amounts of local traffic.

W5-17: Choose **24 hours ending at latest stored activity**, then reload the browser: the selected window remains. Repeat with device filters/sorting/search, a selected device, expanded baseline sections, observation query forms and finding selections. Page and control choices are stored in this browser; scroll is restored in the same tab. Live data is fetched again. Refresh does not approve a baseline, submit a review or trigger an AI request. Clearing browser storage resets view preferences; server labels and baselines remain in the database.

W5-18: Restart `start.cmd` for built-in subnet discovery. The dashboard shows scan phase, scope and responding-host count. Discovery-only devices have no captured traffic until real observations arrive. There is no external scanner to install.

W5-19: Open **Devices** after identification finishes, values update automatically. The list shows category, advertised model and evidence confidence. The local computer uses hardware/chassis information; printers use IPP Get-Printer-Attributes and mDNS model records. Android/eero/YoLink hostname classifications are labeled as inferences. Open a device for the supporting evidence and save a manual label if desired. An exact model is not invented when a device does not expose it. Laptop/IoT filters use the resulting classification groups.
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

## W5-21 — Counts and fresh network collection

- **Observed / Known Addresses**: traffic identities active in the selected 24 hours / all stored traffic identities.
- **Address Baseline Coverage**: stored traffic identities with a baseline / all stored traffic identities.
- **Probable device groups**: the same IPv4/IPv6 grouping shown on Devices, excluding unspecified addresses. It is not a verified physical-device count.

To clear the current network and start fresh:

1. Restart `.\start.cmd` after this update, then open **Settings** in Live API mode.
2. Select **Reset network data…**.
3. Read what will be deleted and type **RESET NETWORK**.
4. Click **Delete network data and start fresh**. The website reloads on Dashboard.
5. Capture continues from the next whole-second boundary. New records may appear immediately. Start baseline learning again and approve new profiles.

This permanently clears observations/import history, baselines/versions/learning,
findings/notes/reviews, device identities/labels, MAC associations and DNS context
from the active database. It does not delete PCAP files, logs, exported reports,
other databases, credentials or software configuration. It is not secure disk
erasure. Canceling the confirmation performs no reset. Do not confirm on a
network history you want to keep; resets cannot be undone through Sentinel.

## W5-22 — Changing addresses and identification history

1. Restart `.\start.cmd` and open **Devices** with address grouping enabled.
2. Search for this PC's hostname. Its current IPv4 address is preferred; old OS-identified addresses with matching local-interface evidence appear under **Related addresses**.
3. The MAC from the operating system is marked **Current local interface**. Older associations are shown as **Historical MACs**.
4. Expand **Identity history** for address-specific warnings. Totals include address history and can include earlier users of a reused IP.
5. Disable grouping to inspect original records. A previous local assignment is marked **historical-local-host** rather than claiming it is current.
6. Open an unknown device to read the identification reason and evidence. Pending probes are distinguished from completed probes without supported type/model evidence; no model is invented.

Historical address records are not deleted or silently merged in storage. Shared
frame MACs or matching hostnames alone do not prove that devices are identical.

## W5-23: Categories and presence

1. Restart `start.cmd` after updating the backend. Open **Devices**.
2. **Category -> Mobile devices**: Android hosts/phones/tablets belong here, not IoT.
3. **Category -> Smart home & IoT**: inspect advertised smart-device types. Use
   **Device type** to narrow the list; unknown devices stay Unknown.
4. Toggle **Has open findings** independently. Refresh the page: selections persist.
5. **Filters -> Status**: Online / Not recently seen / Not responding / Unverified.
   Values update automatically; no manual refresh is required.
6. Generate traffic from the monitored computer: it remains Online. A remote
   device's captured source traffic or successful discovery reply also qualifies.
7. Disconnect a test device. Evidence expires after six minutes; two unsuccessful
   discovery rounds (roughly ten minutes) can show Not responding. Sleeping devices
   or firewalls can cause no response, so this is not proof it is powered off.
8. Open the device page to inspect the presence reason and source/reply/check times.

## W5-24: Faster investigation pages

1. Restart `start.cmd`, then refresh the website.
2. **Devices**: labels and sorting now say **Open findings**.
3. **Alerts**: change device/risk/status filters, use Next/Previous (25 per page),
   refresh, and verify the selected page/filter survives. Global search starts at
   the first matching page. Inspect a finding to load its evidence. Close without
   saving if testing against real findings.
4. **Network Map**: select a device. Inspect compact totals, page/search the top
   destinations and expand Period and coverage. Opening details remains a separate
   action; long destination lists stay within the panel.
5. **Behavioral Analysis**: select an address with history. Verify protocol totals,
   expand baseline addresses, search findings, and page explanation choices.
   Generating an explanation remains an explicit action.

```powershell
# Optional read-only API checks (PowerShell)
$items = Invoke-RestMethod 'http://localhost:8080/api/changes?view=summary'
$items | Select-Object -First 5 id, deviceId, risk, status
$item = $items | Select-Object -First 1
if ($item) {
    $id = [Uri]::EscapeDataString($item.id)
    Invoke-RestMethod "http://localhost:8080/api/changes/$id" | Format-List
}
```

## W5-25: Local devices versus contacted destinations

1. Restart `start.cmd`; its adapter selection defines the live LAN scope.
2. **Devices / Network Map** list local host identities. Unknown device type does
   not mean an address is external.
3. Open **Contacted destinations**: public Internet addresses may appear here
   because they are peers contacted by the selected local address. They are not
   extra devices on your LAN.
4. Device/finding lists and dashboard counts exclude unrelated source identities.
   Existing historical records remain intact; no database reset is required.

## W5-26: Capture heartbeat and learning responsiveness

1. Stop an older launcher with **Ctrl+C**, then restart:

```powershell
.\start.cmd
```

2. Open **Dashboard**. Confirm **Capture connected** and a loaded device inventory.
3. Start or continue baseline learning; refresh the dashboard while capture runs.
   Inventory and learning should respond without heartbeat warnings.
4. Coverage increases only while capture heartbeats arrive. Previous gaps remain
   excluded; restarting does not erase saved observations or baselines.

## W5-28: Local-device baseline cards

1. Restart `start.cmd` and refresh **Dashboard**.
2. Compare a named device with **Devices**: matching IPv4/IPv6 addresses appear
   in one baseline card. Open an address row to review its measurements.
3. Review and approve eligible address profiles. A device with only some approved
   profiles shows **Partially approved**.
4. Devices without visible traffic wait for traffic; addresses missing from the
   current session need renewed learning. Internet peers remain destinations,
   never additional devices to train.

## W5-29: Mixed-MAC IPv4/IPv6 grouping

1. Restart `start.cmd`, refresh **Devices** and enable address grouping.
2. An IPv4/IPv6 pair with corroborated endpoint-MAC evidence appears in one row;
   expand **Related addresses** to inspect both addresses.
3. Expand identity history for the grouping explanation. Shared/reused MACs and
   unresolved ownership remain separate; the algorithm does not merge by name.
4. The same groups appear in baseline learning and the network map. Existing
   address histories remain intact; no reset is needed.

## W5-30: Broader device classification

1. Restart `start.cmd`; refresh **Devices**.
2. Check category, confidence and evidence in device details. Product-like names
   can suggest a TV or console; they do not establish an exact model.
3. Click **Refresh device inventory** on Dashboard to collect further advertised
   roles, models and service responses. Completed probes may add more evidence.
4. Generic names and uninformative responses can still remain Unknown. No reset,
   external scanner installation or upload of your network inventory is required.

## Week 6: Test W6-04, W6-06 and W6-07

Run from the project folder:

```powershell
cd "C:\path\to\Project-Sentinel"
```

1. **W6-04 and W6-06: regression tests.** Every package should finish with `ok`.

```powershell
go test -count=1 -v ./internal/store ./internal/app ./internal/config ./internal/collect ./internal/alert ./internal/httpapi ./cmd/sentinel-prune
```

Covers retention cutoffs, preserved findings/baselines, cancellation, concurrent readers, CLI preview/apply and diagnostics counters/authentication. Deletion tests use temporary databases.

2. **W6-04: preview the existing live database.** No observations are deleted. Expect `dryRun: true`, `deleted: 0`; `eligible: 0` is normal when no observations are older than 30 days. Do not add `-apply` to the live database for testing.

```powershell
go run ./cmd/sentinel-prune -database ".sentinel/live.db" -days 30
```

The database must already exist; run the desktop launcher first if this is a fresh checkout. Automatic retention defaults to 30 days, runs at startup and every 24 hours, and preserves baselines, findings/evidence, review notes and identity history. Training and queries cannot recover expired raw observations.

3. **W6-07: complete release check.** Start Docker Desktop and wait for its engine, then run:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\check-release-week8.ps1
```

Expect `FULL RELEASE CHECK PASSED`. This checks all Go/JavaScript suites, frontend lint/Vitest/build, native and three-target cross-builds, CLI exports, temporary-database pruning, both AMD64/ARM64 container runtimes and the edge OCI archive.

4. **W6-06: live diagnostics.** Start the website and keep this terminal running:

```powershell
.\start.cmd
```

In another PowerShell terminal:

```powershell
Invoke-RestMethod "http://localhost:8080/api/health/diagnostics" |
    ConvertTo-Json -Depth 8
```

Browse a few websites, wait 10–20 seconds, then repeat the diagnostics command. Expect `collection.running: true`, increasing `ingested`, `storage.mode: sqlite`, row counts and no reported errors. Buffer utilization can fall after a flush. Zero webhook counters and year-0001 timestamps mean no attempt occurred this run. Driver/socket drops are not measured. Include your configured bearer authorization header if read authentication is enabled.

5. **Inspect the latest release report:**

```powershell
$releaseReport = Get-ChildItem ".sentinel/release-week8-*/release.json" |
    Sort-Object LastWriteTime -Descending | Select-Object -First 1
Get-Content -LiteralPath $releaseReport.FullName
```

A complete pass has `docker: passed` and `complete: true`. Audit exports and diagnostic snapshots are in the same report folder.

Optional: without Docker, run local checks only. This does not complete W6-07 validation:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\check-release-week8.ps1 -SkipDocker
```

Optional: disable automatic retention before starting Sentinel:

```powershell
$env:SENTINEL_RETENTION_DAYS = "0"
.\start.cmd
```

To restore the default on a later launch, remove that environment override:

```powershell
Remove-Item Env:SENTINEL_RETENTION_DAYS -ErrorAction SilentlyContinue
```

See `docs/release-readiness.md` and `docs/deployment.md` for authentication, container deployment and Linux commands.

## W7-04: Baseline drift proposals

1. Run deterministic tests using temporary data (no three-hour wait):

```powershell
go test ./internal/learning -run Drift -count=1 -v
go test ./internal/httpapi -run Drift -count=1 -v
npm --prefix frontend run test -- LearningPanel.test.tsx
```

2. Restart the site with ` .\start.cmd ` and open Dashboard > Live baseline learning > Baseline drift review.
3. Learn and approve a baseline normally. Keep live capture connected. Proposals require three complete subsequent UTC hours, each with at least 54 covered minutes and five active minutes. A sustained new destination/protocol or P95 byte-rate shift must occur in every hour. Scans run every 15 minutes. No proposal is expected from a short demo or isolated download.
4. Inspect scan status and proposals:

```powershell
Invoke-RestMethod "http://localhost:8080/api/live/learning" |
    Select-Object driftCheckedAt, driftError, drift | ConvertTo-Json -Depth 12
```

5. Review the full candidate evidence in the dashboard. Choose Approve replacement baseline only if expected, or Dismiss proposal. Confirm the old version remains in Approved baseline history. Existing findings remain historical records; they are not automatically resolved. Approval expires after 24 hours. This workflow preserves existing activity-hour rules.

The same actions are available through POST `/api/live/learning/drift-approve` and `/api/live/learning/drift-dismiss` with JSON `{"target":"proposal-id"}`. Supply configured bearer authorization when enabled.

## W7-05: HTML audit exports and weekly digests

1. Restart the site:

```powershell
.\start.cmd
```

2. Dashboard: choose an overview period, click Export audit HTML, and open the downloaded file. Use the browser's Print > Save as PDF. It contains recorded inventory, drift, findings, review metrics and capture limitations.
3. Or export from another terminal (choose a new filename; existing files are protected):

```powershell
$auditFile = ".\sentinel-audit-$(Get-Date -Format yyyyMMdd-HHmmss).html"
go run ./cmd/report-summary -format html -out $auditFile
Start-Process $auditFile
```

For an authenticated service, set `SENTINEL_AUTH_TOKEN` in the export terminal. Optional CLI `-start` and `-end` accept explicit RFC3339 timestamps.

4. API export/status:

```powershell
Invoke-WebRequest -UseBasicParsing "http://localhost:8080/api/reports/summary?format=html" -OutFile ".\audit-api.html"
Invoke-RestMethod "http://localhost:8080/api/reports/digest" | ConvertTo-Json
```

Supply your bearer header if read authentication is enabled. Digest `enabled: false` is the default.

5. Run quick, isolated tests without sending network data to an external service or waiting a week:

```powershell
go test ./internal/report -run "HTML|Digest" -count=1 -v
go test ./internal/config -run Digest -count=1 -v
go test ./internal/httpapi -run HTMLReport -count=1 -v
go test ./cmd/report-summary -run CLIHTML -count=1 -v
npm --prefix frontend run test -- AuditExport.test.tsx
```

6. Optional real scheduled delivery: stop Sentinel, set `SENTINEL_DIGEST_WEBHOOK_URL` to your own report receiver, then:

```powershell
$env:SENTINEL_DIGEST_INTERVAL = "168h"
.\start.cmd
```

First delivery is due one week after enabling. Dashboard > Check digest schedule shows the persisted due time and delivery results. Receiver must accept JSON `{id, summary, html}`; this is not a Slack/Discord-specific payload. It contains network identities and review notes. Failures retry after 15 minutes with a stable ID; receiver-side deduplication is recommended.

To disable digest delivery, stop Sentinel and remove its configuration before restarting:

```powershell
Remove-Item Env:SENTINEL_DIGEST_WEBHOOK_URL, Env:SENTINEL_DIGEST_INTERVAL -ErrorAction SilentlyContinue
.\start.cmd
```

## W7-06: AMD64 / ARM64 edge packaging

1. Start Docker Desktop and run:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\check-edge.ps1
```

Linux/macOS equivalent (requires Node and Docker):

```sh
sh scripts/check-edge.sh
```

2. Expect `EDGE PACKAGING CHECK PASSED`. Inspect images and the latest report:

```powershell
docker image inspect sentinel-edge:amd64 --format '{{.Os}}/{{.Architecture}}'
docker image inspect sentinel-edge:arm64 --format '{{.Os}}/{{.Architecture}}'
$edgeReport = Get-ChildItem ".sentinel/edge-*/report.json" |
    Sort-Object LastWriteTime -Descending | Select-Object -First 1
Get-Content -LiteralPath $edgeReport.FullName
```

Expect `linux/amd64`, `linux/arm64`, both runtime checks passed, `complete: true`, and `physicalHardwareTested: false`. The OCI archive is beside the report. No host network database or packet capture is used for these fixture checks; images are not published.

3. For an actual Linux/Pi appliance, follow `docs/edge-deployment.md`. It provides authenticated NetFlow v5 and host-PCAP Compose modes, mirror/TAP instructions and a bounded capture acceptance procedure. Use 64-bit Pi OS. Emulation does not verify physical Pi performance, switch mirroring or complete network coverage. Website learning requires verified capture supervision, which these edge feed templates do not fabricate.


## Final presentation and reproducible evidence (W7-07)

See the [evaluation synthesis](project-synthesis.md) and [timed demo script](presentation-demo.md) for verified results, commands, expected outcomes and limitations.

```powershell
node .\scripts\collect-defense-evidence.mjs
```

This writes a fresh synthetic evidence bundle under `.sentinel/defense-...`; it does not modify live network data.


## Instant isolated presentation demo (W8-03)

```powershell
.\start.cmd --demo-seed
```

Starts empty at http://127.0.0.1:8080/ in a new isolated database. Synthetic devices and traffic arrive over time; train, review and approve baselines manually. No historical baselines or findings are loaded. See [the live simulation walkthrough](demo-script.md) for arrival patterns, event rates and real Critical prerequisites.

Audit export uses the selected dashboard period for traffic and active inventory, plus the complete saved findings history shown by unfiltered Alerts. Risk counts, review outcomes, notes, notification states and evidence come from the saved records. Restart after code changes and export a new HTML file; previously downloaded reports remain snapshots. API: `GET /api/reports/summary?findings=all&format=html&start=...&end=...`. Omit `findings=all` for a period-only historical audit.

## Live monitoring verification (W8-08)

```powershell
# All isolated live-feature regressions, including frontend checks.
node scripts/check-live.mjs

# Add real, filtered loopback capture (dumpcap/Npcap required).
node scripts/check-live.mjs --capture

# Start the actual network monitor afterward.
.\start.cmd
```

Results: `.sentinel/live-check-*/result.json` and per-step logs. Tests use temporary databases. Learning/drift uses an accelerated clock; optional loopback capture uses actual packets from the verifier's own HTTP requests. See `docs/live-monitoring-verification.md` for thresholds, webhook configuration and capture limitations. Existing stored findings retain their original severity; newly detected findings include the new risk-policy explanation.


### Shared learning and automatic updates (W8-09)

```powershell
.\start.cmd --demo-seed
```

The simulation now uses the live learning screen and backend. Choose the 10-second learning period, click Relearn baseline, wait about 90 seconds, review, tick individual profiles in the selection list and approve selected. Volume/destination deviations resume after learning and generate new findings through the same detector. Values update automatically; no refresh action is needed. Reset clears the isolated database and synthetic input resumes. See [the walkthrough](demo-script.md) for exact steps and external-integration limits.


## Check discovery arrivals and simulation audit labels

Three additional addresses respond to simulated discovery without initial capture history: `10.77.0.82`, `10.77.0.83` and `10.77.0.84`. The latter two start emitting captured traffic at 45 and 90 seconds after startup/reset, respectively; `.82` remains discovery-only. The Traffic analysis coverage counts and per-address history update through the shared API as batches are saved (normally within the next five seconds).

Optional AI settings (`SENTINEL_LLM_API_KEY`, `SENTINEL_LLM_ENDPOINT`, `SENTINEL_LLM_MODEL`, `SENTINEL_LLM_TIMEOUT` and `SENTINEL_TIMEOUT`) are now preserved by the simulation launcher. Set them in the same terminal before `start.cmd --demo-seed`. Use `Read-Host "Paste API key" -AsSecureString`: the quoted text is a prompt, not where the key goes. Paste the key when prompted. Clicking Generate explanation sends limited synthetic finding evidence to that configured provider. No key means local templates; provider failures retain the shared labeled fallback. No explanation request runs automatically.

Simulated name/model responses take 3–5 seconds per address. The shared discovery engine checks up to four addresses concurrently, so early arrival bursts show both waiting and active checks. Subnet responses establish presence only; they do not pre-fill the name/type results of unfinished identification. The identification progress bar is visible while these checks are outstanding and returns to monitoring afterward. This response delay applies only to simulated input, not live network requests.

Stop the previous launcher with Ctrl+C, then run from the project root:

```powershell
.\start.cmd --demo-seed
```

1. Open `http://127.0.0.1:8080/`. The fresh simulation starts empty; addresses arrive quickly, then more slowly. No baseline is approved automatically.
2. Expand **Identification activity details**. After the initial subnet search finishes, note its search pass/result. New addresses should still receive name/type checks without a new subnet-search pass. The main known-address total and identification workload update automatically. Fast checks can finish between updates; a long-running progress bar is not required.
3. Click **Export audit HTML**. Open the newly downloaded file, not an older export. Its opening summary must start with **SIMULATED NETWORK DATA**, qualifying the report as generated walkthrough data rather than a real-network assessment.
4. Print the HTML to PDF if desired. The same qualification must remain in the PDF.

This uses an isolated simulation database and does not reset the live database. A new scheduled subnet search after its normal interval is expected; a new address alone should not restart it.

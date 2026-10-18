# Sentinel demo: start to finish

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
6. **Fixture Evaluation & Export:** inspect scores and export JSON. These use controlled test scenarios, not your PCAP's accuracy.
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

## 8. Terminal 3: test explanation and export (W5-04)

```powershell
Invoke-RestMethod "$api/changes/$changeId/explanation" | Format-List

$evaluationFile = Join-Path $env:TEMP "sentinel-fixture-evaluation.json"
Invoke-WebRequest -UseBasicParsing "$api/evaluation" -OutFile $evaluationFile
Get-Content $evaluationFile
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

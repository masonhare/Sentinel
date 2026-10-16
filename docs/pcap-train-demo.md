# PCAP demo and investigation notes test

First, capture traffic in Wireshark and save two files in your project folder:

sentinel-test.pcap — normal traffic for baseline training.
sentinel-test-2.pcap — later traffic to compare against the baseline.

Save both as Wireshark/tcpdump/... - pcap, Uncompressed.

## Terminal 1: import, train, and start the backend

Replace the project folder path with yours:

```powershell
cd "C:\path\to\Project-Sentinel"

go run ./cmd/import-pcap -file .\sentinel-test.pcap -db .\baseline-demo.db

go run ./cmd/train-baseline -db .\baseline-demo.db -start "2026-10-12T21:00:00Z" -end "2026-10-12T22:00:00Z"
```


Those training timestamps cover October 12, 2026, 2–3 PM Los Angeles time. Change them if your first capture was recorded during a different period.

Once training succeeds, analyze the second capture. Stop any older backend with
Ctrl+C before starting another on port 8080. Clear conflicting settings first:

```powershell
Remove-Item Env:SENTINEL_FIXTURE_SCENARIO, Env:SENTINEL_FIXTURE, Env:SENTINEL_FLOW_PATH, Env:SENTINEL_FLOW_LOG_PATH -ErrorAction SilentlyContinue

$env:SENTINEL_DATABASE_PATH = ".\baseline-demo.db"
$env:SENTINEL_COLLECTOR_SOURCE = "pcap"
$env:SENTINEL_PCAP_PATH = ".\sentinel-test-2.pcap"
$env:SENTINEL_ANALYSIS_INTERVAL = "0s"
$env:SENTINEL_PORT = "8080"

go run ./cmd/sentinel
```

Leave Terminal 1 running.


## Terminal 2: start the frontend

Open a separate PowerShell terminal:

```powershell
cd "C:\path\to\Project-Sentinel\frontend"

npm ci
npm run dev
```


Replace the folder path with yours. Leave this terminal running too.

## View the results

Open http://localhost:5173/, select Live API, and click Refresh.

Dashboard: traffic graph and baseline coverage.
Alerts: detected differences from the baseline.
Behavioral Analysis: select a device to see its baseline and findings.

For older captures, select 24 hours ending at latest stored activity.

The same database must be used for import, training, and analysis. Saved findings remain between runs. Detected differences are not automatically evidence of an attack.

The second PCAP adds observations to the database; it does not replace the first
capture or retrain its baselines. Keep local captures and databases out of Git.

## W5-02: test investigation notes through the API

Use **Terminal 1 for the backend**, **Terminal 2 for the frontend**, and a new
**Terminal 3 for API commands**. The frontend is optional for these notes tests:
W5-02 adds backend functionality; the website notes editor belongs to W5-07.
These commands edit the selected finding in your demo database.

### A. Terminal 1: serve your existing findings

If the backend from the PCAP demo is still running with the correct SQLite
settings, proceed to B. Otherwise, stop the old backend with Ctrl+C and run:

```powershell
cd "C:\path\to\Project-Sentinel"

Remove-Item Env:SENTINEL_FIXTURE_SCENARIO, Env:SENTINEL_FIXTURE, Env:SENTINEL_FLOW_PATH, Env:SENTINEL_FLOW_LOG_PATH, Env:SENTINEL_PCAP_PATH -ErrorAction SilentlyContinue

$env:SENTINEL_DATABASE_PATH = ".\baseline-demo.db"
$env:SENTINEL_COLLECTOR_SOURCE = "none"
$env:SENTINEL_ANALYSIS_INTERVAL = "0s"
$env:SENTINEL_PORT = "8080"

go run ./cmd/sentinel
```

Replace the project path with yours. Use the database that contains your saved
findings (for example, `pcap-demo.db` if that was used earlier). Source `none`
serves saved data without importing another capture. Leave Terminal 1 running.
A new PowerShell window does not retain settings from a previous window.

### B. Terminal 3: select one finding

Open another PowerShell window. These HTTP commands work from any folder.
Run them in order. The explicit JSON decoding avoids the nested-array issue
encountered with Windows PowerShell's `@(Invoke-RestMethod ...)` pattern.

```powershell
$response = Invoke-WebRequest -UseBasicParsing "http://localhost:8080/api/changes"
$findings = ConvertFrom-Json -InputObject $response.Content

$findings | Select-Object id, deviceId, status

$finding = $findings | Select-Object -First 1

if ([string]::IsNullOrWhiteSpace($finding.id)) {
    throw "No finding ID was selected. Check the database and whether detection produced findings."
}

$changeId = [Uri]::EscapeDataString($finding.id)
```

If the guard reports an error, stop here: do not send PATCH with an empty ID.
Use the database containing your findings, or complete the PCAP demo first.

### C. Terminal 3: save a note without changing status

```powershell
$body = @{
    notes = "Testing investigation notes. Checking this destination."
    reviewedBy = "x"
} | ConvertTo-Json

Invoke-RestMethod -Method Patch `
    -Uri "http://localhost:8080/api/changes/$changeId" `
    -ContentType "application/json" `
    -Body $body |
    Select-Object id, status, notes, reviewedBy, notesUpdatedAt, updatedAt |
    Format-List
```

Expected: the note, reviewer `x`, and a UTC annotation timestamp. Status
remains what it was before the edit; adding a note does not automatically review
or explain a finding.

### D. Terminal 3: retrieve the saved note

```powershell
Invoke-RestMethod "http://localhost:8080/api/changes/$changeId" |
    Select-Object id, status, notes, reviewedBy, notesUpdatedAt |
    Format-List
```

The GET response should contain the same note, reviewer, and annotation timestamp
as PATCH. This confirms the API returns the saved record.

### E. Terminal 3: change status and preserve the note

```powershell
Invoke-RestMethod -Method Patch `
    -Uri "http://localhost:8080/api/changes/$changeId" `
    -ContentType "application/json" `
    -Body '{"status":"reviewing"}' |
    Select-Object status, notes, reviewedBy, notesUpdatedAt, updatedAt |
    Format-List
```

Expected: `reviewing`, with the same note and reviewer. Only the overall review
update time changes; notesUpdatedAt does not change for status-only edits.
Repeating identical values is a no-op.

### F. Terminal 1: restart, then verify from Terminal 3

Press **Ctrl+C in Terminal 1**, then run this in that same terminal:

```powershell
go run ./cmd/sentinel
```

The same terminal retains the database settings. Keep Terminal 3 open so
`$changeId` remains available. Once the backend starts, run in **Terminal 3**:

```powershell
Invoke-RestMethod "http://localhost:8080/api/changes/$changeId" |
    Select-Object status, notes, reviewedBy, notesUpdatedAt |
    Format-List
```

Expected: the reviewing status, note, reviewer, and annotation timestamp all
survive restart. Persistence requires the same SQLite file; memory storage does
not survive restart. Restarting in PCAP mode also verifies repeated detection
preserves your annotations and review.

Notes allow up to 4000 Unicode characters, reviewer names up to 200. Empty
strings clear annotations; omitted fields remain unchanged. Reviewer names are
self-reported, not authenticated identities.

### G. Optional: automated checks in Terminal 3

```powershell
cd "C:\path\to\Project-Sentinel"

go test -count=1 ./internal/store ./internal/httpapi
```

These tests use temporary databases, not your demo database. They cover legacy
migration, reopening SQLite, concurrent edits, annotation limits, replay
preservation, and API behavior.

When finished, press **Ctrl+C in Terminals 1 and 2** to stop Go and Vite.

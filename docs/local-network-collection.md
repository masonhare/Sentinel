# Local network collection workflow

This guide covers W4-05 using the current file-based collectors and W4-04 training
command. Run commands from the repository root unless a different folder is shown.
Commands assume Windows PowerShell, Go, and Node/npm for the React website.

## What this workflow does

```text
Wireshark/dumpcap -> completed PCAP -> import observations into SQLite
                                 -> train baselines from normal observations
Later completed PCAP -> Sentinel collection + detection -> HTTP API -> Live API UI
```

Sentinel extracts device/destination identifiers, protocol labels, byte counts,
collector-reported connection counts, and timestamps. It does not decrypt or
inspect encrypted application payloads. The original PCAP can contain packet
payloads even though Sentinel stores metadata. Keep captures and databases private
and outside Git; capture only on devices/networks you own or have permission to
monitor. The examples below use a separate local folder and database.

A laptop capture generally sees that laptop's traffic and some broadcasts, not
all traffic between other LAN devices. Whole-network visibility may require an
authorized router capture, switch port mirroring, or a network TAP. Promiscuous
mode alone does not make switched traffic visible. Do not expect a complete
inventory from a host-only capture.

## 1. Prepare capture tools and a separate test folder

Install [Wireshark for Windows](https://www.wireshark.org/download.html), including
Npcap and its command-line tools. Npcap is needed for new packet capture; reading
an existing capture does not require a capture driver. See the official
[Windows installation instructions](https://www.wireshark.org/docs/wsug_html_chunked/ChBuildInstallWinInstall.html).

In PowerShell at your Project-Sentinel repository root:

```powershell
$repoPath = (Get-Location).Path
$labPath = Join-Path $env:USERPROFILE ("SentinelLab-" + (Get-Date -Format "yyyyMMdd-HHmmss"))
New-Item -ItemType Directory -Path $labPath | Out-Null
$databasePath = Join-Path $labPath "sentinel.db"
$normalCapture = Join-Path $labPath "normal.pcap"
$dumpcap = Join-Path $env:ProgramFiles "Wireshark\dumpcap.exe"
$editcap = Join-Path $env:ProgramFiles "Wireshark\editcap.exe"
Test-Path $dumpcap
Test-Path $editcap
& $dumpcap -D
```

Both file checks should be `True`. The final command lists capture interfaces.
Choose the numbered Ethernet/Wi-Fi interface carrying your test traffic; a VPN or
loopback interface may capture different traffic. If Wireshark is installed
elsewhere, adjust the executable paths.

## 2. Capture a short normal sample

Set the interface number from the list. This command stops after 60 seconds and
writes classic PCAP. While it runs, use a familiar website or ordinary application
on the test device. Do not generate an attack to create training data.

```powershell
$interfaceNumber = 1 # Replace with your interface number from dumpcap -D.
$captureStarted = [DateTime]::UtcNow
& $dumpcap -i $interfaceNumber -a duration:60 -F pcap -w $normalCapture
if ($LASTEXITCODE -ne 0) { throw "Capture failed; check the message above." }
$captureFinished = [DateTime]::UtcNow
```

The interface selection, duration limit, file format, and output options are
specified in the [dumpcap manual](https://www.wireshark.org/docs/man-pages/dumpcap.html).
Wait for capture to finish before importing: a file still being written may be
incomplete. A 60-second capture is a workflow smoke test, not representative
training for production. Use longer, representative normal activity before relying
on the resulting ranges; Sentinel does not know how much unobserved time was idle.

Alternatively, use Wireshark's interface list to start a capture, stop it, and
save/export in classic PCAP format. Merely renaming `.pcapng` to `.pcap` does not
convert it. For an existing PCAPNG capture:

```powershell
& $editcap -F pcap (Join-Path $labPath "input.pcapng") $normalCapture
if ($LASTEXITCODE -ne 0) { throw "Conversion failed; check capture format/link type." }
```

Run this conversion only as an alternative to the new capture above; use a fresh
output filename when keeping both. See the [editcap manual](https://www.wireshark.org/docs/man-pages/editcap.html).
PCAPNG with multiple incompatible link types may require exporting one interface
first. Format conversion does not add parser support for unsupported link types.
The current parser handles Ethernet, Linux cooked v1, and raw IPv4 (link type 12);
Windows loopback or raw 802.11 captures may not be usable. Prefer ordinary
Ethernet-style captures and verify that observations were actually imported.

## 3. Import observations into SQLite

```powershell
go run ./cmd/import-pcap -file $normalCapture -db $databasePath
if ($LASTEXITCODE -ne 0) { throw "Import failed; do not continue to training." }
```

The output should report observations and show the parsed device IDs. Empty output
or `no observations collected` requires checking the interface, traffic, and link
type before continuing. Import alone stores observations; it does not train
baselines or run detection. Without `-db` or `SENTINEL_DATABASE_PATH`, this command
uses temporary memory and its observations disappear on exit.

The CLI also supports `-subnet "192.168.1.0/24"`,
`-ip-map "192.168.1.50=laptop-a"`, and
`-mac-map "66:77:88:99:aa:bb=laptop-a"` (replace examples with actual values).
Use a consistent identity mapping throughout the workflow. The service's current
PCAP environment settings do **not** expose these custom mappings; use the default
IDs for this end-to-end example so later service analysis uses the same IDs.
Do not import the same capture under different mappings into the same test database.

Unchanged normalized capture batches are replay-safe in the built-in stores, even
after SQLite restart. Modified/appended or overlapping captures are distinct
batches and can double-count shared traffic. Use completed, immutable,
non-overlapping captures. Old rows imported before replay protection have no
fingerprint and are not repaired automatically. PCAP `connections` currently counts
packets, not unique TCP sessions; byte totals derive from captured packet lengths.

## 4. Train from the normal observation period

For the capture created in step 2, compute UTC whole-hour boundaries enclosing it:

```powershell
$trainingStart = $captureStarted.Date.AddHours($captureStarted.Hour).ToString("yyyy-MM-ddTHH:mm:ssZ")
$trainingEnd = $captureFinished.Date.AddHours($captureFinished.Hour + 1).ToString("yyyy-MM-ddTHH:mm:ssZ")
go run ./cmd/train-baseline -db $databasePath -start $trainingStart -end $trainingEnd
if ($LASTEXITCODE -ne 0) { throw "Training reported errors; inspect its JSON report." }
```

For an existing capture, select timestamps from that capture's actual observation
period, not the time you imported it. Set `$trainingStart` and `$trainingEnd` to
explicit RFC3339 UTC strings before running the command. The window is `[start,
end)`: start is included; end is excluded. Add `-device "DEVICE_ID"` to select one
exact ID from import output. Omitting it trains all devices with data in the window.

The default measurement window is one hour, with complete UTC-aligned boundaries.
`-measurement-window 30m` allows half-hour intervals when suitable. Sparse capture
coverage can make the learned totals much smaller than a full hour's true traffic.
Training must use normal behavior: never include known deviations merely to make
warnings disappear. The trainer cannot determine whether your selected data is safe
or representative on your behalf.

The JSON report lists `trained`, `skipped`, `errors`, the source period, and the
measurement interval. Empty periods do not create baselines. Invalid records reject
that device's training and preserve its previous baseline, while valid devices may
still train. Re-training replaces each device's current snapshot; cancellation does
not undo snapshots already saved. It does not rewrite findings or review history.
See [training details](../README.md#train-baselines-from-stored-observations-w4-04).

## 5. Start the backend using the database

Clear earlier fixture/file settings, including supported legacy aliases, to avoid
conflicting collector settings or accidentally reseeding fixture baselines:

```powershell
'SENTINEL_FIXTURE_SCENARIO', 'SENTINEL_FIXTURE', 'SENTINEL_PCAP_PATH', 'SENTINEL_FLOW_PATH', 'SENTINEL_FLOW_LOG_PATH', 'SENTINEL_COLLECTOR', 'SENTINEL_FLOW_FORMAT' | ForEach-Object {
    Remove-Item -LiteralPath "Env:$_" -ErrorAction SilentlyContinue
}
$env:SENTINEL_DATABASE_PATH = $databasePath
$env:SENTINEL_COLLECTOR_SOURCE = "none"
$env:SENTINEL_ANALYSIS_INTERVAL = "0s"
$env:SENTINEL_PORT = "8080"
go run ./cmd/sentinel
```

Leave this terminal running. `none` serves existing observations/baselines without
collecting or detecting new traffic. SQLite observations, baselines, findings, and
reviews persist when reopening the same file. Relative database paths depend on the
terminal's current directory; this guide uses an absolute path. Fixture mode seeds
example baselines on startup and can overwrite trained snapshots for sample IDs.

## 6. Open the website and check the API

Open a second PowerShell terminal at the repository root:

```powershell
Set-Location .\frontend
npm install
npm run dev
```

Open the Local URL printed by Vite, normally <http://localhost:5173>. Keep both
terminals running. Select **Live API**, not **Design preview**. The frontend proxies
`/api` to port 8080. If either port is occupied, stop your earlier process; avoid
silently switching ports without also updating proxy/CORS settings.

- Settings should show SQLite storage and collector `none`.
- Devices should contain IDs with imported observations; open a device to inspect
  its saved baseline and observation history.
- On Dashboard, use **24 hours ending at latest stored activity** for old captures.
  Last 24 hours (current time) can correctly show zero for historical input.
- In observation queries, select the correct device and UTC period. Browser display
  times may be local; API timestamps are UTC.
- Training alone creates no new findings, so an empty Alerts page is expected here.

In a third terminal, inspect API responses independently of the website:

```powershell
Invoke-RestMethod http://localhost:8080/api/health
Invoke-RestMethod http://localhost:8080/api/runtime
$devices = @(Invoke-RestMethod http://localhost:8080/api/devices)
$devices | Format-Table
if ($devices.Count -eq 0) { throw "No devices imported into the running service's database." }
$deviceId = [Uri]::EscapeDataString($devices[0].id)
Invoke-RestMethod "http://localhost:8080/api/baselines/$deviceId" | ConvertTo-Json -Depth 10
```

For observation queries, substitute the same training period selected earlier
(variables do not transfer between terminals):

```powershell
$start = "2026-10-01T09:00:00Z" # Replace with your capture's UTC start.
$end = "2026-10-01T12:00:00Z"   # Replace with your capture's UTC end.
$queryStart = [Uri]::EscapeDataString($start)
$queryEnd = [Uri]::EscapeDataString($end)
Invoke-RestMethod "http://localhost:8080/api/observations?deviceId=$deviceId&start=$queryStart&end=$queryEnd" | ConvertTo-Json -Depth 10
Invoke-RestMethod http://localhost:8080/api/changes | ConvertTo-Json -Depth 10
```

## 7. Analyze a later capture

Stop the Go service with Ctrl+C in its terminal. Record a later, non-overlapping
capture using the selected interface; keep this separate from normal training data:

```powershell
$laterCapture = Join-Path $labPath "later.pcap"
& $dumpcap -i $interfaceNumber -a duration:60 -F pcap -w $laterCapture
if ($LASTEXITCODE -ne 0) { throw "Later capture failed." }
$env:SENTINEL_COLLECTOR_SOURCE = "pcap"
$env:SENTINEL_PCAP_PATH = $laterCapture
$env:SENTINEL_ANALYSIS_INTERVAL = "0s"
go run ./cmd/sentinel
```

Startup imports that file and detects changes against saved baselines. Review the
printed results and refresh the website. Normal traffic may produce no findings;
new devices/destinations, unusual activity hours, or volume spikes can produce
findings. They are evidence to review, not proof of an attack. Automatic detection
uses each device's baseline measurement duration (one hour without a baseline).

To exercise repeated analysis, stop the backend, set
`$env:SENTINEL_ANALYSIS_INTERVAL = "30s"`, and run `go run ./cmd/sentinel` again.
This reopens the configured file every 30 seconds; it does not capture new packets
or watch a folder. The same unchanged batch should not inflate device totals, and
repeated detections should preserve saved reviews. New file contents still require
a completed capture. Stop the service before switching to a different file or
training against a stable dataset. A scheduler error is printed and ends the service;
check the terminal if the API becomes unavailable.

## Alternative: supported flow-log files

The service can read timestamped newline-delimited JSON, CSV, or a supported binary
NetFlow v5 export through the flow adapter. Arbitrary router exports need conversion
to a supported schema; this is not a NetFlow/IPFIX UDP listener. Prefer one JSON
object per line rather than a pretty-printed array:

```json
{"deviceId":"laptop-a","destination":"updates.example.net","protocol":"https","bytes":12000,"connections":2,"timestamp":"2026-10-01T09:15:00Z"}
```

Equivalent CSV:

```csv
device_id,destination,protocol,bytes,connections,timestamp
laptop-a,updates.example.net,https,12000,2,2026-10-01T09:15:00Z
```

These are schema examples, not your live data. JSON/CSV records require valid
capture timestamps; missing/invalid times are rejected instead of being replaced
with today's time. Keep byte/connection definitions consistent with the source.
The NetFlow v5 implementation uses the export timestamp and packet count for its
observation time/connection count; it is not precise per-session timing.

After stopping the backend, use the same database settings from step 5:

```powershell
Remove-Item Env:SENTINEL_PCAP_PATH -ErrorAction SilentlyContinue
$env:SENTINEL_COLLECTOR_SOURCE = "flow"
$env:SENTINEL_FLOW_PATH = Join-Path $labPath "flows.jsonl"
$env:SENTINEL_FLOW_FORMAT = "json"
$env:SENTINEL_ANALYSIS_INTERVAL = "0s"
go run ./cmd/sentinel
```

Create/export the actual file first. Use `csv`, `netflow5`, or `auto` as appropriate.
Flow startup stores observations **and** runs detection; with no baseline it may
create new-device findings before training. Stop the service and run the training
command on a verified normal period, then restart analysis. Existing findings are
not automatically cleared by training; review them separately.

## Troubleshooting

| Symptom | Check / action |
| --- | --- |
| `dumpcap.exe` not found | Install Wireshark command-line tools or correct `$dumpcap` to the actual installation path. |
| No interfaces / capture permission denied | Confirm Npcap is installed and the selected adapter is active. If Npcap was installed with administrator-only capture access, use an elevated capture terminal. Go import and the website do not inherently need administrator rights. |
| Zero packets / no observations | Generate ordinary traffic on the selected interface, inspect the file in Wireshark, and verify its link type. ARP-only, unsupported frames, or captures on the wrong adapter can yield no observations. |
| PCAPNG unsupported | Convert with `editcap -F pcap`; renaming the extension is insufficient. |
| Corrupt/truncated PCAP | Finish capture before reading it. Re-export a valid supported capture; do not analyze a file currently being written. |
| SQLite initialization error | Check the path, parent directory, file permissions, and whether another tool holds a lock. A configured database failure does not fall back silently to memory. |
| Website missing / npm cannot find package.json | Run `npm run dev` from `frontend`, and keep that terminal open. |
| Port 8080 bind error | Stop your previous Sentinel terminal with Ctrl+C before starting another instance. |
| API error while preview works | Start the Go service on port 8080; preview uses sample data and does not prove the backend is running. |
| Settings says memory | Set `SENTINEL_DATABASE_PATH` in the backend terminal before starting it; frontend environment variables cannot change backend storage. |
| Training skips a device / baseline 404 | Verify exact device ID, matching database, and a window containing that device's observations. Baseline-only devices do not necessarily appear in observation-derived inventory. |
| Training rejects boundaries | Use explicit RFC3339 timezone timestamps and complete UTC measurement intervals. Default: whole-hour start/end with end after start. |
| Baseline seems stale or disappears | Retrain after selecting representative normal history; avoid fixture mode reseeding sample IDs. Refresh the UI and confirm the same database. Training does not retroactively reclassify existing findings. |
| Graph empty but devices exist | Use the capture's actual period or latest-stored-activity overview, rather than today's window. |
| Expected more network devices | Host capture does not provide whole-LAN visibility. Check authorized router/SPAN/TAP capture options. |
| Scheduler enabled but no new traffic | It replays a file; it does not start physical capture. `0s` disables it, `30s` enables a 30-second cadence after restart. |
| Totals already inflated | Old data and overlapping imports are not repaired by batch replay protection. Repeat the workflow with original, non-overlapping captures and a fresh test database. |
| Device shown online | Current inventory status is a placeholder, not a reachability test. PCAP packet counts are not TCP-session counts. |

## Verification without capturing traffic

From the repository root:

```powershell
go test -count=1 ./internal/collect ./internal/baseline ./internal/store ./internal/app ./cmd/import-pcap ./cmd/train-baseline
go run ./cmd/import-pcap -help
go run ./cmd/train-baseline -help
```

These tests use generated observations/captures and temporary databases. They do
not start live capture or change your existing database. For full project checks,
see [Week 4 verification](kanban/week-4.md#local-verification-for-w4-09-through-w4-13).

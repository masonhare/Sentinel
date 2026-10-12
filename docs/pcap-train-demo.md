# PCAP demo

First, capture traffic in Wireshark and save two files in your project folder:

sentinel-test.pcap — normal traffic for baseline training.
sentinel-test-2.pcap — later traffic to compare against the baseline.

Save both as Wireshark/tcpdump/... - pcap, Uncompressed.

Terminal 1: import, train, and start the backend
Replace the project folder path with yours:

cd C:\...\Project-Sentinel

go run ./cmd/import-pcap -file .\sentinel-test.pcap -db .\baseline-demo.db

go run ./cmd/train-baseline -db .\baseline-demo.db -start "2026-10-12T21:00:00Z" -end "2026-10-12T22:00:00Z"


Those training timestamps cover October 12, 2026, 2–3 PM Los Angeles time. Change them if your first capture was recorded during a different period.

Once training succeeds, analyze the second capture:

$env:SENTINEL_DATABASE_PATH = ".\baseline-demo.db"
$env:SENTINEL_COLLECTOR_SOURCE = "pcap"
$env:SENTINEL_PCAP_PATH = ".\sentinel-test-2.pcap"
$env:SENTINEL_ANALYSIS_INTERVAL = "0s"
$env:SENTINEL_PORT = "8080"

go run ./cmd/sentinel


Terminal 2: start the frontend
Open a separate PowerShell terminal:

cd C:\...\Project-Sentinel\frontend

npm ci
npm run dev


Replace the folder path with yours. Leave this terminal running too.

View the results
Open http://localhost:5173/, select Live API, and click Refresh.

Dashboard: traffic graph and baseline coverage.
Alerts: detected differences from the baseline.
Behavioral Analysis: select a device to see its baseline and findings.

For older captures, select 24 hours ending at latest stored activity.

The same database must be used for import, training, and analysis. Saved findings remain between runs. Detected differences are not automatically evidence of an attack.

Press Ctrl+C in both terminals when finished. 
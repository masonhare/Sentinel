# Sentinel dashboard

React and TypeScript dashboard based on the supplied Sentinel Figma design.
Screens: dashboard, discovered devices, device detail, alerts and review,
logical network map, behavioral analysis, and settings.

## Start

From the `frontend` directory:

```powershell
npm install
npm run dev
```

Open the URL printed by Vite (normally http://localhost:5173).

## Data modes

Optional **Design preview** uses explicitly labeled sample data to show the
reference layout without a running Go service. Preview review actions affect
only the sample data in this browser session.

**Live API** is the default and uses the Go endpoints through Vite's `/api` proxy to
http://localhost:8080. Start `go run ./cmd/sentinel` in a separate terminal at
the repository root. Use `SENTINEL_FIXTURE_SCENARIO=volume-spike` to populate
observations and findings. Click Refresh after changing the service's data.
Connection errors remain visible; sample data never silently replaces API data.

| Screen         | Data/action                                                                                     |
| -------------- | ----------------------------------------------------------------------------------------------- |
| Header/sidebar | GET /api/health                                                                                 |
| Dashboard      | GET /api/overview; real 24-hour byte/connection totals, finding counts and baseline coverage    |
| Devices        | GET /api/devices; browser search, type/status filters and sorting                               |
| Device detail  | Complete baseline; observation query by exact device, UTC window and protocol; JSON export      |
| Alerts         | GET /api/changes and /api/changes/{id}; PATCH /api/changes/{id}                                 |
| Network map    | Logical view of devices and finding evidence; node selection and device detail                  |
| Analysis       | Baseline/observation comparison, recorded findings, GET /api/evaluation and JSON export         |
| Settings       | GET /api/runtime: effective service, collector, scheduler and storage configuration (read-only) |

Device history queries the seven days ending at its last recorded observation,
so historical imported fixtures remain visible. The chart shows individual
observation volumes, not daily aggregated totals. Timeline days are UTC and end
at the latest finding for the selected device. The service does not provide
baseline confidence, MAC addresses, behavioral
scores, physical topology, authentication, notification delivery, or configurable
capture/retention/AI settings. These are shown as samples in preview mode or
explicitly unavailable in live mode. Backend device status/type/name placeholders
are not proof of device identity or reachability. Review updates currently reset
when the Go service restarts.

Dashboard activity uses 24 hourly buckets over `[start, end)`. Choose current time
or the latest stored activity to inspect historical fixtures. Baseline coverage
counts saved snapshots; fixture execution time measures controlled detector runs,
not live event-to-alert latency. Alerts send exact device/risk/status filters to
the API. Refresh manually or enable the 30-second refresh option. Full evaluation
reports include expected findings, detections, scoring and execution timings.
Settings in Design preview remains a local browser draft; it does not configure
the Go service. Live settings reflects existing environment configuration.

## Checks

Charts draw in on entry and animate updated values. Pages, cards, tables, map
nodes and dialogs use brief entrance transitions; controls provide hover, focus
and press feedback. Operating-system reduced-motion preferences disable these
animations. The motion changes presentation only, not traffic data or API behavior.

```powershell
npm run build
npm run lint
```

Manual regression flow:

1. Open each sidebar screen in preview mode; Devices → Laptop A → Back.
2. Filter IoT devices, search by address, change status filter, and sort.
3. Open an alert, inspect evidence, save a review state, and filter by that state.
4. Select nodes on the map and devices in Behavioral Analysis.
5. Edit settings; discard, reset, save a local draft, and reload to check storage.
6. Start the fixture Go service, select Live API, and repeat device/review flows.
7. Inspect the five evaluation scenarios and export their JSON report.
8. Stop the service and Refresh: connection errors must appear without sample data.
9. Check desktop and 390-pixel mobile widths for navigation and horizontal overflow.

`App.tsx` manages navigation and data mode; `pages.tsx` contains monitoring views;
`Settings.tsx` contains the local settings draft; `ui.tsx` holds shared display
components; `api/` defines transport/types; `data/designPreview.ts` holds design
samples. Earlier scaffold components remain in `components/` but are not mounted
by the new application.

`ReferenceViews.tsx` reproduces the supplied network-map and behavioral-analysis
preview screens, including their sample topology, score, protocol percentages,
and AI explanation text. Those values are design samples only. Live views keep
their existing endpoint integration and do not present these samples as telemetry.

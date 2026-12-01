import { startLiveUpdates } from "./liveUpdates";
const AuditExport = lazy(() => import("./AuditExport"));
import { useViewState } from "./viewState";
import { lazy, Suspense, useEffect, useState } from "react";
import LearningPanel from "./LearningPanel";
import DiscoveryPanel from "./DiscoveryPanel";
import { inventoryRows } from "./deviceInventory";
import type {
  ApiChange,
  ApiDevice,
  ApiOverview,
  HealthResponse,
  RuntimeConfig,
} from "./api/types";
import { getOverview } from "./api/client";
import { AnimatedMetric, Badge, Chart, DeviceStatusWheel, Empty, Panel } from "./ui";
import { collectorLabel, bytes, date, riskTone } from "./format";
import { portalSession } from "./portalSession";
import SkeletonLoader from "./components/SkeletonLoader/SkeletonLoader";

export default function LiveDashboard({
  devices,
  changes,
  health,
  runtime,
  apiError,
  refresh,
  search,
  onDevice,
  onAlerts,
  onSettings,
}: {
  devices: ApiDevice[];
  changes: ApiChange[];
  health?: HealthResponse;
  runtime?: RuntimeConfig;
  apiError: string; 
  refresh: number;
  search: string;
  onDevice: (id: string) => void;
  onAlerts: () => void;
  onSettings: () => void;
}) {
  const [anchor, setAnchor] = useViewState("dashboard.anchor", "now");
  const [result, setResult] = useState<{ report?: ApiOverview; error: string }>(
    { error: "" },
  );
  const latest = Math.max(
    0,
    ...devices.map((d) => new Date(d.lastSeen).getTime()),
    ...changes.map((c) => new Date(c.createdAt).getTime()),
  );
  const end =
    anchor === "latest" && latest
      ? new Date(latest + 1).toISOString()
      : undefined;
  const start = end
    ? new Date(new Date(end).getTime() - 86400000).toISOString()
    : undefined;
  useEffect(() => {
    const controller = new AbortController();
    const stop = startLiveUpdates(() => getOverview(controller.signal, start, end)
      .then((report) => {
        if (!controller.signal.aborted) setResult({ report, error: "" });
      })
      .catch((e) => {
        if (!controller.signal.aborted)
          setResult(current => ({...current, error: e instanceof Error ? e.message : "Overview unavailable"}));
      })
    , controller.signal);
    return () => {stop();controller.abort();};
  }, [refresh, start, end]);
  const report = result.report;
  const inactiveSource = runtime?.collector === "netflow" && report?.knownDevices === 0;
  const awaitingTraffic = inactiveSource && report?.knownDevices === 0;
  const addresses = inventoryRows(devices, false);
  const withoutTraffic = addresses.filter(d => d.totalBytes === 0 && d.totalConnections === 0);
  const withTraffic = addresses.length - withoutTraffic.length;
  const metrics = [
    [
      "All known addresses",
      String(addresses.length),
      `Across ${inventoryRows(devices, true).length} probable devices; one device can use several addresses`,
      awaitingTraffic ? "yellow" : "blue",
    ],
    [
      "Findings in window",
      report && !awaitingTraffic ? String(report.changesInWindow) : "—",
      report
        ? `${report.openChanges} open findings across all dates`
        : "Waiting for API",
      "yellow",
    ],
    [
      "Approved traffic profiles",
      report && !awaitingTraffic ? `${report.devicesWithBaseline} / ${report.knownDevices}` : "—",
      "Saved baselines / addresses with capture history. Discovery alone cannot train a traffic baseline.",
      "blue",
    ],
    [
      "Recorded Traffic",
      report && !awaitingTraffic ? bytes(report.totalBytes) : "—",
      awaitingTraffic ? "No flow records received" : "Recorded bytes in the selected 24 hours",
      "blue",
    ],
  ];
  const open = changes.filter(
    (c) => c.status === "detected" || c.status === "reviewing",
  );
  const flagged = devices.filter((d) =>
    open.some((c) => c.deviceId === d.deviceId),
  ).length;
  const online = devices.filter((d) =>
    !open.some((c) => c.deviceId === d.deviceId) && d.status.toLowerCase() === "online",
  ).length;
  const offline = devices.length - flagged - online;
  const recent = changes.filter((c) =>
    `${c.deviceId} ${c.summary}`.toLowerCase().includes(search.toLowerCase()),
  ).sort((a,b)=>Date.parse(b.createdAt)-Date.parse(a.createdAt)||a.id.localeCompare(b.id));
  const noActivity =
    report !== undefined &&
    report.totalBytes === 0 &&
    report.totalConnections === 0;

  let emptyReason: string;
  if (inactiveSource) {
    emptyReason = "No flow data is arriving. Restart with start.cmd for desktop capture.";
  } else if (runtime?.collector === "none") {
    emptyReason =
      (portalSession() ? "No collector configured for this workspace. Viewing or signing into a workspace does not start collection." : "No data source is configured. Start Sentinel with a fixture, PCAP file, or flow log.");
  } else if (devices.length > 0 && anchor === "now") {
    emptyReason =
      "No activity in the last 24 hours. Stored data is older than this window.";
  } else {
    emptyReason = "Collection is configured, but nothing has been recorded yet.";
  }
  return (
    <>
      <div className="toolbar">
        <label>
          Overview window{" "}
          <select
            aria-label="Overview window"
            value={anchor}
            onChange={(e) => {
              setResult({ error: "" });
              setAnchor(e.target.value);
            }}
          >
            <option value="now">Last 24 hours (current time)</option>
            <option value="latest">
              24 hours ending at latest stored activity
            </option>
          </select>
        </label>
          {runtime && (
            <Badge tone={runtime.collector === "fixture" ? "yellow" : "teal"}>
              Data source: {runtime.collectorLabel || collectorLabel(runtime.collector, runtime.pcapStreaming)}
            </Badge>
          )}
        <button onClick={onSettings}>Collection settings</button>
      </div>
      {result.error && (
        <div className="notice error" role="alert">
          Overview could not load: {result.error}
        </div>
      )}
      {runtime?.collector === "pcap" && runtime.pcapStreaming && (
        <div className="capture-summary">
          <Badge tone="blue">Desktop capture</Badge>
          <span>Traffic visible to this computer. Other devices’ internet traffic may not be visible.</span>
        </div>
      )}
      {inactiveSource && <div className="notice error" role="status">No flow records received. Stop this service and run <code>.\start.cmd</code> for desktop capture.</div>}
      <div className="stats-grid">
        {metrics.map(([label, value, caption, color]) => (
          <Panel key={label}>
            <div className="stat-label">
              {label}
              <span className={`dot ${color}`} />
            </div>
            <strong className="stat-value"><AnimatedMetric value={value} /></strong>
            <p>{caption}</p>
          </Panel>
        ))}
      </div>
      <Panel title="Traffic analysis coverage" className="traffic-coverage">
        <p>Sentinel finds addresses through captured packets or network discovery, so some known addresses may have no saved capture history.</p>
        <dl className="traffic-coverage-counts">
          <div><dt>Capture history available</dt><dd>{withTraffic}</dd><small>Saved traffic can be used for charts and baseline learning.</small></div>
          <div><dt>No capture history</dt><dd>{withoutTraffic.length}</dd><small>Known to Sentinel, but no traffic observations are saved for analysis.</small></div>
        </dl>
        {!!withoutTraffic.length && <details>
          <summary>View {withoutTraffic.length} addresses with no capture history</summary>
          <p>A device can reply to a discovery request without that reply appearing in capture history. This does not mean the device is silent, offline or unidentified.</p>
          <ul className="traffic-coverage-addresses">{withoutTraffic.map(d => <li key={d.deviceId}><button className="text-button" onClick={() => onDevice(d.deviceId)}>{d.name && d.name !== d.deviceId ? `${d.name} · ${d.deviceId}` : d.deviceId}</button><span>No capture history</span></li>)}</ul>
        </details>}
      </Panel>
      {runtime?.networkCollectionAvailable && <DiscoveryPanel devices={devices} />}
      <Suspense fallback={<SkeletonLoader shape="row" label="Loading report export…" />}><AuditExport start={report?.start} end={report?.end} /></Suspense>
      {portalSession()?.role === "owner" && <button onClick={onSettings}>Email an audit report (Settings)</button>}
      <LearningPanel devices={devices} onDevice={onDevice} />
      <div className="dashboard-grid">
        <section>
          <div className="section-heading">
            <h2>Recent Significant Changes</h2>
            <button className="text-button" onClick={onAlerts}>
              View all →
            </button>
          </div>
          <div className="stack">
            {recent.slice(0, 5).map((c) => (
              <button
                className="change-preview panel"
                key={c.id}
                onClick={() => onDevice(c.deviceId)}
              >
                <div className="row">
                  <strong>
                    {devices.find((d) => d.deviceId === c.deviceId)?.name ||
                      c.deviceId}
                  </strong>
                    <Badge tone={riskTone(c.risk)}>
                    {c.risk}
                  </Badge>
                  <small className="push">{date(c.createdAt)}</small>
                </div>
                <p>{c.summary}</p>
                <p>Status: {c.status}</p>
              </button>
            ))}
            {!recent.length && (
              <Empty>
                {apiError
                  ? "Findings unavailable. The backend could not be reached."
                  : search
                    ? "No findings match your search."
                    : inactiveSource ? "Analysis is waiting for incoming traffic." : "No findings have been detected yet."}
              </Empty>
            )}
          </div>
        </section>
        <div className="stack">
          <Panel title="Network Activity (24h)">
            {report && !noActivity ? (
              <>
                <Chart
                  data={report.activity.map((b) => ({
                    time: new Date(b.start).toISOString().slice(11, 16),
                    actual: b.bytes,
                  }))}
                  labels={[
                    date(report.start),
                    "Hourly byte totals",
                    date(report.end),
                  ]}
                />
                <p>
                  {bytes(report.totalBytes)} · {report.totalConnections}{" "}
                  collector-reported connections
                </p>
                <small>
                  Window: [start, end). No baseline curve is shown because
                  device baselines use different measurement windows.
                </small>
              </>
            ) : (
              <Empty>
                {result.error
                  ? "Activity unavailable."
                  : noActivity
                    ? emptyReason
                    : "Loading recorded activity…"}
              </Empty>
            )}
          </Panel>
          <Panel title="Address Status">
            {apiError ? (
              <Empty>Device status unavailable. The backend could not be reached.</Empty>
            ) : !devices.length ? (
              <Empty>No devices have been recorded yet.</Empty>
            ) : (
              <>
                <div className="donut-wrap">
                  <div><strong className="mono">{devices.length}</strong><small>TOTAL</small></div>
                  <DeviceStatusWheel online={online} anomalous={flagged} offline={offline} unit="address identities" />
                </div>
                <div className="legend-row">
                  <span className="dot green" />
                  Online
                  <strong className="push">{online}</strong>
                </div>
                <div className="legend-row">
                  <span className="dot orange" />
                  Anomalous<strong className="push">{flagged}</strong>
                </div>
                <div className="legend-row"><span className="dot muted" />Not recent / unverified<strong className="push">{offline}</strong></div>
                <small>
                  Anomalous means an open detected/reviewing finding. Other devices
                  use recent source packets or discovery replies (six minutes). Silence does not prove a device is offline. Each address identity appears in one segment.
                </small>
              </>
            )}
          </Panel>
          <Panel title="Service status">
            <Badge tone={health?.ready ? "green" : "orange"}>
              {health?.ready ? "ONLINE" : "UNAVAILABLE"}
            </Badge>
            <p>{health?.message || "Readiness has not loaded."}</p>
            <small>
              {health
                ? `${health.service} · ${health.environment} · checked ${date(health.checked)}`
                : "Waiting for the Go service; reconnecting automatically."}
            </small>
          </Panel>
        </div>
      </div>
      <p className="footnote">
        Baseline coverage counts saved device profiles. Traffic reflects the selected
        collection source; it does not establish visibility of every device on the network.
      </p>
    </>
  );
}

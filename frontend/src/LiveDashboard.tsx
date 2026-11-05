import AuditExport from "./AuditExport";
import { useViewState } from "./viewState";
import { useEffect, useState } from "react";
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
import { collectorLabel,bytes, date } from "./format";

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
    getOverview(controller.signal, start, end)
      .then((report) => {
        if (!controller.signal.aborted) setResult({ report, error: "" });
      })
      .catch((e) => {
        if (!controller.signal.aborted)
          setResult({
            error: e instanceof Error ? e.message : "Overview unavailable",
          });
      });
    return () => controller.abort();
  }, [refresh, start, end]);
  const report = result.report;
  const inactiveSource = runtime?.collector === "netflow" && report?.knownDevices === 0;
  const awaitingTraffic = inactiveSource && report?.knownDevices === 0;
  const metrics = [
    [
      "Observed / Known Addresses",
      report && !awaitingTraffic ? `${report.observedDevices} / ${report.knownDevices}` : "—",
      awaitingTraffic ? "Waiting for a working traffic source" : "Address identities with activity in this window / all stored traffic identities",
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
      "Address Baseline Coverage",
      report && !awaitingTraffic ? `${report.devicesWithBaseline} / ${report.knownDevices}` : "—",
      "Stored traffic identities with a saved baseline",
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
  );
  const noActivity =
    report !== undefined &&
    report.totalBytes === 0 &&
    report.totalConnections === 0;

  let emptyReason: string;
  if (inactiveSource) {
    emptyReason = "No flow data is arriving. Restart with start.cmd for desktop capture.";
  } else if (runtime?.collector === "none") {
    emptyReason =
      "No data source is configured. Start Sentinel with a fixture, PCAP file, or flow log.";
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
              Data source: {collectorLabel(runtime.collector, runtime.pcapStreaming)}
            </Badge>
          )}
        <button onClick={onSettings}>Service details</button>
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
      <p><strong>{inventoryRows(devices, true).length} probable device groups</strong> in inventory from {inventoryRows(devices, false).length} non-unspecified address identities. The Devices page groups matching IPv4/IPv6 addresses; dashboard traffic and baseline totals count stored address identities.</p>
      {runtime?.collector === "pcap" && runtime.pcapStreaming && <DiscoveryPanel />}
      <AuditExport start={report?.start} end={report?.end} />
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
                  <Badge
                    tone={
                      c.risk === "medium"
                        ? "yellow"
                        : c.risk === "low"
                          ? "blue"
                          : "orange"
                    }
                  >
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
                : "Start the Go service and refresh."}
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

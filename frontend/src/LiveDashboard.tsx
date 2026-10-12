import { useEffect, useState } from "react";
import type {
  ApiChange,
  ApiDevice,
  ApiOverview,
  EvaluationReport,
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
  evaluation,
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
  evaluation?: EvaluationReport;
  refresh: number;
  search: string;
  onDevice: (id: string) => void;
  onAlerts: () => void;
  onSettings: () => void;
}) {
  const [anchor, setAnchor] = useState("now");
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
  const latency = evaluation?.scenarios.length
    ? evaluation.scenarios.reduce((sum, s) => sum + s.detectionLatencyNs, 0) /
      evaluation.scenarios.length
    : undefined;
  const metrics = [
    [
      "Observed / Known Devices",
      report ? `${report.observedDevices} / ${report.knownDevices}` : "—",
      "Recorded activity in the selected 24 hours",
      "green",
    ],
    [
      "Changes in Window",
      report ? String(report.changesInWindow) : "—",
      report
        ? `${report.openChanges} open findings across all dates`
        : "Waiting for API",
      "yellow",
    ],
    [
      "Baseline Coverage",
      report ? `${report.devicesWithBaseline} / ${report.knownDevices}` : "—",
      "Known devices with a saved baseline",
      "green",
    ],
    [
      "Fixture Execution Time",
      latency === undefined ? "—" : `${Math.round(latency)} ns`,
      "Mean detector execution · controlled fixtures",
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
  if (runtime?.collector === "none") {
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
              Data source: {collectorLabel(runtime.collector)}
            </Badge>
          )}
        <button onClick={onSettings}>Service details</button>
      </div>
      {result.error && (
        <div className="notice error" role="alert">
          Overview could not load: {result.error}
        </div>
      )}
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
                    : "No findings have been detected yet."}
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
          <Panel title="Device Status">
            {apiError ? (
              <Empty>Device status unavailable. The backend could not be reached.</Empty>
            ) : !devices.length ? (
              <Empty>No devices have been recorded yet.</Empty>
            ) : (
              <>
                <div className="donut-wrap">
                  <div><strong className="mono">{devices.length}</strong><small>TOTAL</small></div>
                  <DeviceStatusWheel online={online} anomalous={flagged} offline={offline} />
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
                <div className="legend-row"><span className="dot muted" />Offline / unknown<strong className="push">{offline}</strong></div>
                <small>
                  Anomalous means an open detected/reviewing finding. Other devices
                  use the backend status, which is currently a placeholder—not a
                  reachability test. Each device appears in one segment.
                </small>
              </>
            )}
          </Panel>
          <Panel title="Service Readiness">
            <Badge tone={health?.ready ? "green" : "orange"}>
              {health?.ready ? "READY" : "UNAVAILABLE"}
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
        Baseline coverage measures saved snapshots, not confidence. Fixture
        execution time is not live event-to-alert latency; zero can mean below
        timer resolution.
      </p>
    </>
  );
}

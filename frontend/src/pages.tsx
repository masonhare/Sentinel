import { useViewState } from "./viewState";
import { inventoryRows } from "./deviceInventory";
import { RememberDetails } from "./RememberDetails";
import DeviceIdentity from "./DeviceIdentity";
import { useEffect, useState } from "react";
import { ReferenceAnalysis, ReferenceMap } from "./ReferenceViews";
import type {
  ApiBaseline,
  ApiChange,
  ApiDevice,
  ApiObservation,
} from "./api/types";
import {
  getBaseline,
  getChange,
  getChanges,
  getObservations,
} from "./api/client";
import ObservationExplorer from "./ObservationExplorer";
import ExplanationCard from "./ExplanationCard";
import { previewBaseline, previewObservations } from "./data/designPreview";
import type { DisplayDevice } from "./data/designPreview";
import { AnimatedMetric, Badge, Chart, DeviceStatusWheel, Empty, Icon, Panel, ReviewDialog } from "./ui";
import { bytes, date, relativeTime, ipAddress } from "./format";

const isOpen = (c: ApiChange) =>
  c.status === "detected" || c.status === "reviewing";
const tone = (risk: ApiChange["risk"]) =>
  risk === "medium" ? "yellow" : risk === "low" ? "blue" : "orange";
const sampleActivity = [22, 26, 20, 32, 86, 94, 43, 39, 31, 68, 58, 47].map(
  (actual, i) => ({
    time: `${i * 2}:00`,
    actual: actual * 1e6,
    baseline: (25 + (i % 3) * 3) * 1e6,
  }),
);
const sampleHistory = [10, 12, 11, 58, 55, 14, 16].map((actual, i) => ({
  time: ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"][i],
  actual: actual * 1e7,
  baseline: 12e7,
}));
function summary(c: ApiChange) {
  return c.id.startsWith("volume-spike")
    ? "Traffic Volume Spike"
    : c.id.startsWith("new-device")
      ? "New Device Discovered"
      : c.id.startsWith("unusual-timing")
        ? "Unusual Activity Timing"
        : c.id.startsWith("new-destination")
          ? "New Communication Pattern"
          : c.summary;
}

export function Dashboard({
  devices,
  changes,
  preview,
  search,
  onAlerts,
  onDevice,
}: {
  devices: ApiDevice[];
  changes: ApiChange[];
  preview: boolean;
  search: string;
  onAlerts: () => void;
  onDevice: (id: string) => void;
}) {
  const recent = changes.filter((c) =>
    `${c.summary} ${c.deviceId}`.toLowerCase().includes(search.toLowerCase()),
  );
  const stats = preview
    ? [
        ["Active Devices", "28 / 32", "3 new detected this week", "green"],
        ["Changes Detected Today", "5", "2 flagged as suspicious", "yellow"],
        ["Baseline Health", "94.2%", "Normal behavioral bounds", "green"],
        ["Avg Detection Latency", "140 ms", "Live stream analysis", "blue"],
      ]
    : [
        [
          "Known Devices",
          `${devices.length}`,
          "From stored observations",
          "green",
        ],
        [
          "Open Changes",
          `${changes.filter(isOpen).length}`,
          "Detected or under review",
          "yellow",
        ],
        [
          "Recorded Traffic",
          bytes(devices.reduce((n, d) => n + d.totalBytes, 0)),
          "Across stored observations",
          "green",
        ],
        [
          "Connections",
          `${devices.reduce((n, d) => n + d.totalConnections, 0)}`,
          "Collector-reported totals",
          "blue",
        ],
      ];
  const anomalous = devices.filter((d) =>
    changes.some((c) => c.deviceId === d.deviceId && isOpen(c)),
  ).length;
  const offline = preview
    ? 3
    : devices.filter((d) => d.status === "offline").length;
  const normal = preview
    ? 24
    : Math.max(0, devices.length - anomalous - offline);
  const total = preview ? 32 : devices.length;
  return (
    <>
      <div className="stats-grid">
        {stats.map(([label, value, caption, color]) => (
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
            {recent.slice(0, 5).map((c, i) => (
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
                  <Badge tone={tone(c.risk)}>
                    {c.risk === "medium" || c.risk === "high"
                      ? "WARNING"
                      : c.risk.toUpperCase()}
                  </Badge>
                  <small className="push">
                    {preview
                      ? ["14 mins ago", "1h ago", "3h ago"][i]
                      : date(c.createdAt)}
                  </small>
                </div>
                <p className="change-title">
                  {preview && i === 0
                    ? "New Communication Pattern"
                    : summary(c)}
                </p>
                <p>
                  {preview
                    ? [
                        "Initiated connection to external server in Russia (IP: 95.213.14.88) over port 443.",
                        "Transmitted 420MB in 5 mins. Normal baseline average is less than 50KB/hr.",
                        "Rogue Access Point active on LAN segment 2. Probable man-in-the-middle target.",
                      ][i]
                    : c.summary}
                </p>
              </button>
            ))}
            {!recent.length && <Empty>No changes match your search.</Empty>}
          </div>
        </section>
        <div className="stack">
          <Panel title="Network Activity (24h)">
            <div className="chart-legend">
              <span className="orange">━ Actual</span>
              <span>┄ Baseline</span>
            </div>
            {preview ? (
              <Chart data={sampleActivity} />
            ) : (
              <Empty>
                A network-wide traffic history endpoint is not available. Open a
                device to query its recorded traffic.
              </Empty>
            )}
          </Panel>
          <Panel title="Device Status">
            <div className="donut-wrap">
              <div>
                <strong className="mono">{total}</strong>
                <small>TOTAL</small>
              </div>
              <DeviceStatusWheel online={normal} anomalous={preview ? 5 : anomalous} offline={offline} />
            </div>
            {[
              ["Online", normal, "green"],
              ["Anomalous", preview ? 5 : anomalous, "orange"],
              ["Offline", offline, "muted"],
            ].map(([label, count, color]) => (
              <div className="legend-row" key={label}>
                <span className={`dot ${color}`} />
                {label}
                <strong className="push">{count}</strong>
              </div>
            ))}
            {!preview && (
              <small>
                Backend status is currently a placeholder; this is not a
                reachability check.
              </small>
            )}
          </Panel>
        </div>
      </div>
    </>
  );
}

export function Devices({
  devices,
  preview,
  search,
  onDevice,
}: {
  devices: DisplayDevice[];
  preview: boolean;
  search: string;
  onDevice: (id: string) => void;
}) {
  const [filter, setFilter] = useViewState(`devices.${preview}.filter`, "All Devices");
  const [sort, setSort] = useViewState(`devices.${preview}.sort`, false);
  const [showFilters, setShowFilters] = useViewState(`devices.${preview}.showFilters`, false);
  const [status, setStatus] = useViewState(`devices.${preview}.status`, "all");
  const [groupAddresses, setGroupAddresses] = useViewState(`devices.${preview}.groupAddresses`, true);
  const inventory = preview ? devices : inventoryRows(devices, groupAddresses);
  const filtered = inventory.filter(
    (d) =>
      `${d.name} ${d.ipAddress} ${d.deviceId} ${d.relatedAddresses?.join(" ") || ""} ${d.identification?.model || ""}`
        .toLowerCase()
        .includes(search.toLowerCase()) &&
      (filter === "All Devices" ||
        (filter === "Laptops" && (d.identification?.group === "Laptops" || d.type === "Laptop")) ||
        (filter === "IoT" && (d.identification?.group === "IoT" || d.type === "IoT")) ||
        (filter === "Anomalous" &&
          (preview ? (d.score ?? 100) < 85 : d.openChangeCount > 0))) &&
      (status === "all" || d.status === status),
  );
  if (sort)
    filtered.sort((a, b) =>
      preview
        ? (a.score ?? 100) - (b.score ?? 100)
        : b.openChangeCount - a.openChangeCount,
    );
  return (
    <>
      <div className="toolbar">
        <div className="tabs">
          {["All Devices", "Laptops", "IoT", "Anomalous"].map((name) => (
            <button
              className={filter === name ? "selected" : ""}
              onClick={() => setFilter(name)}
              key={name}
            >
              {name} (
              {name === "All Devices"
                ? inventory.length
                : inventory.filter((d) =>
                    name === "Laptops"
                      ? d.identification?.group === "Laptops" || d.type === "Laptop"
                      : name === "IoT"
                        ? d.identification?.group === "IoT" || d.type === "IoT"
                        : preview
                          ? (d.score ?? 100) < 85
                          : d.openChangeCount > 0,
                  ).length}
              )
            </button>
          ))}
        </div>
        <div className="row">
          <button
            onClick={() => setShowFilters(!showFilters)}
            aria-expanded={showFilters}
          >
            <Icon name="filter" size={15} /> Filters
          </button>
          <button onClick={() => setSort(!sort)} aria-pressed={sort}>
            ↕ {preview ? "Sort by Score" : "Sort by Open Changes"}{" "}
            {sort && "↑"}
          </button>
        </div>
      </div>
      {!preview && <p><label><input type="checkbox" checked={groupAddresses} onChange={e => setGroupAddresses(e.target.checked)} /> Group IPv4/IPv6 addresses with matching endpoint MAC evidence</label><br /><small>Groups are probable devices, not verified physical-device counts. Shared bridge/proxy MACs and conflicting IPv4 identities remain separate. Address histories are preserved; 0.0.0.0 and :: are not device identities.</small></p>}
      {showFilters && (
        <div className="filterbar">
          <label>
            Status{" "}
            <select value={status} onChange={(e) => setStatus(e.target.value)}>
              <option value="all">All statuses</option>
              <option value="online">Online</option>
              <option value="offline">Offline</option>
            </select>
          </label>
          <button
            onClick={() => {
              setFilter("All Devices");
              setStatus("all");
              setSort(false);
            }}
          >
            Reset filters
          </button>
        </div>
      )}
      <div className="table-wrap panel">
        <table>
          <thead>
            <tr>
              {[
                "Device Name",
                "IP Address",
                "MAC Address",
                "Type",
                "Status",
                "Last Seen",
                preview ? "Behavioral Score" : "Open Changes",
              ].map((h) => (
                <th key={h}>{h}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {filtered.map((d, i) => (
              <tr
                key={d.deviceId}
                className={preview && i === 0 ? "highlight" : ""}
              >
                <td>
                  <button
                    className="device-link"
                    onClick={() => onDevice(d.deviceId)}
                  >
                    {d.name}
                  </button>
                  {!preview && <><br /><small>Name source: {d.nameSource || "IP address fallback"}</small></>}
                </td>
                <td className="mono">
                  {d.ipAddress || d.deviceId}
                  {!!d.relatedAddresses?.length && <RememberDetails stateKey={`device.addresses.${d.deviceId}`}><summary>{groupAddresses ? "Related addresses" : "Possible matching addresses"}</summary>{d.relatedAddresses.map(address => <div key={address}><button className="text-button" onClick={() => onDevice(address)}>{address}</button></div>)}</RememberDetails>}
                </td>
                <td className="mono faint">{d.macAddresses?.length ? d.macAddresses.filter(mac => !d.sharedMacAddresses?.includes(mac)).join(", ") || "Endpoint not established" : d.mac || "Not observed"}{!!d.sharedMacAddresses?.length && <><br /><small>Shared bridge/proxy evidence: {d.sharedMacAddresses.join(", ")}</small></>}</td>
                <td><strong>{d.identification?.category || (d.type === "Device" ? "Unknown device" : d.type)}</strong>{d.identification?.model && <><br /><span>{d.identification.model}</span></>}{d.identification && <><br /><small>{d.identification.confidence}</small></>}{d.vendor && <><br /><small>Interface: {d.vendor}</small></>}</td>
                <td>
                  <span
                    className={`dot ${d.status === "online" ? "green" : "muted"}`}
                  />{" "}
                  {d.status}
                </td>
                <td>{preview ? relativeTime(d.lastSeen) : date(d.lastSeen)}</td>
                <td>
                  {preview ? (
                    <div className="score">
                      <span>
                        <i
                          style={{
                            width: `${d.score}%`,
                            background:
                              (d.score ?? 0) > 90
                                ? "var(--green)"
                                : (d.score ?? 0) > 40
                                  ? "var(--yellow)"
                                  : "var(--orange)",
                          }}
                        />
                      </span>
                      <b>{d.score}%</b>
                    </div>
                  ) : (
                    d.openChangeCount
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {!filtered.length && <Empty>No devices match these filters.</Empty>}
      </div>
      {!preview && (
        <p className="footnote">
          Names and MACs use observed or locally discovered evidence; names fall
          back to IP addresses when unavailable. Manufacturer and service profiles
          are identification hints. Online status is not a reachability test.
        </p>
      )}
    </>
  );
}

function useDeviceData(device: ApiDevice | undefined, preview: boolean) {
  const [data, setData] = useState<{
    baseline?: ApiBaseline;
    observations: ApiObservation[];
    error: string;
    baselineError: string;
    loading: boolean;
  }>({
    observations: preview
      ? previewObservations.filter((o) => o.deviceId === device?.deviceId)
      : [],
    baseline:
      preview && device?.deviceId === "laptop-a" ? previewBaseline : undefined,
    error: "",
    baselineError: "",
    loading: !preview,
  });
  useEffect(() => {
    if (preview || !device) return;
    const controller = new AbortController();
    // Use the latest recorded timestamp so historical fixtures remain inspectable.
    const end = new Date(new Date(device.lastSeen).getTime() + 1);
    const start = new Date(end.getTime() - 7 * 86400000);
    Promise.allSettled([
      getBaseline(device.deviceId, controller.signal),
      getObservations(
        device.deviceId,
        start.toISOString(),
        end.toISOString(),
        controller.signal,
      ),
    ]).then(([b, o]) => {
      if (controller.signal.aborted) return;
      setData({
        baseline: b.status === "fulfilled" ? b.value : undefined,
        observations: o.status === "fulfilled" ? o.value : [],
        baselineError: b.status === "rejected" ? String(b.reason.message) : "",
        error: o.status === "rejected" ? String(o.reason.message) : "",
        loading: false,
      });
    });
    return () => controller.abort();
  }, [device, preview]);
  return data;
}

function ObservationTable({
  observations,
  baseline,
}: {
  observations: ApiObservation[];
  baseline?: ApiBaseline;
}) {
  const grouped = new Map<string, number>();
  observations.forEach((o) =>
    grouped.set(o.destination, (grouped.get(o.destination) || 0) + o.bytes),
  );
  const total = observations.reduce((n, o) => n + o.bytes, 0);
  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr>
            <th>Destination</th>
            <th>Proportion</th>
            <th>Classification</th>
          </tr>
        </thead>
        <tbody>
          {[...grouped]
            .sort((a, b) => b[1] - a[1])
            .map(([destination, volume]) => (
              <tr key={destination}>
                <td className="mono">{destination}</td>
                <td>{total ? Math.round((volume / total) * 100) : 0}%</td>
                <td>
                  <Badge
                    tone={
                      !baseline
                        ? "muted"
                        : baseline.normalDestinations.includes(destination)
                          ? "green"
                          : "orange"
                    }
                  >
                    {!baseline
                      ? "NO BASELINE"
                      : baseline.normalDestinations.includes(destination)
                        ? "KNOWN PEER"
                        : "NEW DESTINATION"}
                  </Badge>
                </td>
              </tr>
            ))}
        </tbody>
      </table>
      {!observations.length && <Empty>No observations in this window.</Empty>}
    </div>
  );
}

export function DeviceDetail({
  device,
  changes,
  preview,
  onBack,
}: {
  device?: ApiDevice;
  changes: ApiChange[];
  preview: boolean;
  onBack: () => void;
}) {
  const { baseline, observations, error, baselineError, loading } =
    useDeviceData(device, preview);
  if (!device)
    return <Empty>No device is available. Load devices first.</Empty>;
  const findings = changes.filter((c) => c.deviceId === device.deviceId);
  const history = observations.map((o) => ({
    time: date(o.observedAt),
    actual: o.bytes,
  }));
  return (
    <>
      <button className="text-button" onClick={onBack}>
        ← Back to devices
      </button>
      <div className="device-heading">
        <div className="device-symbol">
          <Icon name="devices" size={27} />
        </div>
        <div>
          <h2>
            {device.name}{" "}
            <Badge tone={findings.length ? "yellow" : "green"}>
              {findings.length ? "OBSERVED DEVIATION" : "NO OPEN DEVIATIONS"}
            </Badge>
          </h2>
          <p className="mono">
            IP: {ipAddress(device.ipAddress)} MAC:{" "}
            {device.macAddresses?.length ? device.macAddresses.join(", ") : (device as DisplayDevice).mac || "Not observed"}
          </p>
          {device.nameSource && <small>Name source: {device.nameSource}. Network names and MACs are observed evidence.</small>}
        </div>
        <span className="push">
          <span
            className={`dot ${device.status === "online" ? "green" : "muted"}`}
          />{" "}
          {device.status.toUpperCase()}
        </span>
      </div>
      {!preview && <DeviceIdentity device={device} />}
      {loading && (
        <div role="status" className="notice">
          Loading baseline and seven days of recorded observations…
        </div>
      )}
      {error && (
        <div className="notice error" role="alert">
          Observation query failed: {error}
        </div>
      )}
      <div className="detail-grid">
        <div className="stack">
          <Panel title="Behavioral Profile Comparison">
            <div className="comparison">
              <div>
                <h3>NORMAL BASELINE</h3>
                {baseline ? (
                  <ul>
                    <li>
                      Active hours (UTC):{" "}
                      {baseline.normalActivity
                        .map((w) => `${w.start} – ${w.end}`)
                        .join(", ")}
                    </li>
                    <li>
                      Normal destinations:{" "}
                      {baseline.normalDestinations.join(", ")}
                    </li>
                    <li>
                      Volume range: {bytes(baseline.normalVolume.min)} –{" "}
                      {bytes(baseline.normalVolume.max)}
                    </li>
                    <li>Measurement window: {baseline.measurementWindow}</li>
                    <li>
                      Normal connections: {baseline.normalConnections.min} –{" "}
                      {baseline.normalConnections.max}
                    </li>
                    <li>Learned from (UTC): {baseline.learnedFrom}</li>
                    <li>
                      Learned until (excluded, UTC): {baseline.learnedUntil}
                    </li>
                    <li>Built at (UTC): {baseline.builtAt}</li>
                  </ul>
                ) : (
                  <Empty>
                    {baselineError || "No baseline saved for this device."}
                  </Empty>
                )}
              </div>
              <div>
                <h3 className="yellow">OBSERVED DEVIATIONS</h3>
                <ul>
                  {findings.map((c) => (
                    <li key={c.id}>{c.summary}</li>
                  ))}
                </ul>
                {!findings.length && <p>No recorded findings.</p>}
              </div>
            </div>
          </Panel>
          <Panel title="Top Communication Partners">
            <ObservationTable observations={observations} baseline={baseline} />
          </Panel>
        </div>
        <div className="stack">
          <Panel title="7-Day Traffic History">
            {preview && device.deviceId === "laptop-a" ? (
              <Chart
                data={sampleHistory}
                labels={["Mon", "Thu (Deviated)", "Sun"]}
              />
            ) : history.length ? (
              <Chart
                data={history}
                labels={[
                  history[0].time,
                  "Recorded observations",
                  history[history.length - 1].time,
                ]}
              />
            ) : (
              <Empty>No traffic recorded in this window.</Empty>
            )}
            <small>
              {preview
                ? "Sample history"
                : "Individual observation volumes, not daily totals. Window ends at the device’s last recorded observation."}
            </small>
          </Panel>
          <Panel title="Timeline of Anomalies">
            <div className="timeline-list">
              {findings.map((c) => (
                <div key={c.id}>
                  <span className={`dot ${tone(c.risk)}`} />
                  <div>
                    <small className="mono">{date(c.createdAt)}</small>
                    <strong>{summary(c)}</strong>
                    <p>{c.summary}</p>
                  </div>
                </div>
              ))}
            </div>
            {!findings.length && <Empty>No anomalies recorded.</Empty>}
          </Panel>
        </div>
      </div>
      {!preview && (
        <ObservationExplorer key={device.deviceId} device={device} />
      )}
    </>
  );
}

export function Alerts({
  findingStorage,
  devices,
  changes,
  search,
  review,
  onDevice,
  preview,
}: {
  findingStorage?: string;
  devices: ApiDevice[];
  changes: ApiChange[];
  search: string;
  review: (id: string, status: ApiChange["status"]) => Promise<void>;
  onDevice: (id: string) => void;
  preview: boolean;
}) {
  const [risk, setRisk] = useViewState(`alerts.${preview}.risk`, "all");
  const [status, setStatus] = useViewState(`alerts.${preview}.status`, "all");
  const [selected, setSelected] = useViewState<ApiChange | null>(`alerts.${preview}.selected`, null);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [deviceFilter, setDeviceFilter] = useViewState(`alerts.${preview}.device`, "");
  const [queried, setQueried] = useState<ApiChange[]>();
  const [queryError, setQueryError] = useState("");
  useEffect(() => {
    if (preview) return;
    const controller = new AbortController();
    getChanges(controller.signal, {
      deviceId: deviceFilter,
      risk: risk === "all" ? "" : risk,
      status: status === "all" ? "" : status,
    })
      .then((value) => {
        if (!controller.signal.aborted) {
          setQueried(value);
          setQueryError("");
        }
      })
      .catch((e) => {
        if (!controller.signal.aborted) {
          setQueried([]);
          setQueryError(
            e instanceof Error ? e.message : "Finding query failed",
          );
        }
      });
    return () => controller.abort();
  }, [preview, risk, status, deviceFilter, changes]);
  const filtered = (preview ? changes : queried || []).filter(
    (c) =>
      (risk === "all" || c.risk === risk) &&
      (status === "all" || c.status === status) &&
      (!deviceFilter || c.deviceId === deviceFilter) &&
      `${c.deviceId} ${c.summary}`.toLowerCase().includes(search.toLowerCase()),
  );
  async function inspect(c: ApiChange) {
    setError("");
    if (preview) {
      setSelected(c);
      return;
    }
    try {
      setSelected(await getChange(c.id));
    } catch (e) {
      setError(e instanceof Error ? e.message : "Cannot load finding");
    }
  }
  async function save(next: ApiChange["status"]) {
    if (!selected) return;
    setSaving(true);
    setError("");
    try {
      await review(selected.id, next);
      setSelected(
        preview ? { ...selected, status: next } : await getChange(selected.id),
      );
    } catch (e) {
      setError(e instanceof Error ? e.message : "Cannot save review");
    } finally {
      setSaving(false);
    }
  }
  return (
    <>
      <div className="severity-grid">
        {[
          ["critical", "Critical", "Rogue devices & active breaches"],
          ["medium", "Warning", "Traffic spikes & baseline deviations"],
          ["low", "Informational", "New trusted hosts & status updates"],
        ].map(([value, label, text]) => (
          <button
            key={value}
            className={`panel severity-card ${risk === value ? "chosen" : ""}`}
            onClick={() => setRisk(risk === value ? "all" : value)}
          >
            <span
              className={`dot ${value === "critical" ? "orange" : value === "medium" ? "yellow" : "blue"}`}
            />
            <div>
              <strong className="mono">
                {changes.filter((c) => c.risk === value).length} {label}
              </strong>
              <p>{text}</p>
            </div>
          </button>
        ))}
      </div>
      <div className="toolbar">
        <div className="row">
          <label>
            Device ID
            <input
              aria-label="Finding device ID"
              placeholder="All devices"
              value={deviceFilter}
              onChange={(e) => setDeviceFilter(e.target.value)}
            />
          </label>
          <label>
            Risk{" "}
            <select value={risk} onChange={(e) => setRisk(e.target.value)}>
              <option value="all">All risks</option>
              {["low", "medium", "high", "critical"].map((s) => (
                <option key={s}>{s}</option>
              ))}
            </select>
          </label>
          <label>
            Status{" "}
            <select value={status} onChange={(e) => setStatus(e.target.value)}>
              <option value="all">All statuses</option>
              {["detected", "reviewing", "explained", "dismissed"].map((s) => (
                <option key={s}>{s}</option>
              ))}
            </select>
          </label>
        </div>
        <span>{filtered.length} findings</span>
      </div>
      {error && (
        <div role="alert" className="notice error">
          {error}
        </div>
      )}
      {queryError && (
        <div role="alert" className="notice error">
          Finding query failed: {queryError}
        </div>
      )}
      <div className="stack">
        {filtered.map((c, i) => (
          <Panel key={c.id} className="alert-card">
            <div className="row">
              <span className={`alert-icon ${tone(c.risk)}`}>
                <Icon name="alerts" />
              </span>
              <button
                className="device-link"
                onClick={() => onDevice(c.deviceId)}
              >
                {devices.find((d) => d.deviceId === c.deviceId)?.name ||
                  c.deviceId}
              </button>
              <Badge>
                {devices.find((d) => d.deviceId === c.deviceId)?.type ||
                  "Device"}
              </Badge>
              <Badge tone={tone(c.risk)}>{c.status}</Badge>
              <small className="push">
                {preview
                  ? i === 0
                    ? "14 minutes ago"
                    : "1 hour ago"
                  : date(c.createdAt)}
              </small>
            </div>
            <h3 className={tone(c.risk)}>{c.summary}</h3>
            <p>
              {preview && i === 0
                ? "Device initiated an unscheduled FTP dump (2.1 GB total) to an unfamiliar host. This violates the typical quiet nighttime window of this workstation."
                : c.evidence.length
                  ? `${c.evidence.length} supporting observation(s). Inspect the evidence before deciding whether to investigate.`
                  : "A behavioral change was detected. Review available context."}
            </p>
            <RememberDetails stateKey={`alerts.${preview}.evidence.${c.id}`} open={i === 0}>
              <summary>Evidence Snippet</summary>
              <div className="evidence-grid">
                {c.evidence.map((o, n) => (
                  <div key={n} className="mono">
                    <span>Outbound: {bytes(o.bytes)}</span>
                    <span>Peer: {o.destination}</span>
                    <span>Protocol: {o.protocol}</span>
                    <span>Connections: {o.connections}</span>
                  </div>
                ))}
                {!c.evidence.length && <p>No attached traffic observations.</p>}
                <div>
                  <h4 className="orange">Recommended Action:</h4>
                  <p>
                    Review the destination and timing with the device owner
                    before taking action.
                  </p>
                </div>
              </div>
            </RememberDetails>
            <button className="review-button" onClick={() => inspect(c)}>
              Inspect & review →
            </button>
          </Panel>
        ))}
        {!filtered.length && <Empty>No findings match these filters.</Empty>}
      </div>
      {selected && (
        <ReviewDialog saving={saving} onClose={() => setSelected(null)}>
          <h2>{selected.summary}</h2>
          <p>
            {selected.deviceId} · {selected.risk} · {selected.status}
          </p>
          <p className="mono">
            ID: {selected.id}
            <br />
            Created (UTC): {selected.createdAt}
            <br />
            Updated (UTC): {selected.updatedAt}
          </p>
          <pre>{JSON.stringify(selected.evidence, null, 2)}</pre>
          <p>
            {preview
              ? "Preview reviews change sample data only."
              : findingStorage === "sqlite"
                ? "Reviews are saved in SQLite and survive service restarts when the same database is used."
                : findingStorage === "memory"
                  ? "Reviews are saved in the running service’s memory and reset when it restarts."
                  : "Storage configuration is unavailable; review persistence could not be confirmed."}
          </p>
          {error && (
            <p role="alert" className="orange">
              {error}
            </p>
          )}
          <div className="row">
            {(["reviewing", "explained", "dismissed"] as const).map((s) => (
              <button disabled={saving} key={s} onClick={() => save(s)}>
                {s}
              </button>
            ))}
          </div>
        </ReviewDialog>
      )}
    </>
  );
}

export function NetworkMap({
  devices,
  changes,
  device,
  preview,
  search,
  onSelect,
  onDevice,
}: {
  devices: ApiDevice[];
  changes: ApiChange[];
  device?: ApiDevice;
  preview: boolean;
  search: string;
  onSelect: (id: string) => void;
  onDevice: (id: string) => void;
}) {
  if (preview) return <ReferenceMap search={search} />;
  const peers = changes
    .filter((c) => c.deviceId === device?.deviceId)
    .flatMap((c) => c.evidence.map((o) => o.destination));
  return (
    <div className="map-grid">
      <section>
        <h2>S-O_LAN_01 {preview ? "Topology" : "Observed devices"}</h2>
        <Panel className="topology">
          <div className="map-root">
            <span className="node-icon blue">
              <Icon name="globe" size={26} />
            </span>
            <strong>{preview ? "Router/Gateway" : "Observation Store"}</strong>
            <small>
              {preview
                ? "192.168.1.1"
                : "Logical view · physical links not recorded"}
            </small>
          </div>
          <div className="node-grid">
            {devices
              .filter((d) =>
                `${d.name} ${d.deviceId}`
                  .toLowerCase()
                  .includes(search.toLowerCase()),
              )
              .map((d) => (
                <button
                  key={d.deviceId}
                  className={`node ${d.deviceId === device?.deviceId ? "chosen" : ""}`}
                  onClick={() => onSelect(d.deviceId)}
                >
                  <span
                    className={`node-icon ${changes.some((c) => c.deviceId === d.deviceId && isOpen(c)) ? "yellow" : "muted"}`}
                  >
                    <Icon name="devices" size={24} />
                  </span>
                  <strong>{d.name}</strong>
                  <span
                    className={`dot ${d.status === "online" ? "green" : "muted"}`}
                  />
                </button>
              ))}
          </div>
          <div className="map-probe">
            <span className="node-icon blue">
              <Icon name="eye" size={26} />
            </span>
            <strong>Sentinel {preview ? "Probe" : "Service"}</strong>
            <small>
              {preview ? "SPAN-Port v2" : "Metadata & behavioral analysis"}
            </small>
            <div className="row">
              <Icon name="database" /> → <Icon name="analysis" />
            </div>
          </div>
        </Panel>
      </section>
      <Panel key={device?.deviceId} title="Node Details" className="node-details">
        {device ? (
          <>
            <div className="row">
              <span className="node-icon yellow">
                <Icon name="devices" />
              </span>
              <div>
                <strong>{device.name}</strong>
                <p className="mono">IP: {ipAddress(device.ipAddress)}</p>
              </div>
            </div>
            <hr />
            <h3>OBSERVED DESTINATIONS</h3>
            <ul className="mono">
              {[...new Set(peers)].map((p) => (
                <li key={p}>{p}</li>
              ))}
            </ul>
            {!peers.length && (
              <p>No destinations in attached finding evidence.</p>
            )}
            <hr />
            <h3>BEHAVIORAL CONTEXT</h3>
            <p>
              Open findings:{" "}
              <strong className="yellow">
                {
                  changes.filter(
                    (c) => c.deviceId === device.deviceId && isOpen(c),
                  ).length
                }
              </strong>
            </p>
            <p>Recorded traffic: {bytes(device.totalBytes)}</p>
            <button onClick={() => onDevice(device.deviceId)}>
              Open device detail →
            </button>
            {!preview && (
              <small>
                This logical view is not a discovered physical topology.
              </small>
            )}
          </>
        ) : (
          <Empty>Select a device.</Empty>
        )}
      </Panel>
    </div>
  );
}

export function Analysis({
  device,
  devices,
  changes,
  preview,
  onSelect,
}: {
  device?: ApiDevice;
  devices: ApiDevice[];
  changes: ApiChange[];
  preview: boolean;
  onSelect: (id: string) => void;
}) {
  const { baseline, observations, error, baselineError, loading } =
    useDeviceData(device, preview);
  if (preview) return <ReferenceAnalysis />;
  const findings = changes.filter((c) => c.deviceId === device?.deviceId);
  const protocols = [...new Set(observations.map((o) => o.protocol))];
  const counts = new Map<string, number>();
  const latest = findings.length
    ? Math.max(...findings.map((c) => new Date(c.createdAt).getTime()))
    : device
      ? new Date(device.lastSeen).getTime()
      : 0;
  const lastDay = new Date(latest).toISOString().slice(0, 10);
  const finalMidnight = new Date(`${lastDay}T00:00:00Z`).getTime();
  if (device || findings.length)
    for (let i = 6; i >= 0; i--)
      counts.set(
        new Date(finalMidnight - i * 86400000).toISOString().slice(0, 10),
        0,
      );
  findings.forEach((c) => {
    const day = new Date(c.createdAt).toISOString().slice(0, 10);
    if (counts.has(day)) counts.set(day, (counts.get(day) || 0) + 1);
  });
  return (
    <>
      <div className="toolbar">
        <label>
          Device{" "}
          <select
            value={device?.deviceId || ""}
            onChange={(e) => onSelect(e.target.value)}
          >
            {devices.map((d) => (
              <option key={d.deviceId} value={d.deviceId}>
                {d.name}
              </option>
            ))}
          </select>
        </label>
        <Badge tone="blue">
          {preview ? "SAMPLE ANALYSIS" : "RECORDED EVIDENCE"}
        </Badge>
      </div>
      {loading && <p role="status">Loading analysis…</p>}
      {error && (
        <p role="alert" className="notice error">
          {error}
        </p>
      )}
      <div className="analysis-comparison">
        <Panel>
          <h3>NORMAL BASELINE PROFILE</h3>
          {baseline ? (
            <>
              <p>
                Active hour bounds:{" "}
                {baseline.normalActivity
                  .map((w) => `${w.start} – ${w.end} UTC`)
                  .join(", ")}
              </p>
              <p>
                Expected volume: {bytes(baseline.normalVolume.max)} /{" "}
                {baseline.measurementWindow}
              </p>
              <p>
                Known destinations: {baseline.normalDestinations.join(", ")}
              </p>
            </>
          ) : (
            <Empty>{baselineError || "No saved baseline."}</Empty>
          )}
        </Panel>
        <div className="delta orange">
          <Icon name="arrow" />
          <small>DELTA</small>
        </div>
        <Panel>
          <h3 className="orange">CURRENT OBSERVED PATTERN</h3>
          <p>
            Recorded findings: <strong>{findings.length}</strong>
          </p>
          <p>
            Recorded volume:{" "}
            <strong>
              {bytes(observations.reduce((n, o) => n + o.bytes, 0))}
            </strong>
          </p>
          <p>
            Protocol mix:{" "}
            <strong>{protocols.join(", ") || "No observations"}</strong>
          </p>
        </Panel>
      </div>
      <Panel title="Change Detection Timeline (7 Days)">
        <div className="day-timeline">
          {preview
            ? ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"].map(
                (day, i) => (
                  <div key={day}>
                    <p>{day}</p>
                    <span
                      className={`day-dot ${["muted", "blue", "muted", "orange", "blue", "muted", "yellow"][i]}`}
                    >
                      {[0, 1, 0, 3, 1, 0, 2][i] || ""}
                    </span>
                  </div>
                ),
              )
            : [...counts]
                .sort()
                .slice(-7)
                .map(([day, count]) => (
                  <div key={day}>
                    <p>{day}</p>
                    <span className="day-dot orange">{count}</span>
                  </div>
                ))}
          {!preview && !counts.size && (
            <Empty>No recorded changes for this device.</Empty>
          )}
        </div>
      </Panel>
      <div className="two-columns analysis-bottom">
        <Panel title="Detailed Protocol Evidence">
          {protocols.map((p) => (
            <p className="mono" key={p}>
              {p}: {observations.filter((o) => o.protocol === p).length}{" "}
              observations
            </p>
          ))}
          {!protocols.length && <Empty>No protocol evidence.</Empty>}
          <small>
            Protocol baseline percentages are not supplied by the current API.
          </small>
        </Panel>
        <ExplanationCard key={device?.deviceId || "none"} findings={findings} />
      </div>

    </>
  );
}

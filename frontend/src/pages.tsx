import { startLiveUpdates } from "./liveUpdates";
import { useActivitySummary } from "./useActivitySummary";
import { useViewState } from "./viewState";
import { inventoryRows, deviceGroup, deviceGroups, presenceLabel } from "./deviceInventory";
import { RememberDetails } from "./RememberDetails";
import DeviceIdentity from "./DeviceIdentity";
import { lazy, Suspense, useEffect, useRef, useState } from "react";
import type { ApiBaseline, ApiChange, ApiDevice, ApiObservation, } from "./api/types";
import { getBaseline, getChange, getObservations, } from "./api/client";
import ObservationExplorer from "./ObservationExplorer";
const ExplanationCard = lazy(() => import("./ExplanationCard"));
const FindingExplanation = lazy(() => import("./ExplanationCard").then(m => ({ default: m.FindingExplanation })));
import NotesEditor from "./components/NotesEditor/NotesEditor";
const BaselineComparison = lazy(() => import("./components/BaselineComparison/BaselineComparison"));
import FilteredPresets from "./components/FilteredPresets/FilteredPresets";
import { presets } from "./components/FilteredPresets/presets";
import BulkActions from "./components/BulkActions/BulkActions";
import SkeletonLoader from "./components/SkeletonLoader/SkeletonLoader";
import Tooltip from "./components/Tooltip";
type DisplayDevice = ApiDevice & {
    mac?: string;
};
import { Badge, Chart, Empty, Icon, Panel, ReviewDialog } from "./ui";
import { bytes, date, ipAddress, riskTone } from "./format";
const isOpen = (c: ApiChange) => c.status === "detected" || c.status === "reviewing";
const tone = riskTone;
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
export function Devices({ devices, search, onDevice, }: {
    devices: DisplayDevice[];
    search: string;
    onDevice: (id: string) => void;
}) {
    const [filter, setFilter] = useViewState(`devices.false.category`, "all");
    const [subtype, setSubtype] = useViewState(`devices.false.subtype`, "all");
    const [hasFindings, setHasFindings] = useViewState(`devices.false.hasFindings`, false);
    const [sort, setSort] = useViewState(`devices.false.sort`, false);
    const [showFilters, setShowFilters] = useViewState(`devices.false.showFilters`, false);
    const [status, setStatus] = useViewState(`devices.false.presence`, "all");
    const [groupAddresses, setGroupAddresses] = useViewState(`devices.false.groupAddresses`, true);
    const inventory = inventoryRows(devices, groupAddresses);
    const filtered = inventory.filter((d) => `${d.name} ${d.ipAddress} ${d.deviceId} ${d.relatedAddresses?.join(" ") || ""} ${d.identification?.model || ""}`
        .toLowerCase()
        .includes(search.toLowerCase()) &&
        (filter === "all" || deviceGroup(d) === filter) &&
        (subtype === "all" || (d.identification?.category || d.type) === subtype) &&
        (!hasFindings || (d.openChangeCount > 0)) &&
        (status === "all" || d.status === status));
    if (sort)
        filtered.sort((a, b) => b.openChangeCount - a.openChangeCount);
    return (<>
      <div className="toolbar">
        <div className="row">
          <label>Category <select aria-label="Device category" value={filter} onChange={e => { setFilter(e.target.value); setSubtype("all"); }}>
            <option value="all">All categories</option>
            {deviceGroups.map(group => <option key={group} value={group}>{group}</option>)}
          </select></label>
          <label>Device type <select aria-label="Device type" value={subtype} onChange={e => setSubtype(e.target.value)}>
            <option value="all">All types</option>
            {[...new Set(inventory.filter(d => filter === "all" || deviceGroup(d) === filter).map(d => d.identification?.category || d.type))].sort().map(type => <option key={type} value={type}>{type}</option>)}
          </select></label>
          <label><input type="checkbox" checked={hasFindings} onChange={e => setHasFindings(e.target.checked)}/> Has open findings ({inventory.filter(d => d.openChangeCount > 0).length})</label>
        </div>
        <div className="row">
          <button onClick={() => setShowFilters(!showFilters)} aria-expanded={showFilters}>
            <Icon name="filter" size={15}/> Filters
          </button>
          <button onClick={() => setSort(!sort)} aria-pressed={sort}>
            ↕ {"Sort by Open findings"}{" "}
            {sort && "↑"}
          </button>
        </div>
      </div>
      {<p><strong>{inventory.length} {groupAddresses ? "Grouped device identities" : "Discovered devices"}</strong> from {inventoryRows(devices, false).length} non-unspecified address identities.<br /><label><input type="checkbox" checked={groupAddresses} onChange={e => setGroupAddresses(e.target.checked)}/> Group IPv4/IPv6 addresses with matching endpoint MAC evidence</label><br /><small>Groups are probable devices, not verified physical-device counts. Shared bridge/proxy MACs and conflicting IPv4 identities remain separate. Address histories are preserved; 0.0.0.0 and :: are not device identities.</small></p>}
      {showFilters && (<div className="filterbar">
          <label>
            Status{" "}
            <select value={status} onChange={(e) => setStatus(e.target.value)}>
              <option value="all">All statuses</option>
              <option value="online">Online</option>
              <option value="inactive">Not recently seen</option>
              <option value="unreachable">Not responding</option>
              <option value="unknown">Unverified</option>

            </select>
          </label>
          <button onClick={() => {
                setFilter("all");
                setSubtype("all");
                setHasFindings(false);
                setStatus("all");
                setSort(false);
            }}>
            Reset filters
          </button>
        </div>)}
      <div className="table-wrap panel device-inventory">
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
            "Open findings"
        ].map((h) => (<th key={h}>{h}</th>))}
            </tr>
          </thead>
          <tbody>
            {filtered.map((d) => {
              const category = d.identification?.category || (d.type === "Device" ? "Unknown device" : d.type);
              return (<tr key={d.deviceId} className={""}>
                <td>
                  <button className="device-link" onClick={() => onDevice(d.deviceId)}>
                    {d.name}
                  </button>
                  {<><br /><small>Name source: {d.nameSource || "IP address fallback"}</small></>}
                  {!!d.identityWarnings?.length && <RememberDetails stateKey={`device.identityWarnings.${d.deviceId}`}><summary>Identity history</summary>{d.identityWarnings.map(warning => <p className="identity-history-note" key={warning}>{warning}</p>)}</RememberDetails>}
                </td>
                <td className="mono">
                  {d.ipAddress || d.deviceId}
                  {!!d.relatedAddresses?.length && <RememberDetails stateKey={`device.addresses.${d.deviceId}`}><summary>{groupAddresses ? "Related addresses" : "Possible matching addresses"}</summary>{d.relatedAddresses.map(address => <div key={address}><button className="text-button" onClick={() => onDevice(address)}>{address}</button></div>)}</RememberDetails>}
                </td>
                <td className="mono faint">{d.macAddresses?.length ? d.macAddresses.filter(mac => !d.sharedMacAddresses?.includes(mac)).join(", ") || "Endpoint not established" : d.mac || "Not observed"}{d.currentLocalHost && <><br /><small>Current local interface</small></>}{!!d.sharedMacAddresses?.length && <><br /><small>MAC also seen with other endpoints: {d.sharedMacAddresses.join(", ")}</small></>}{!!d.historicalMacAddresses?.length && <><br /><small>Historical MACs: {d.historicalMacAddresses.join(", ")}</small></>}</td>
                <td>
                  <span className="category-explainer">
                    <strong>{category}</strong>
                    <Tooltip category={category} />
                  </span>
                  {d.identification?.model && <><br /><span>{d.identification.model}</span></>}
                  {d.identification && <><br /><small className="identification-reason">{d.identification.reason || d.identification.confidence}</small></>}
                  {d.vendor && <><br /><small>Interface: {d.vendor}</small></>}
                  {(d.identification?.group === "Unknown" || d.type === "Unknown device") && !!d.fingerprint?.services?.some(s => s.product || s.extra) && <details className="device-service-clues"><summary>Available service clues</summary>{d.fingerprint.services.filter(s => s.product || s.extra).map(s => <p key={`${s.port}-${s.protocol}`}><strong>{s.port}/{s.protocol} · {s.name}</strong><br />{s.product} {s.extra}</p>)}<small>These are observed service details, not a confirmed hardware model.</small></details>}
                </td>
                <td>
                  <span className={`dot ${d.status === "online" ? "green" : "muted"}`}/>{" "}
                  {presenceLabel(d.status)}
                  {<RememberDetails stateKey={`device.presence.${d.deviceId}`}><summary>Evidence</summary><p>{d.statusReason}</p>{d.lastTrafficAt && <p>Last sent: {date(d.lastTrafficAt)}</p>}{d.lastRespondedAt && <p>Last reply: {date(d.lastRespondedAt)}</p>}{d.presenceCheckedAt && <p>Last check: {date(d.presenceCheckedAt)}</p>}</RememberDetails>}
                </td>
                <td>{date(d.lastSeen)}</td>
                <td>
                  {(d.openChangeCount)}
                </td>
              </tr>);
            })}
          </tbody>
        </table>
        {!filtered.length && (inventory.length
          ? <Empty action={{ label: "Reset filters", onClick: () => { setFilter("all"); setSubtype("all"); setHasFindings(false); setStatus("all"); setSort(false); } }}>No devices match these filters or your search.</Empty>
          : <Empty>No devices yet. Devices appear here once Sentinel sees traffic on your network. Check Settings to make sure a collector is running.</Empty>)}
      </div>
      {(<p className="footnote">
          In desktop live mode, device inventory uses the selected LAN; Internet peers are destinations, not discovered LAN devices. Names and MACs use observed or locally discovered evidence; names fall
          back to IP addresses when unavailable. Manufacturer and service profiles
          are identification hints. Online means source traffic or a discovery reply within six minutes, or an active local interface. Not responding means at least two checks received no reply; sleeping devices and blocked probes can cause this. No recent traffic alone does not prove a device is offline.
        </p>)}
    </>);
}
function useDeviceData(device: ApiDevice | undefined) {
    const [data, setData] = useState<{
        baseline?: ApiBaseline;
        observations: ApiObservation[];
        error: string;
        baselineError: string;
        loading: boolean;
    }>({
        observations: [],
        baseline: undefined,
        error: "",
        baselineError: "",
        loading: true,
    });
    const id = device?.deviceId, lastSeen = device?.lastSeen;
    const loadedObservations = useRef("");
    const observationKey = `${id}:${lastSeen}:${device?.totalBytes}:${device?.totalConnections}`;
    useEffect(() => {
        if (!id || !lastSeen)
            return;
        const controller = new AbortController();
        // Use the latest recorded timestamp so historical fixtures remain inspectable.
        const end = new Date(new Date(lastSeen).getTime() + 1);
        const start = new Date(end.getTime() - 7 * 86400000);
        const stop = startLiveUpdates(() => Promise.allSettled([
            getBaseline(id, controller.signal),
            loadedObservations.current === observationKey ? Promise.resolve(undefined) : getObservations(id, start.toISOString(), end.toISOString(), controller.signal)
        ]).then(([b, o]) => {
            if (controller.signal.aborted)
                return;
            if (o.status === "fulfilled" && o.value !== undefined) loadedObservations.current = observationKey;
            setData(current => ({
                baseline: b.status === "fulfilled" ? b.value : undefined,
                observations: o.status === "fulfilled" && o.value !== undefined ? o.value : current.observations,
                baselineError: b.status === "rejected" ? String(b.reason.message) : "",
                error: o.status === "rejected" ? String(o.reason.message) : "",
                loading: false,
            }));
        }), controller.signal);
        return () => {stop();controller.abort();};
    }, [id, lastSeen, observationKey]);
    return data;
}
function ObservationTable({ observations, baseline, }: {
    observations: ApiObservation[];
    baseline?: ApiBaseline;
}) {
    const grouped = new Map<string, number>();
    observations.forEach((o) => grouped.set(o.destination, (grouped.get(o.destination) || 0) + o.bytes));
    const total = observations.reduce((n, o) => n + o.bytes, 0);
    return (<div className="table-wrap">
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
            .map(([destination, volume]) => (<tr key={destination}>
                <td className="mono">{destination}</td>
                <td>{total ? Math.round((volume / total) * 100) : 0}%</td>
                <td>
                  <Badge tone={!baseline
                ? "muted"
                : baseline.normalDestinations.includes(destination)
                    ? "green"
                    : "orange"}>
                    {!baseline
                ? "NO BASELINE"
                : baseline.normalDestinations.includes(destination)
                    ? "KNOWN PEER"
                    : "NEW DESTINATION"}
                  </Badge>
                </td>
              </tr>))}
        </tbody>
      </table>
      {!observations.length && <Empty>No observations in this window.</Empty>}
    </div>);
}
export function DeviceDetail({ device, changes, onBack, }: {
    device?: ApiDevice;
    changes: ApiChange[];
    onBack: () => void;
}) {
    const { baseline, observations, error, baselineError, loading } = useDeviceData(device);
    if (!device)
        return <Empty>No device is available. Load devices first.</Empty>;
    const findings = changes.filter((c) => c.deviceId === device.deviceId);
    const history = observations.map((o) => ({
        time: date(o.observedAt),
        actual: o.bytes,
    }));
    return (<>
      <button className="text-button" onClick={onBack}>
        ← Back to devices
      </button>
      <div className="device-heading">
        <div className="device-symbol">
          <Icon name="devices" size={27}/>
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
          <span className={`dot ${device.status === "online" ? "green" : "muted"}`}/>{" "}
          {presenceLabel(device.status)}
        </span>
      </div>
      {<DeviceIdentity device={device}/>}
      {loading && (<div role="status" className="notice">
          Loading baseline and seven days of recorded observations…
        </div>)}
      {error && (<div className="notice error" role="alert">
          Observation query failed: {error}
        </div>)}
      <div className="detail-grid">
        <div className="stack">
          <Panel title="Behavioral Profile Comparison">
            <div className="comparison">
              <div>
                <h3>NORMAL BASELINE</h3>
                {baseline ? (<ul>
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
                  </ul>) : (<Empty>
                    {baselineError || "No baseline saved for this device."}
                  </Empty>)}
              </div>
              <div>
                <h3 className="yellow">OBSERVED DEVIATIONS</h3>
                <ul>
                  {findings.map((c) => (<li key={c.id}>{c.summary}</li>))}
                </ul>
                {!findings.length && <p>No recorded findings.</p>}
              </div>
            </div>
          </Panel>
          <Panel title="Top Communication Partners">
            <ObservationTable observations={observations} baseline={baseline}/>
          </Panel>
        </div>
        <div className="stack">
          <Panel title="7-Day Traffic History">
            {history.length ? (<Chart data={history} labels={[
                history[0].time,
                "Recorded observations",
                history[history.length - 1].time
            ]}/>) : (<Empty>No traffic recorded in this window.</Empty>)}
            <small>
              {"Individual observation volumes, not daily totals. Window ends at the device’s last recorded observation."}
            </small>
          </Panel>
          <Panel title="Timeline of Findings">
            <div className="timeline-list">
              {findings.map((c) => (<div key={c.id}>
                  <span className={`dot ${tone(c.risk)}`}/>
                  <div>
                    <small className="mono">{date(c.createdAt)}</small>
                    <strong>{summary(c)}</strong>
                    <p>{c.summary}</p>
                  </div>
                </div>))}
            </div>
            {!findings.length && <Empty>No findings recorded.</Empty>}\n          </Panel>
        </div>
      </div>
      {(<ObservationExplorer key={device.deviceId} device={device}/>)}
    </>);
}
function NotificationBadge({ change }: {
    change: ApiChange;
}) {
    if (!change.notificationStatus || change.notificationStatus === "none")
        return null;
    if (change.notificationStatus === "excluded_policy") return <Badge title={change.notificationError || undefined}>Excluded by policy</Badge>;
    if (change.notificationStatus === "delivered") return <Badge tone="green" title={change.notifiedAt ? `Delivered ${date(change.notifiedAt)}` : undefined}>Delivered</Badge>;
    if (change.notificationStatus === "failed") return <Badge tone="orange" title={change.notificationError || "Delivery failed"}>Delivery failed</Badge>;
    if (change.notificationStatus === "suppressed_cooldown") return <Badge tone="yellow" title="Suppressed by notification cooldown window">Suppressed (cooldown)</Badge>;
    if (change.notificationStatus === "queued") {
        if (change.notificationError) return <Badge tone="yellow" title={`Pending retry: ${change.notificationError}`}>Retrying</Badge>;
        return <Badge tone="blue" title="Queued for alert dispatch">Queued</Badge>;
    }
    return null;
}
export function Alerts({ findingStorage, devices, changes, search, review, onDevice, initialFindingId }: {
    initialFindingId?: string;
    findingStorage?: string;
    devices: ApiDevice[];
    changes: ApiChange[];
    search: string;
    review: (id: string, status: ApiChange["status"]) => Promise<void>;
    onDevice: (id: string) => void;
}) {
    const [risk, setRisk] = useViewState(`alerts.false.risk`, "all");
    const [status, setStatus] = useViewState(`alerts.false.status`, "all");
    const [deviceFilter, setDeviceFilter] = useViewState(`alerts.false.device`, "");
    const [preset, setPreset] = useViewState(`alerts.false.preset`, "");
    const presetRule = presets.find(p => p.id === preset);
    const pageSize = 25;
    const filterKey = JSON.stringify([risk, status, deviceFilter, search, preset]);
    const [paging, setPaging] = useViewState(`alerts.false.paging`, { key: "", index: 0 });
    const page = paging.key === filterKey ? paging.index : 0;
    const tableRef = useRef<HTMLDivElement>(null);
    function setPage(index: number) { setPaging({ key: filterKey, index }); if (tableRef.current)
        tableRef.current.scrollTop = 0; }
    const [selectedId, setSelectedId] = useViewState(`alerts.false.selectedId`, "");
    useEffect(() => { if (initialFindingId) setSelectedId(initialFindingId); }, [initialFindingId, setSelectedId]);
    const [loaded, setSelected] = useState<ApiChange | null>(null);
    const selected = loaded;
    const [error, setError] = useState("");
    const [saving, setSaving] = useState(false);
    const [reviewNotice, setReviewNotice] = useState("");
    const [inspecting, setInspecting] = useState(!!selectedId);
    const names = new Map(devices.map(d => [d.deviceId, d.name]));
    const filtered = changes.filter(c => (!presetRule || presetRule.matches(c)) && (risk === "all" || c.risk === risk) && (status === "all" || c.status === status) && (!deviceFilter || c.deviceId === deviceFilter) && `${names.get(c.deviceId) || ""} ${c.deviceId} ${c.summary}`.toLowerCase().includes(search.toLowerCase())).sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt) || a.id.localeCompare(b.id));
    const lastPage = Math.max(0, Math.ceil(filtered.length / pageSize) - 1);
    const currentPage = Math.max(0, Math.min(Math.floor(page), lastPage));
    const visible = filtered.slice(currentPage * pageSize, (currentPage + 1) * pageSize);
    const [checked, setChecked] = useState<string[]>([]);
    const checkedFindings = filtered.filter(c => checked.includes(c.id));
    const allVisibleChecked = visible.length > 0 && visible.every(c => checked.includes(c.id));
    function toggleChecked(id: string) { setChecked(current => current.includes(id) ? current.filter(x => x !== id) : [...current, id]); }
    function toggleAllVisible() { const ids = visible.map(c => c.id); setChecked(current => allVisibleChecked ? current.filter(id => !ids.includes(id)) : [...new Set([...current, ...ids])]); }
    useEffect(() => {
        if (!selectedId)
            return;
        const controller = new AbortController();
        const load = () => {
            return getChange(selectedId, controller.signal)
                .then(c => {
                if (controller.signal.aborted)
                    return;
                setSelected(c);
                setError("");
                setInspecting(false);
            })
                .catch(err => {
                if (controller.signal.aborted)
                    return;
                setError(err instanceof Error ? err.message : "Finding unavailable");
                setInspecting(false);
            });
        };
        const stop = startLiveUpdates(load, controller.signal);
        return () => {
            stop();
            controller.abort();
        };
    }, [selectedId]);
    const close = () => {
        setSelectedId("");
        setSelected(null);
        setError("");
        setReviewNotice("");
        setInspecting(false);
    };
    const save = async (nextStatus: ApiChange["status"]) => {
        if (!selected)
            return;
        setSaving(true);
        setError("");
        setReviewNotice("");
        try {
            await review(selected.id, nextStatus);
            setSelected({ ...selected, status: nextStatus, updatedAt: new Date().toISOString() });
            setReviewNotice("Finding status updated to " + nextStatus);
        }
        catch (err) {
            setError(err instanceof Error ? err.message : "Review update failed");
        }
        finally {
            setSaving(false);
        }
    };
    return <>
  <div className="finding-heading"><div><h2>Findings</h2><p>Review recorded deviations and their supporting evidence. A finding does not establish an attack.</p></div><Badge>{changes.filter(isOpen).length} open findings</Badge></div>
  <div className="finding-risk-grid">{["critical", "high", "medium", "low"].map(value => <button key={value} className={`panel severity-card ${risk === value ? "chosen" : ""}`} onClick={() => { setPreset(""); setRisk(risk === value ? "all" : value); setPage(0); }}><span className={`dot ${tone(value as ApiChange["risk"])}`}/><div><small>{value.toUpperCase()}</small><strong>{changes.filter(c => c.risk === value).length.toLocaleString()}</strong></div></button>)}</div>
  <div className="panel finding-list alerts-page">
    <FilteredPresets active={preset} onChange={id => { setPreset(id); setRisk("all"); setStatus("all"); setDeviceFilter(""); setPage(0); }}/>
   <div className="toolbar finding-filters"><div className="row">
    <label>Device <select aria-label="Finding device" value={deviceFilter} onChange={e => { setDeviceFilter(e.target.value); setPage(0); }}><option value="">All devices</option>{devices.filter(d => d.deviceId !== "0.0.0.0" && d.deviceId !== "::").map(d => <option key={d.deviceId} value={d.deviceId}>{d.name} · {d.deviceId}</option>)}</select></label>
    <label>Risk <select aria-label="Finding risk" value={risk} onChange={e => { setPreset(""); setRisk(e.target.value); setPage(0); }}><option value="all">All risks</option>{["low", "medium", "high", "critical"].map(v => <option key={v}>{v}</option>)}</select></label>
    <label>Status <select aria-label="Finding status" value={status} onChange={e => { setStatus(e.target.value); setPage(0); }}><option value="all">All statuses</option>{["detected", "reviewing", "explained", "dismissed"].map(v => <option key={v}>{v}</option>)}</select></label>
    <button onClick={() => { setPreset(""); setDeviceFilter(""); setRisk("all"); setStatus("all"); setPage(0); }}>Reset filters</button>
    </div><small role="status" aria-live="polite">{filtered.length.toLocaleString()} matching findings</small></div>
   <BulkActions selected={checkedFindings} review={review} setChecked={setChecked}/>
   {error && !selectedId && <p role="alert" className="notice error">{error}</p>}
   <div ref={tableRef} className="table-wrap"><table className="finding-table"><thead><tr><th><div className="bulk-row"><input type="checkbox" aria-label="Select all findings on this page" checked={allVisibleChecked} onChange={toggleAllVisible} disabled={!visible.length}/><span>Finding / device</span></div></th><th>Risk</th><th>Status</th><th>Detected</th><th>Review</th></tr></thead><tbody>{visible.map(c => <tr key={c.id}><td><div className="bulk-row"><input type="checkbox" aria-label={`Select finding ${c.id}`} checked={checked.includes(c.id)} onChange={() => toggleChecked(c.id)}/><div><strong>{c.summary}</strong><button className="device-link" onClick={() => onDevice(c.deviceId)}>{names.get(c.deviceId) || c.deviceId}</button><small>{c.deviceId}</small></div></div></td><td><Tooltip severity={c.risk}><Badge tone={tone(c.risk)}>{c.risk}</Badge></Tooltip></td><td><div className="row" style={{ gap: 4 }}><Badge>{c.status}</Badge><NotificationBadge change={c}/></div></td><td>{date(c.createdAt)}</td><td><button aria-label={`Inspect finding ${c.id}`} onClick={() => { setSelected(null); setError(""); setReviewNotice(""); setInspecting(true); setSelectedId(c.id); }}>Inspect & review</button></td></tr>)}</tbody></table></div>
   {!filtered.length && (changes.length
     ? <Empty action={{label:"Reset filters",onClick:()=>{setPreset("");setDeviceFilter("");setRisk("all");setStatus("all");setPage(0)}}}>No findings match these filters or your search.</Empty>
     : <Empty>No findings yet. Sentinel adds findings when recorded traffic meets a detection rule.</Empty>)}
   <div className="list-pagination"><span>{filtered.length ? currentPage * pageSize + 1 : 0}–{Math.min((currentPage + 1) * pageSize, filtered.length)} of {filtered.length.toLocaleString()} · Newest first</span><div className="row"><button disabled={currentPage === 0} onClick={() => setPage(currentPage - 1)}>Previous</button><span>Page {currentPage + 1} of {lastPage + 1}</span><button disabled={currentPage >= lastPage} onClick={() => setPage(currentPage + 1)}>Next</button></div></div>
  </div>
  {selectedId && <ReviewDialog saving={saving} onClose={close}>
   {inspecting && !selected ? <p role="status">Loading selected finding…</p> : selected ? <>
    <div className="row"><Badge tone={tone(selected.risk)}>{selected.risk}</Badge><Badge>{selected.status}</Badge><NotificationBadge change={selected}/></div><h2>{selected.summary}</h2><p>{names.get(selected.deviceId) || selected.deviceId} · {selected.deviceId}</p>
    <dl className="finding-audit"><dt>Detected</dt><dd>{date(selected.createdAt)}</dd><dt>Last updated</dt><dd>{date(selected.updatedAt)}</dd>{selected.notificationStatus && selected.notificationStatus !== "none" && <><dt>Notification</dt><dd title={selected.notificationError || undefined}>{selected.notificationStatus === "delivered" ? `Delivered${selected.notifiedAt ? ` (${date(selected.notifiedAt)})` : ""}` : selected.notificationStatus === "suppressed_cooldown" ? `Cooldown throttled${selected.notifiedAt ? ` (${date(selected.notifiedAt)})` : ""}` : selected.notificationStatus === "failed" ? `Delivery failed: ${selected.notificationError || "Sink error"}` : selected.notificationStatus}</dd></>}</dl>
    <h3>Supporting observations ({selected.evidence.length.toLocaleString()})</h3>
    <div className="review-evidence table-wrap"><table><thead><tr><th>Time</th><th>Destination</th><th>Protocol</th><th>Bytes</th><th>Connections</th></tr></thead><tbody>{selected.evidence.slice(0, 25).map((o, i) => <tr key={i}><td>{date(o.observedAt)}</td><td>{o.destination}</td><td>{o.protocol}</td><td>{bytes(o.bytes)}</td><td>{o.connections}</td></tr>)}</tbody></table></div>
    {!selected.evidence.length && <Empty>No attached observations.</Empty>}
    {selected.evidence.length > 25 && <p>Showing the first 25 attached observations. <button onClick={() => { const url = URL.createObjectURL(new Blob([JSON.stringify(selected.evidence, null, 2)], { type: "application/json" })); const a = document.createElement("a"); a.href = url; a.download = "sentinel-finding-evidence.json"; a.click(); setTimeout(() => URL.revokeObjectURL(url), 1000); }}>Export all evidence</button></p>}
     <Suspense fallback={<SkeletonLoader shape="row" count={3} label="Loading details…" />}>
     <BaselineComparison change={selected}/>
     <h3>Explanation</h3>
     <FindingExplanation key={`explanation:${selected.id}`} finding={selected}/>
     </Suspense>
     <>{selected.riskAssessment && <div><strong>Risk assessment</strong><p>{selected.riskAssessment.Reason}</p><small>{selected.riskAssessment.Policy}</small><ul>{selected.riskAssessment.Factors.map(f=><li key={f}>{f}</li>)}</ul></div>}</>
 <NotesEditor key={`notes:${selected.id}`} change={selected} onSaved={setSelected}/>
    <RememberDetails stateKey={`finding.id.${selected.id}`}><summary>Finding identifier</summary><p className="identity-history-note">{selected.id}</p></RememberDetails>
    <p className="footnote">{findingStorage === "sqlite" ? "Reviews are saved in SQLite and survive restarts with the same database." : "Reviews use the configured backend store."}</p>
    {reviewNotice && <p role="status" aria-live="polite" className="notice success">{reviewNotice}</p>}
    <div className="row">{([["reviewing", "explained", "dismissed"]] as const)[0].map(v => <button key={v} disabled={saving} onClick={() => void save(v)}>{v === "reviewing" ? "Mark reviewing" : v === "explained" ? "Mark explained" : "Dismiss finding"}</button>)}</div>
   </> : null}
   {error && <p role="alert" className="notice error">{error}</p>}
  </ReviewDialog>}
 </>;
}
export function NetworkMap({ devices, device, search, onSelect, onDevice, refresh = 0 }: {
    devices: ApiDevice[];
    changes: ApiChange[];
    device?: ApiDevice;
    search: string;
    refresh?: number;
    onSelect: (id: string) => void;
    onDevice: (id: string) => void;
}) {
    ;
    const rows = inventoryRows(devices, true);
    const active = rows.find(d => d.deviceId === device?.deviceId || d.relatedAddresses?.includes(device?.deviceId || "")) || rows[0];
    return <div className="map-grid compact-network-map"><section>
  <div className="finding-heading"><div><h2>Observed devices</h2><p>Logical inventory · physical links are not recorded</p></div><Badge>{rows.length} {rows.length === 1 ? "Grouped device identity" : "Grouped device identities"}</Badge></div>
  <Panel className="topology"><div className="node-grid compact-node-grid">{rows.filter(d => `${d.name} ${d.deviceId}`.toLowerCase().includes(search.toLowerCase())).map(d => <button key={d.deviceId} className={`node ${d.deviceId === active?.deviceId ? "chosen" : ""}`} onClick={() => onSelect(d.deviceId)}><span className={`node-icon ${d.openChangeCount ? "yellow" : "muted"}`}><Icon name={deviceGroup(d) === "Mobile devices" ? "phone" : deviceGroup(d) === "Network equipment" ? "globe" : "devices"} size={24}/></span><strong>{d.name}</strong><small>{d.identification?.category || d.type}</small><span className="node-presence"><span className={`dot ${d.status === "online" ? "green" : "muted"}`}/>{presenceLabel(d.status)}</span></button>)}</div></Panel>
 </section><NetworkNodeDetails key={active?.deviceId || "none"} device={active} refresh={refresh} onDevice={onDevice}/></div>;
}
function NetworkNodeDetails({ device, onDevice, refresh }: {
    device?: ApiDevice;
    refresh: number;
    onDevice: (id: string) => void;
}) {
    const { data, error, loading } = useActivitySummary(device, refresh);
    const [destinationPage, setDestinationPage] = useViewState(`map.destinations.${device?.deviceId || "none"}.page`, 0);
    const [query, setQuery] = useViewState(`map.destinations.${device?.deviceId || "none"}.search`, "");
    const destinations = (data?.destinations || []).filter(d => d.name.toLowerCase().includes(query.toLowerCase()));
    const page = Math.min(destinationPage, Math.max(0, Math.ceil(destinations.length / 8) - 1));
    return <Panel title="Selected device" className="node-details compact-node-details">{device ? <>
  <div className="node-detail-header"><strong>{device.name}</strong><span>{device.identification?.category || device.type}</span><span className="mono">{device.ipAddress}</span><Badge tone={device.status === "online" ? "green" : "blue"}>{presenceLabel(device.status)}</Badge></div>
  <div className="node-metrics"><div><small>Open findings</small><strong>{device.openChangeCount.toLocaleString()}</strong></div><div><small>Group traffic history</small><strong>{bytes(device.totalBytes)}</strong></div></div>
  <button onClick={() => onDevice(device.deviceId)}>Open device detail →</button>
  <section className="node-destinations"><div className="row"><h3>Observed communication destinations</h3><Badge>{data ? data.uniqueDestinations.toLocaleString() : loading ? "Loading" : "Unavailable"} total</Badge></div>
   <small>Local and Internet peers, not discovered LAN devices · ranked by bytes</small>
   <input aria-label="Search top destinations" placeholder="Search top 50 destinations" value={query} onChange={e => { setQuery(e.target.value); setDestinationPage(0); }}/>
   {loading ? <SkeletonLoader shape="row" count={4} label="Loading destination summary…" /> : error ? <p role="alert">{error}</p> : <><div className="destination-rows">{destinations.slice(page * 8, page * 8 + 8).map(d => <div className="destination-row" key={d.name}><span className="mono">{d.name}</span><strong>{bytes(d.bytes)}</strong></div>)}{!destinations.length && <Empty>No matching recorded destinations.</Empty>}</div>
   <div className="list-pagination"><small>{destinations.length ? page * 8 + 1 : 0}–{Math.min(page * 8 + 8, destinations.length)} of {destinations.length} shown</small><div className="row"><button aria-label="Previous destinations" disabled={page === 0} onClick={() => setDestinationPage(page - 1)}>←</button><button aria-label="Next destinations" disabled={(page + 1) * 8 >= destinations.length} onClick={() => setDestinationPage(page + 1)}>→</button></div></div>
   {(data?.uniqueDestinations || 0) > 50 && <small>Top 50 of {data?.uniqueDestinations.toLocaleString()} destinations. Use the device's observation query for full history.</small>}</>}
  </section><RememberDetails stateKey={`map.coverage.${device.deviceId}`}><summary>Period and coverage</summary>{data && <p>{date(data.start)} – {date(data.end)}</p>}<p>Group totals include related address history. Destinations cover only the selected address. This is a logical inventory, not physical topology or whole-network traffic coverage.</p></RememberDetails>
 </> : <Empty>Select a device.</Empty>}</Panel>;
}
export function Analysis({ device, refresh = 0, devices, changes, onSelect, }: {
    device?: ApiDevice;
    refresh?: number;
    devices: ApiDevice[];
    changes: ApiChange[];
    onSelect: (id: string) => void;
}) {
    const { data: activity, error, loading } = useActivitySummary(device, refresh);
    const [baselineResult, setBaselineResult] = useState<{
        id: string;
        data?: ApiBaseline;
        error?: string;
    }>({ id: "" });
    const deviceId = device?.deviceId;
    useEffect(() => { if (!deviceId)
        return; const controller = new AbortController(); const stop = startLiveUpdates(() => getBaseline(deviceId, controller.signal).then(data => { if (!controller.signal.aborted)
        setBaselineResult({ id: deviceId, data }); }).catch(e => { if (!controller.signal.aborted)
        setBaselineResult({ id: deviceId, error: e instanceof Error ? e.message : "Baseline unavailable" }); }), controller.signal); return () => {stop();controller.abort();}; }, [deviceId, refresh]);
    const baseline = baselineResult.id === deviceId ? baselineResult.data : undefined;
    const baselineError = baselineResult.id === deviceId ? baselineResult.error : "Loading baseline…";
    ;
    const findings = changes.filter((c) => c.deviceId === device?.deviceId);
    const protocols = activity?.protocols || [];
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
            counts.set(new Date(finalMidnight - i * 86400000).toISOString().slice(0, 10), 0);
    findings.forEach((c) => {
        const day = new Date(c.createdAt).toISOString().slice(0, 10);
        if (counts.has(day))
            counts.set(day, (counts.get(day) || 0) + 1);
    });
    return (<>
      <div className="toolbar">
        <label>
          Address{" "}
          <select value={device?.deviceId || ""} onChange={(e) => onSelect(e.target.value)}>
            {devices.filter(d => d.deviceId !== "0.0.0.0" && d.deviceId !== "::").map((d) => (<option key={d.deviceId} value={d.deviceId}>
                {d.name} · {d.deviceId}
              </option>))}
          </select>
        </label>
        <Badge tone="blue">
          {"RECORDED EVIDENCE"}
        </Badge>
      </div>
      {loading && <SkeletonLoader shape="card" count={2} label="Loading analysis…" />}
      {error && (<p role="alert" className="notice error">
          {error}
        </p>)}
      <div className="analysis-comparison">
        <Panel>
          <h3>NORMAL BASELINE PROFILE</h3>
          {baseline ? (<>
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
                Known destinations: {baseline.normalDestinations.length.toLocaleString()}
                <RememberDetails stateKey={`analysis.baselineDestinations.${deviceId}`}><summary>View addresses</summary><div className="bounded-addresses mono">{baseline.normalDestinations.map(d => <span key={d}>{d}</span>)}</div></RememberDetails>
              </p>
            </>) : (<Empty>{baselineError || "No saved baseline."}</Empty>)}
        </Panel>
        <div className="delta orange">
          <Icon name="arrow"/>
          <small>CONTEXT</small>
        </div>
        <Panel>
          <h3 className="orange">RECORDED ACTIVITY</h3>
          {activity && <small>Seven days: {date(activity.start)} – {date(activity.end)} · selected address</small>}
          <p>
            Findings (all dates): <strong>{findings.length}</strong>
          </p>
          <p>
            Recorded volume:{" "}
            <strong>
              {activity ? bytes(activity.bytes) : loading ? "Loading…" : "Unavailable"}
            </strong>
          </p>
          <p>
            Protocol mix:{" "}
            <strong>{protocols.map(p => p.name).join(", ") || (loading ? "Loading…" : error ? "Unavailable" : "No observations")}</strong>
          </p>
        </Panel>
      </div>
      <Panel title="Change Detection Timeline (7 Days)">
        <div className="day-timeline">
          {[...counts]
            .sort()
            .slice(-7)
            .map(([day, count]) => (<div key={day}>
                    <p>{day}</p>
                    <span className="day-dot orange">{count}</span>
                  </div>))}
          {!counts.size && (<Empty>No recorded changes for this device.</Empty>)}
        </div>
      </Panel>
      <div className="two-columns analysis-bottom">
        <Panel title="Detailed Protocol Evidence">
          <div className="protocol-summary">{protocols.map(p => <div key={p.name}><strong>{p.name}</strong><span>{p.observations.toLocaleString()} observations</span><span>{bytes(p.bytes)}</span></div>)}</div>
          {!protocols.length && <Empty>No protocol evidence.</Empty>}
          <small>
            Protocol baseline percentages are not supplied by the current API.
          </small>
        </Panel>
         <Suspense fallback={<SkeletonLoader shape="card" label="Loading explanation…" />}><ExplanationCard key={device?.deviceId || "none"} findings={findings}/></Suspense>
      </div>

    </>);
}

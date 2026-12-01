import { portalSession } from "./portalSession";
import { startLiveUpdates, notifyLiveUpdate } from "./liveUpdates";
import { useViewState } from "./viewState";
import { RememberDetails } from "./RememberDetails";
import { useCallback, useEffect, useState } from "react";
import { Badge, Empty, Panel } from "./ui";
import { bytes, date } from "./format";
import type { ApiDevice } from "./api/types";
import { learningDevices } from "./learningDevices";
import { applyAuth } from "./api";

type Snapshot = {
  DeviceID: string; Version: string; SampleWindows: number; ActiveWindows: number; Quality: string;
  MeasurementWindow: number; NormalVolume: { Min: number; Max: number };
  MedianBytes: number; P95Bytes: number; MADBytes: number; TimingReady: boolean;
  NormalDestinations: string[]; NormalProtocols: string[]; NormalDomains: string[];
  NormalActivity?: { Start: number; End: number }[];
  LearnedFrom: string; LearnedUntil: string;
};
type Profile = { deviceId: string; eligible: boolean; approved: boolean; reason: string; snapshot: Snapshot };
type Version = { snapshot: Snapshot; approvedAt: string; sessionId: string };
type LearningStatus = {
  drift?: { id: string; deviceId: string; base: Snapshot; candidate: Snapshot; reasons: string[]; status: string; createdAt: string }[];
  driftCheckedAt?: string;
  driftError?: string;
  enabled: boolean; phase: string; captureHealthy: boolean; coveredSeconds: number;
  collectorConnected?: boolean;
  untrainedDevices?: string[];
  session?: { id: string; mode: string; start: string; end: string; phase: string };
  profiles: Profile[]; versions: Version[];
  identities: Record<string, { ip: string; macs: string[]; name?: string; lastSeen: string }>;
  aliases: Record<string, string>;
  dns: { clientIp: string; address: string; name: string; seen: string; expires: string }[];
};

async function request<T>(path: string, body?: object, signal?: AbortSignal): Promise<T> {
  const init: RequestInit = body
    ? { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body), signal }
    : { signal };
  const response = await fetch(path, applyAuth(init));
  const data = await response.json();
  if (!response.ok) throw new Error(data.error || "Learning request failed");
  if (body) notifyLiveUpdate();
  return data as T;
}

export default function LearningPanel({ devices, onDevice }: { devices: ApiDevice[]; onDevice: (id: string) => void }) {
  const canManage = !portalSession() || portalSession()?.role === "owner";
  const deviceIds = devices.map(device => device.deviceId);
  const [status, setStatus] = useState<LearningStatus>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [selectedProfiles,setSelectedProfiles]=useState<string[]>([]);
  const [approvalProgress,setApprovalProgress]=useState("");
  const [mode, setMode] = useViewState("learning.mode", "standard");
  const [source, setSource] = useViewState("learning.source", "");
  const [target, setTarget] = useViewState("learning.target", "");
  const refresh = useCallback(async (signal?: AbortSignal) => {
    const result = await request<LearningStatus>("/api/live/learning", undefined, signal);
    if (!signal?.aborted) setStatus(result);
  }, []);
  useEffect(() => {
    const controller = new AbortController();
    let active = false;
    const load = async () => {
      if (active) return;
      active = true;
      try { await refresh(controller.signal); if (!controller.signal.aborted) setError(""); }
      catch (e) { if (!controller.signal.aborted) setError(e instanceof Error ? e.message : "Learning unavailable"); }
      finally { active = false; }
    };
    const stop=startLiveUpdates(load,controller.signal);
    return () => {stop();controller.abort();};
  }, [refresh]);
  const action = async (name: string, body: object = {}) => {
    setBusy(true); setError("");
    try { await request(`/api/live/learning/${name}`, body); if(name === "start" || name === "cancel") {setSelectedProfiles([]);setApprovalProgress("");} await refresh(); }
    catch (e) { setError(e instanceof Error ? e.message : "Learning action failed"); }
    finally { setBusy(false); }
  };
  if (status && !status.enabled) return null;
  const versions = status?.versions || [];
  const approved = new Set(versions.map(v => v.snapshot.DeviceID));
  const untrained = status?.untrainedDevices || deviceIds.filter(id => !approved.has(status?.aliases?.[id] || id));
  const groups = learningDevices(devices, status?.profiles || [], untrained, status?.aliases);
  const pendingGroups = groups.filter(group => group.needsBaseline);
  const phase = status?.phase || "Loading";
  const identities = Object.values(status?.identities || {});
  const readyProfiles=[...new Set(groups.flatMap(g=>g.profiles.filter(p=>p.eligible && !p.approved).map(p=>p.deviceId)))];
  const selectedReady=readyProfiles.filter(id=>selectedProfiles.includes(id));
  async function approveSelected(){
    const ids=[...selectedReady];if(!ids.length || phase === "learning" || busy)return;
    setBusy(true);setError("");let approvedCount=0;const failed:string[]=[];
    for(let i=0;i<ids.length;i++){
      setApprovalProgress(`Approving ${i+1} of ${ids.length} profiles…`);
      try {
        await request("/api/live/learning/approve",{deviceId:ids[i]});
        approvedCount++;
        setSelectedProfiles(current=>current.filter(id=>id!==ids[i]));
      } catch {
        failed.push(ids[i]);
      }
    }
    try{await refresh()}catch {setError("Approvals finished, but the updated profiles could not be loaded yet.")}
    setApprovalProgress(`Approved ${approvedCount} of ${ids.length} selected profiles.`);
    if(failed.length)setError(`Could not approve: ${failed.join(", ")}. Their selections are retained for retry.`);
    setBusy(false);
  }

  const deviceForAddress = (id: string) => groups.find(group => group.addresses.includes(id) || group.profiles.some(p => p.deviceId === id))?.device;
  return <Panel title="Live baseline learning" className="learning-panel">
    <div className="learning-controls">
      <Badge tone={phase === "monitoring" ? "green" : "blue"}>{phase.toUpperCase()}</Badge>
      <span>{status?.captureHealthy ? "Capture connected" : "Waiting for capture heartbeat"}</span>
      <span>{Math.floor((status?.coveredSeconds || 0) / 60)}m verified training coverage</span>
      <span>{devices.length ? pendingGroups.length : "…"} local devices have addresses needing a baseline</span>
    </div>
    {error && <p role="alert" className="learning-error">{error}</p>}
    <p>Learn normal activity for devices on this local network. Matching IPv4 and IPv6 addresses appear under one device, using the same identity evidence as the Devices page. Review and approve each address profile; approved profiles stay fixed until you relearn them.</p>
    <div className="learning-controls">
      <label>Learning period <select value={mode} onChange={e => setMode(e.target.value)} disabled={!canManage || busy || phase === "learning"}>
        <option value="standard">Standard: 1-minute windows, at least 30 covered windows</option>
        <option value="demo">Demo: 10-second windows, at least 6 covered windows</option>
      </select></label>
      <button disabled={!canManage || busy || !status?.captureHealthy || phase === "learning"} onClick={() => void action("start", { mode })}>{versions.length ? "Relearn baseline" : "Start baseline learning"}</button>
      {phase === "learning" && <button disabled={!canManage || busy || !readyProfiles.length} onClick={() => void action("review")}>Review proposed baselines</button>}
      {(phase === "learning" || phase === "review") && <button disabled={!canManage || busy} onClick={() => void action("cancel")}>Cancel learning</button>}
    </div>
    {canManage && status && !status.captureHealthy && <p role="status">{status.collectorConnected === false ? "The collector is disconnected. Reopen Sentinel or start local collection to resume baseline learning. Your saved history is preserved." : "Waiting for fresh capture data. Keep collection running; baseline learning becomes available when its heartbeat returns."}</p>}
    <small>Demo profiles are provisional. Multiple days of representative activity are needed for meaningful normal patterns. Timing alerts remain disabled until at least seven days of history and six days of verified capture coverage. Existing findings remain historical records.</small>
    {status?.session && <p>Started {date(status.session.start)} · {status.session.mode} mode{status.session.end && !status.session.end.startsWith("0001") ? ` · review period ends ${date(status.session.end)}` : ""}</p>}
    <small>Profiles use only traffic visible to this computer. A discovered device without recorded traffic cannot be trained. Grouping does not combine traffic totals or extend an approval to an untrained address.</small>
    <div className="learning-controls baseline-approval-toolbar">
      <strong>{readyProfiles.length} address profiles ready for review</strong>
      <button disabled={!canManage || busy || phase === "learning" || !readyProfiles.length} onClick={()=>setSelectedProfiles(selectedReady.length===readyProfiles.length ? [] : readyProfiles)}>{selectedReady.length===readyProfiles.length && readyProfiles.length ? "Clear selection" : "Select all ready profiles"}</button>
      <button disabled={!canManage || busy || phase === "learning" || !selectedReady.length} onClick={()=>void approveSelected()}>Approve selected ({selectedReady.length})</button>
      {phase === "learning" && <small>Finish learning with “Review proposed baselines” before approving.</small>}
    </div>
    <fieldset className="baseline-selection-list"><legend>Select individual ready baselines</legend>{readyProfiles.length ? readyProfiles.map(id=><label key={id}><input type="checkbox" checked={selectedReady.includes(id)} disabled={!canManage || busy || phase === "learning"} onChange={e=>setSelectedProfiles(current=>e.target.checked ? [...new Set([...current,id])] : current.filter(value=>value!==id))}/><span>{deviceForAddress(id)?.name || id} · {id}</span></label>) : <p>No unapproved profiles are ready yet.</p>}</fieldset>
    {approvalProgress && <p role="status">{approvalProgress}</p>}
    <div className="learning-profiles" data-view-scroll="learning-profiles" role="region" aria-label="Local device baseline profiles" tabIndex={0}>{groups.map(group => {
      const approvedCount = group.profiles.filter(p => p.approved).length;
      const allApproved = group.profiles.length > 0 && approvedCount === group.profiles.length && !group.needsBaseline;
      const savedBaseline = group.addresses.some(address => approved.has(status?.aliases[address] || address));
      return <article className="learning-profile" key={group.device.identityGroup || group.device.deviceId}>
        <button className="text-button" onClick={() => onDevice(group.device.deviceId)}><strong>{group.device.name}</strong></button> <Badge tone={allApproved ? "green" : "blue"}>{allApproved ? "APPROVED" : approvedCount ? "PARTIALLY APPROVED" : group.profiles.some(p => p.eligible) ? "READY FOR REVIEW" : group.profiles.length ? "LEARNING" : savedBaseline && !group.needsBaseline ? "BASELINE SAVED" : group.device.totalConnections ? "NEEDS LEARNING" : "WAITING FOR TRAFFIC"}</Badge>
        <p>{group.device.identification?.category || group.device.type} · {group.addresses.length} local {group.addresses.length === 1 ? "address" : "addresses"}</p>
        <p>MAC: {group.device.macAddresses?.join(", ") || group.device.mac || "Not established"}</p>
        <p>This session: {approvedCount} / {group.profiles.length} address profiles approved</p>
        {group.unprofiledAddresses.map(address => <p key={address}>{address} · {approved.has(status?.aliases[address] || address) ? "An approved baseline is already saved; this address has no candidate in the current session." : "No candidate in this learning session. Collect visible traffic and relearn to build a profile."}</p>)}
        {group.profiles.map(profile => {
          const b = profile.snapshot;
          return <div key={profile.deviceId} className="learning-address-profile">
            <div className="learning-controls">
              <label><input type="checkbox" aria-label={`Select baseline for ${profile.deviceId}`} checked={selectedReady.includes(profile.deviceId)} disabled={!canManage || busy || phase === "learning" || !profile.eligible || profile.approved} onChange={e=>setSelectedProfiles(current=>e.target.checked ? [...current,profile.deviceId] : current.filter(id=>id!==profile.deviceId))}/>{profile.deviceId}</label>
              <button aria-label={`${profile.approved ? "Approved baseline" : "Approve baseline"} for ${profile.deviceId}`} disabled={!canManage || busy || !profile.eligible || profile.approved || phase === "learning"} onClick={() => void action("approve", { deviceId: profile.deviceId })}>{profile.approved ? "Approved" : "Approve baseline"}</button>
            </div>
            <RememberDetails stateKey={`learning.address.${profile.deviceId}`}>
            <summary>{profile.deviceId} · {profile.approved ? "Approved" : profile.eligible ? "Ready for review" : "Learning"}</summary>
        <p>{profile.reason}</p>
        <p>{b.SampleWindows || 0} covered windows, {b.ActiveWindows || 0} with activity · {(b.MeasurementWindow || 0) / 1e9}s per window · {b.Quality || "insufficient history"}</p>
        {b.Version && <>
          <p>Active windows: median {bytes(b.MedianBytes || 0)} · 95th percentile {bytes(b.P95Bytes || 0)} · median absolute deviation {bytes(b.MADBytes || 0)}</p>
          <p>Proposed upper normal volume: {bytes(b.NormalVolume.Max)} per window. Volume findings require more than 3× that value.</p>
          <RememberDetails stateKey={`learning.profile.${profile.deviceId}`}><summary>Destinations, protocols, and domain evidence</summary>
            <p>Protocols: {(b.NormalProtocols || []).join(", ") || "None recorded"}</p>
            <p>Domains: {(b.NormalDomains || []).join(", ") || "No correlated plaintext DNS evidence"}</p>
            <p>Addresses: {(b.NormalDestinations || []).join(", ")}</p>
            <p>Activity hours (UTC): {b.TimingReady ? (b.NormalActivity || []).map(w => `${w.Start / 3.6e12}:00–${w.End / 3.6e12}:00`).join(", ") : "Still provisional; timing alerts disabled"}</p>
            <p>Version: {b.Version}</p>
          </RememberDetails>
        </>}
          </RememberDetails></div>;
        })}
      </article>;
    })}</div>
      {!groups.length && <Empty>{devices.length ? "No local devices are available for baseline learning yet. Devices show up here after Sentinel has seen traffic from them on your network." : "Waiting for the local device inventory…"}</Empty>}
    <section aria-label="Baseline drift proposals">
      <h3>Continuous drift proposals</h3>
      {status?.driftError && <p role="status">{status.driftError}</p>}
      <p>Every 15 minutes, Sentinel checks the last three complete hours for sustained changes. Each hour needs at least 54 covered minutes and five active minutes. Observed persistence does not establish safety. Review before approving; capture and findings continue.</p>
      <p>Last check: {status?.driftCheckedAt && !status.driftCheckedAt.startsWith("0001") ? date(status.driftCheckedAt) : "Waiting for the first check"}</p>
      {!(status?.drift || []).some(p => p.status === "pending") && <Empty>No pending proposals. A device needs an approved baseline and three subsequent covered hours. Short demo sessions are insufficient.</Empty>}
      {(status?.drift || []).filter(p => p.status === "pending").map(p => <article className="learning-profile" key={p.id}>
        <h4><button className="text-button" onClick={() => onDevice(p.deviceId)}>{deviceForAddress(p.deviceId)?.name || p.deviceId}</button></h4>
        <p>Proposed {date(p.createdAt)} · approval expires after 24 hours</p>
        <ul>{p.reasons.map(reason => <li key={reason}>{reason}</li>)}</ul>
        <p>Approved P95: {bytes(p.base.NormalVolume.Max)} / {p.base.MeasurementWindow / 1e9}s → proposed: {bytes(p.candidate.NormalVolume.Max)} / {p.candidate.MeasurementWindow / 1e9}s. Compare rates when window sizes differ.</p>
        <p>Candidate: {p.candidate.SampleWindows} covered minutes, {p.candidate.ActiveWindows} active minutes · {date(p.candidate.LearnedFrom)} to {date(p.candidate.LearnedUntil)}. Existing activity-hour rules are retained.</p>
        <RememberDetails stateKey={`drift.${p.id}`}><summary>Review candidate destinations and protocols</summary>
          <p>Destinations: {(p.candidate.NormalDestinations || []).join(", ")}</p>
          <p>Protocols: {(p.candidate.NormalProtocols || []).join(", ")}</p>
          <p>Approval replaces this address profile with the reviewed candidate, including all destinations recorded during its covered training windows. The previous version and existing findings remain saved.</p>
        </RememberDetails>
        <button disabled={!canManage || busy || phase === "learning"} onClick={() => void action("drift-approve", { target: p.id })}>Approve replacement baseline</button>{" "}
        <button disabled={!canManage || busy || phase === "learning"} onClick={() => void action("drift-dismiss", { target: p.id })}>Dismiss proposal</button>
      </article>)}
      <RememberDetails stateKey="drift.history"><summary>Drift decision history</summary>
        {(status?.drift || []).filter(p => p.status !== "pending").map(p => <p key={p.id}>{p.deviceId} · {p.status} · {p.id}</p>)}
      </RememberDetails>
    </section>
    <RememberDetails stateKey="learning.history"><summary>Baseline version history ({versions.length})</summary>
      {versions.map(v => <p key={v.snapshot.Version}><button className="text-button" onClick={() => onDevice(deviceForAddress(v.snapshot.DeviceID)?.deviceId || v.snapshot.DeviceID)}>{deviceForAddress(v.snapshot.DeviceID)?.name || v.snapshot.DeviceID}</button> · {v.snapshot.Version} · approved {date(v.approvedAt)} · {v.snapshot.SampleWindows} windows · {v.snapshot.Quality} · trained {date(v.snapshot.LearnedFrom)} to {date(v.snapshot.LearnedUntil)}</p>)}
    </RememberDetails>
    <RememberDetails stateKey="learning.identities"><summary>Device identity and destination context</summary>
      <p>MAC and DHCP associations are observed evidence. Router/proxy MACs or randomized addresses can be ambiguous. Link identities only after confirming they are the same device. Existing records are retained.</p>
      {identities.map(id => <p key={id.ip}><button className="text-button" onClick={() => onDevice(id.ip)}>{id.name || id.ip}</button> · {id.ip} · {id.macs?.join(", ") || "MAC not observed"} {status?.aliases[id.ip] ? `→ ${status.aliases[id.ip]}` : ""}</p>)}
      <div className="learning-controls">
        <label>IP identity <select value={source} onChange={e => setSource(e.target.value)}><option value="">Choose identity</option>{identities.map(id => <option key={id.ip}>{id.ip}</option>)}</select></label>
        <label>Same device as <select value={target} onChange={e => setTarget(e.target.value)}><option value="">Choose target</option>{identities.map(id => <option key={id.ip}>{id.ip}</option>)}</select></label>
        <button disabled={!canManage || busy || !source || !target || source === target || phase === "learning"} onClick={() => void action("link", { deviceId: source, target })}>Confirm identity link</button>
      </div>
      <small>Links require shared, unambiguous MAC evidence. DNS context requires an observed matching query/response and an unexpired answer; encrypted DNS and unrelated services remain address-based.</small>
      {(status?.dns || []).slice(-20).map((binding, i) => <p key={`${binding.clientIp}-${binding.address}-${i}`}>{binding.clientIp}: {binding.name} → {binding.address} · expires {date(binding.expires)}</p>)}
    </RememberDetails>
  </Panel>;
}

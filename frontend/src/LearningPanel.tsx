import { useViewState } from "./viewState";
import { RememberDetails } from "./RememberDetails";
import { useCallback, useEffect, useState } from "react";
import { Badge, Panel } from "./ui";
import { bytes, date } from "./format";
import type { ApiDevice } from "./api/types";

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
  enabled: boolean; phase: string; captureHealthy: boolean; coveredSeconds: number;
  untrainedDevices?: string[];
  session?: { id: string; mode: string; start: string; end: string; phase: string };
  profiles: Profile[]; versions: Version[];
  identities: Record<string, { ip: string; macs: string[]; name?: string; lastSeen: string }>;
  aliases: Record<string, string>;
  dns: { clientIp: string; address: string; name: string; seen: string; expires: string }[];
};

async function request<T>(path: string, body?: object, signal?: AbortSignal): Promise<T> {
  const response = await fetch(path, body ? { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body), signal } : { signal });
  const data = await response.json();
  if (!response.ok) throw new Error(data.error || "Learning request failed");
  return data as T;
}

export default function LearningPanel({ devices, onDevice }: { devices: ApiDevice[]; onDevice: (id: string) => void }) {
  const deviceIds = devices.map(device => device.deviceId);
  const [status, setStatus] = useState<LearningStatus>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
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
    void load();
    const timer = window.setInterval(() => void load(), 5000);
    return () => { controller.abort(); window.clearInterval(timer); };
  }, [refresh]);
  const action = async (name: string, body: object = {}) => {
    setBusy(true); setError("");
    try { await request(`/api/live/learning/${name}`, body); await refresh(); }
    catch (e) { setError(e instanceof Error ? e.message : "Learning action failed"); }
    finally { setBusy(false); }
  };
  if (status && !status.enabled) return null;
  const versions = status?.versions || [];
  const approved = new Set(versions.map(v => v.snapshot.DeviceID));
  const untrained = status?.untrainedDevices || deviceIds.filter(id => !approved.has(status?.aliases?.[id] || id));
  const phase = status?.phase || "Loading";
  const identities = Object.values(status?.identities || {});
  return <Panel title="Live baseline learning" className="learning-panel">
    <div className="learning-controls">
      <Badge tone={phase === "monitoring" ? "green" : "blue"}>{phase.toUpperCase()}</Badge>
      <span>{status?.captureHealthy ? "Capture connected" : "Waiting for capture heartbeat"}</span>
      <span>{Math.floor((status?.coveredSeconds || 0) / 60)}m verified training coverage</span>
      <span>{untrained.length} observed identities need a baseline</span>
    </div>
    {error && <p role="alert" className="learning-error">{error}</p>}
    <p>Learn from activity you consider normal, review the proposed profiles, then approve each device. Approved baselines stay fixed until you explicitly relearn them.</p>
    <div className="learning-controls">
      <label>Learning period <select value={mode} onChange={e => setMode(e.target.value)} disabled={busy || phase === "learning"}>
        <option value="standard">Standard: 1-minute windows, at least 30 covered windows</option>
        <option value="demo">Demo: 10-second windows, at least 6 covered windows</option>
      </select></label>
      <button disabled={busy || !status?.captureHealthy || phase === "learning"} onClick={() => void action("start", { mode })}>{versions.length ? "Relearn baseline" : "Start baseline learning"}</button>
      {phase === "learning" && <button disabled={busy} onClick={() => void action("review")}>Review proposed baselines</button>}
      {(phase === "learning" || phase === "review") && <button disabled={busy} onClick={() => void action("cancel")}>Cancel learning</button>}
    </div>
    <small>Demo profiles are provisional. Multiple days of representative activity are needed for meaningful normal patterns. Timing alerts remain disabled until at least seven days of history and six days of verified capture coverage. Existing findings remain historical records.</small>
    {status?.session && <p>Started {date(status.session.start)} · {status.session.mode} mode{status.session.end && !status.session.end.startsWith("0001") ? ` · review period ends ${date(status.session.end)}` : ""}</p>}
    <div className="learning-profiles" data-view-scroll="learning-profiles" role="region" aria-label="Device baseline profiles" tabIndex={0}>{(status?.profiles || []).map(profile => {
      const b = profile.snapshot;
      return <article className="learning-profile" key={profile.deviceId}>
        <button className="text-button" onClick={() => onDevice(profile.deviceId)}><strong>{status?.identities[profile.deviceId]?.name || devices.find(d => d.deviceId === profile.deviceId)?.name || profile.deviceId}</strong></button> <Badge tone={profile.approved ? "green" : "blue"}>{profile.approved ? "APPROVED" : profile.eligible ? "READY FOR REVIEW" : "LEARNING"}</Badge>
        <p>{profile.deviceId} · MAC: {status?.identities[profile.deviceId]?.macs?.join(", ") || "Not observed"}</p>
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
        <button aria-label={`${profile.approved ? "Approved baseline" : "Approve baseline"} for ${profile.deviceId}`} disabled={busy || !profile.eligible || profile.approved || phase === "learning"} onClick={() => void action("approve", { deviceId: profile.deviceId })}>{profile.approved ? "Approved" : "Approve this baseline"}</button>
      </article>;
    })}</div>
    <RememberDetails stateKey="learning.history"><summary>Approved baseline history ({versions.length})</summary>
      {versions.map(v => <p key={v.snapshot.Version}><button className="text-button" onClick={() => onDevice(v.snapshot.DeviceID)}>{status?.identities[v.snapshot.DeviceID]?.name || devices.find(d => d.deviceId === v.snapshot.DeviceID)?.name || v.snapshot.DeviceID}</button> · {v.snapshot.Version} · approved {date(v.approvedAt)} · {v.snapshot.SampleWindows} windows · {v.snapshot.Quality} · trained {date(v.snapshot.LearnedFrom)} to {date(v.snapshot.LearnedUntil)}</p>)}
    </RememberDetails>
    <RememberDetails stateKey="learning.identities"><summary>Device identity and destination context</summary>
      <p>MAC and DHCP associations are observed evidence. Router/proxy MACs or randomized addresses can be ambiguous. Link identities only after confirming they are the same device. Existing records are retained.</p>
      {identities.map(id => <p key={id.ip}><button className="text-button" onClick={() => onDevice(id.ip)}>{id.name || id.ip}</button> · {id.ip} · {id.macs?.join(", ") || "MAC not observed"} {status?.aliases[id.ip] ? `→ ${status.aliases[id.ip]}` : ""}</p>)}
      <div className="learning-controls">
        <label>IP identity <select value={source} onChange={e => setSource(e.target.value)}><option value="">Choose identity</option>{identities.map(id => <option key={id.ip}>{id.ip}</option>)}</select></label>
        <label>Same device as <select value={target} onChange={e => setTarget(e.target.value)}><option value="">Choose target</option>{identities.map(id => <option key={id.ip}>{id.ip}</option>)}</select></label>
        <button disabled={busy || !source || !target || source === target || phase === "learning"} onClick={() => void action("link", { deviceId: source, target })}>Confirm identity link</button>
      </div>
      <small>Links require shared, unambiguous MAC evidence. DNS context requires an observed matching query/response and an unexpired answer; encrypted DNS and unrelated services remain address-based.</small>
      {(status?.dns || []).slice(-20).map((binding, i) => <p key={`${binding.clientIp}-${binding.address}-${i}`}>{binding.clientIp}: {binding.name} → {binding.address} · expires {date(binding.expires)}</p>)}
    </RememberDetails>
  </Panel>;
}

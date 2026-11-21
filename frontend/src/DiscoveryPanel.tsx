import { startLiveUpdates } from "./liveUpdates";
import { useEffect, useRef, useState } from "react";
import { Badge, Panel } from "./ui";
import { applyAuth } from "./api";
import type { ApiDevice } from "./api/types";
import "./DiscoveryPanel.css";

type Discovery = { restrictedScope?: string; available: boolean; engine: string; stage: string; error?: string; hosts: number; scope: string[]; probesCompleted?: number; probesPending?: number; sweepRunning?: boolean; sweepPass?: number; sweepReason?: string; batchNumber?: number; nextSweepAt?: string; sweepCompleted?: number; sweepTotal?: number; sweepFinishedAt?: string; sweepLimited?: boolean; batchTotal?: number; batchCompleted?: number; activeTargets?: string[] };
function withinSubnet(address: string, cidr: string) {
  const [base, prefix] = cidr.split("/");
  const number = (value: string) => { const parts = value.split("."); return parts.length === 4 && parts.every(p => /^\d+$/.test(p) && Number(p) <= 255) ? parts.reduce((sum, p) => (sum << 8) | Number(p), 0) : undefined; };
  const ip = number(address), network = number(base), bits = Number(prefix);
  if (ip === undefined || network === undefined || !Number.isInteger(bits) || bits < 0 || bits > 32) return false;
  const mask = bits === 0 ? 0 : -1 << (32 - bits);
  return (ip & mask) === (network & mask);
}
export default function DiscoveryPanel({ devices = [] }: { devices?: ApiDevice[] }) {
  const [status, setStatus] = useState<Discovery>();
  const [error, setError] = useState("");
  const previousCompleted = useRef<number | undefined>(undefined);
  useEffect(() => {
    const controller = new AbortController(); let busy = false;
    const load = async () => {
      if (busy) return; busy = true;
      try {
        const response = await fetch("/api/discovery", applyAuth({ signal: controller.signal }));
        if (!response.ok) throw new Error(response.status === 404 ? "Restart Sentinel to load the device discovery service." : "Discovery status is unavailable.");
        const value = await response.json() as Discovery;
        if (!controller.signal.aborted) {
          setStatus(value); setError("");
          if (previousCompleted.current !== undefined && value.probesCompleted !== previousCompleted.current)
            window.dispatchEvent(new Event("sentinel-identification-updated"));
          previousCompleted.current = value.probesCompleted;
        }
      } catch(e) { if (!controller.signal.aborted) setError(e instanceof Error ? e.message : "Discovery unavailable"); }
      finally { busy = false; }
    };
    const stop = startLiveUpdates(load, controller.signal);
    return () => {stop();controller.abort();};
  }, []);
  if (status?.stage === "disabled") return null;
  if (status?.stage === "passive") return <Panel title="Device identification" className="discovery-panel"><Badge tone="blue">Passive discovery</Badge><p>Active network searches and service checks are off. Packet capture still detects device addresses and records available names and identity clues. Device type or model may remain unknown.</p><p>Previously saved device identities are kept. The owner can enable active discovery in Settings.</p>{error && <p role="status">{error}</p>}{status.error && <p role="status">{status.error}</p>}</Panel>;
  const total = Math.max(0, status?.batchTotal || 0);
  const completed = Math.min(total, Math.max(0, status?.batchCompleted || 0));
  const active = (status?.probesPending || 0) > 0;
  const resetting = status?.stage === "resetting";
  const targets = new Set(status?.activeTargets || []);
  const counts = { waiting: 0, checking: 0, identified: 0, unknown: 0 };
  for (const d of resetting ? [] : devices.filter(d => d.deviceId !== "0.0.0.0" && d.deviceId !== "::" && (!status?.restrictedScope || withinSubnet(d.deviceId, status.restrictedScope)))) {
    if (targets.has(d.deviceId)) counts.checking++;
    else if (!d.identification || d.identification.reason?.startsWith("Identification pending:")) counts.waiting++;
    else if (d.identification.group === "Unknown" || d.type === "Unknown device") counts.unknown++;
    else counts.identified++;
  }
  const sweepTotal = Math.max(0, status?.sweepTotal || 0);
  const sweepCompleted = Math.min(sweepTotal, Math.max(0, status?.sweepCompleted || 0));
  const sweepFinished = !!status?.sweepFinishedAt && !status.sweepFinishedAt.startsWith("0001-");
  const observed = counts.waiting + counts.checking + counts.identified + counts.unknown;
  const checked = counts.identified + counts.unknown;
  const outstanding = counts.waiting + counts.checking;
  return <Panel title="Device identification" className="discovery-panel">
    <div className="discovery-heading"><Badge tone="blue">{resetting ? "Starting fresh network scan" : !status ? "Connecting" : outstanding > 0 || active ? "Identifying inventory addresses" : "Monitoring for new devices"}</Badge><small>Live updates</small></div>
    {error ? <p role="status">{error}</p> : <>
      <p className="discovery-stage" role="status">{resetting ? "Previous discovery progress has been cleared. Preparing a fresh search." : outstanding > 0 ? "New addresses enter identification automatically as they are observed." : "Watching for new activity. Newly observed addresses automatically add identification work here."}</p>
      {status?.restrictedScope && <p className="discovery-results">Active checks are limited to {status.restrictedScope}. Other devices remain in the inventory below.</p>}
      <dl className="discovery-summary" aria-label="Identification status by inventory address">
        <div><dt>Waiting for identification</dt><dd>{counts.waiting}</dd></div>
        <div><dt>Being checked</dt><dd>{counts.checking}</dd></div>
        <div><dt>Type identified</dt><dd>{counts.identified}</dd></div>
        <div><dt>Type still unknown</dt><dd>{counts.unknown}</dd></div>
      </dl>
      <p className="discovery-results">Name and type checks cover known addresses within the discovery scope, including those with no capture history. Unknown means the check finished without enough identifying information.</p>
      {status && <div className="discovery-sweep" role="status">
        <div className="discovery-progress-label"><label htmlFor={outstanding > 0 ? "observed-identification-progress" : undefined}>{resetting ? "Preparing fresh discovery" : outstanding > 0 ? "Identifying known addresses" : "Monitoring for new devices"}</label><strong>{checked} of {observed} known addresses checked</strong></div>
        {outstanding > 0 && <progress id="observed-identification-progress" aria-label="Observed address identification" max={observed} value={checked} />}
        <small>{resetting ? "Clearing previous identification work." : !observed ? "Waiting for the first observed address." : outstanding > 0 ? `${outstanding} addresses waiting or being checked. New arrivals increase the total automatically.` : "Current identification checks are finished. New arrivals reopen progress automatically."}</small>
        <small>{counts.unknown} checked addresses still have an unknown type.</small>
      </div>}

      <details><summary>Identification activity details</summary>
        <p>Network search: {resetting ? "preparing" : status?.sweepRunning ? "running" : sweepFinished ? "finished" : "waiting"}. {status?.sweepReason === "new_addresses" ? "Triggered by new addresses." : status?.sweepReason === "scheduled" ? "Scheduled recheck." : "Initial search."}</p>
        <p>Search pass {status?.sweepPass || 0}. Existing inventory is retained.</p>
        {status?.sweepLimited && <p>Search reached its time limit; coverage may be incomplete.</p>}
        {status?.nextSweepAt && !status.nextSweepAt.startsWith("0001-") && <p>Next scheduled search: {new Date(status.nextSweepAt).toLocaleTimeString()}</p>}
        <p>Last address-search result: {sweepCompleted} / {sweepTotal} possible addresses searched; {status?.hosts || 0} responses.</p>
        <p>{status?.probesCompleted || 0} address checks completed since discovery restarted, including repeat checks.</p>
        {!!total && <p>{active && completed < total ? "Current" : "Last"} batch: {completed} / {total} address checks.</p>}
        {!!status?.probesPending && <p>{status.probesPending} checks remaining, including scheduled rechecks.</p>}
        {!!status?.activeTargets?.length && <p className="discovery-targets">Checking now: <span>{status.activeTargets.join(" · ")}</span></p>}
      </details>
      <details><summary>How names and categories are found</summary><p>Names come from this computer’s operating system, reverse DNS, mDNS/Bonjour or UPnP device descriptions. Categories use reported device roles, model information and service evidence. Interface manufacturer alone does not establish a device type.</p><p>Unknown after checking means the device did not provide enough supported identifying evidence. It may hide metadata, sleep or block queries. Checks repeat periodically; an unknown type is not a check still in progress.</p><p>Local subnets: {status?.scope?.join(", ") || "Detecting"} · {status?.hosts || 0} responders in the last network search. Checks count addresses; one device can have multiple addresses.</p></details>
      {status?.error && <p role="status">{status.error}</p>}
    </>}
  </Panel>;
}

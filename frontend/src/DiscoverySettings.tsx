import { useEffect, useState } from "react";
import { applyAuth } from "./api";

type Options = { cidr: string; sweepMinutes: number; recheckMinutes: number; passiveOnly: boolean };
export default function DiscoverySettings({ connected }: { connected: boolean }) {
  const [saved, setSaved] = useState<Options>();
  const [draft, setDraft] = useState<Options>();
  const [networks, setNetworks] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    fetch("/api/live/learning", applyAuth({ signal: controller.signal })).then(async response => {
      if (!response.ok) throw new Error("Discovery settings could not be loaded.");
      const data = await response.json();
      if (controller.signal.aborted) return;
      setSaved(data.discoverySettings); setDraft(data.discoverySettings);
      setNetworks(data.discoveryNetworks || []);
    }).catch(e => { if (!controller.signal.aborted) setError(e instanceof Error ? e.message : "Discovery settings could not be loaded."); });
    return () => controller.abort();
  }, [connected]);
  async function save() {
    setBusy(true); setError(""); setMessage("");
    try {
      const response = await fetch("/api/live/learning/discovery-settings", applyAuth({ method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ discoverySettings: draft }) }));
      const result = await response.json();
      if (!response.ok) throw new Error(result.error || "Settings could not be saved.");
      setSaved(draft); setMessage("Saved on the collector. Discovery is applying your changes.");
    } catch(e) { setError(e instanceof Error ? e.message : "Settings could not be saved."); }
    finally { setBusy(false); }
  }
  const dirty = JSON.stringify(saved) !== JSON.stringify(draft);
  return <section className="settings-network discovery-settings" aria-labelledby="discovery-heading">
    <div className="settings-row"><div><h2 id="discovery-heading">Device discovery</h2><p>Find additional devices by sending network queries.</p></div></div>
    <p className="discovery-help">Packet-based detection continues while collection is running, even when active discovery is off. Captured packets can reveal device addresses, names and identity clues; device type or model may still be unknown.</p>
    {draft ? <form onSubmit={e => { e.preventDefault(); void save(); }}>
      <fieldset disabled={!connected || busy}>
        <div className="settings-row"><div><label htmlFor="discovery-active">Send discovery queries</label><p>Automatically search for quiet devices and request service details.</p></div><input id="discovery-active" type="checkbox" checked={!draft.passiveOnly} onChange={e => {setDraft({...draft, passiveOnly: !e.target.checked}); setMessage("");}} /></div>
        <div className="settings-row"><div><label htmlFor="discovery-scope">Search subnet</label><p>Leave blank to use connected local subnets. Captured traffic is unaffected.</p>{networks.length > 0 && <small>Connected: {networks.join(", ")}</small>}</div><input id="discovery-scope" type="text" disabled={draft.passiveOnly} placeholder="Automatic" value={draft.cidr} onChange={e => {setDraft({...draft,cidr:e.target.value}); setMessage("");}} aria-describedby="discovery-scope-help" /></div>
        <p id="discovery-scope-help" className="discovery-help">For a smaller search, enter a local subnet such as 192.168.1.0/24 (/20–/30).</p>
        <div className="settings-row"><div><label htmlFor="discovery-interval">Search for quiet devices</label><p>How often Sentinel actively searches the subnet.</p></div><select id="discovery-interval" disabled={draft.passiveOnly} value={draft.sweepMinutes} onChange={e => {setDraft({...draft,sweepMinutes:Number(e.target.value)}); setMessage("");}}>{[1,5,10,30,60].map(n=><option key={n} value={n}>Every {n} {n===1?"minute":"minutes"}</option>)}</select></div>
        <div className="settings-row"><div><label htmlFor="discovery-recheck">Recheck device services</label><p>How often Sentinel queries known devices for service details and reachability.</p></div><select id="discovery-recheck" disabled={draft.passiveOnly} value={draft.recheckMinutes} onChange={e => {setDraft({...draft,recheckMinutes:Number(e.target.value)}); setMessage("");}}>{[1,5,15,30].map(n=><option key={n} value={n}>Every {n} {n===1?"minute":"minutes"}</option>)}</select></div>
      </fieldset>
      <div className="discovery-actions"><button type="submit" disabled={!connected || busy || !dirty}>{busy ? "Saving…" : "Save discovery settings"}</button>{dirty && <button type="button" disabled={busy} onClick={()=>{setDraft(saved); setError(""); setMessage("");}}>Cancel</button>}<small>{!connected ? "Connect the collector to make changes." : "Saved per collector. Detection rules stay unchanged."}</small></div>
    </form> : <p className="discovery-help">Discovery settings will appear after the collector synchronizes.</p>}
    {error && <p className="discovery-help" role="alert">{error}</p>}
    {message && <p className="discovery-help" role="status">{message}</p>}
  </section>;
}

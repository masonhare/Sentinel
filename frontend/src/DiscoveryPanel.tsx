import { useEffect, useState } from "react";
import { Badge, Panel } from "./ui";
import { applyAuth } from "./api";

type Discovery = { available: boolean; engine: string; stage: string; error?: string; hosts: number; scope: string[] };
export default function DiscoveryPanel() {
  const [status, setStatus] = useState<Discovery>();
  const [error, setError] = useState("");
  useEffect(() => {
    const controller = new AbortController(); let busy = false;
    const load = async () => {
      if (busy) return; busy = true;
      try {
        const response = await fetch("/api/discovery", applyAuth({ signal: controller.signal }));
        if (!response.ok) throw new Error(response.status === 404 ? "Restart Sentinel to load the device discovery service." : "Discovery status is unavailable.");
        const value = await response.json() as Discovery;
        if (!controller.signal.aborted) { setStatus(value); setError(""); }
      } catch(e) { if (!controller.signal.aborted) setError(e instanceof Error ? e.message : "Discovery unavailable"); }
      finally { busy = false; }
    };
    void load(); const timer = window.setInterval(() => void load(), 5000);
    return () => { controller.abort(); window.clearInterval(timer); };
  }, []);
  if (status?.stage === "disabled") return null;
  return <Panel title="Local device discovery">
    {error ? <p role="status">{error}</p> : <>
      <Badge tone="blue">Built-in device discovery</Badge>
      <p>{status?.stage || "Connecting"} · {status?.hosts || 0} responding devices in the last sweep</p>
      <p>Local subnets: {status?.scope?.join(", ") || "Detecting"}</p>
      {status?.error && <p role="status">{status.error}</p>}
    </>}
    <small>Uses local network names, advertised models and services. It does not expose devices' otherwise invisible internet traffic. Inferred categories are labeled in device details.</small>
    <p><button onClick={() => window.dispatchEvent(new Event("sentinel-device-updated"))}>Refresh device inventory</button></p>
  </Panel>;
}

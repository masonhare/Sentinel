import { startLiveUpdates } from "./liveUpdates";
import { useEffect, useState } from "react";
import { applyAuth } from "./api";
import { portalSession } from "./portalSession";

export default function AuditExport({ start, end }: { start?: string; end?: string }) {
 const [busy, setBusy] = useState(false);
 const [error, setError] = useState("");
 const [digest, setDigest] = useState<{ simulated?: boolean; cadence?: string; periodStart?: string; periodEnd?: string; enabled: boolean; nextDue: string; lastSent: string; failures: number; lastError?: string }>();
 const [showDigest,setShowDigest] = useState(false);
 useEffect(() => {
  if (!showDigest) return;
  const controller = new AbortController();
  const stop=startLiveUpdates(async () => {
   try { const res=await fetch("/api/reports/digest",applyAuth({signal:controller.signal})); if (!res.ok) return; const value=await res.json(); if (!controller.signal.aborted) setDigest(value); } catch { /* Preserve the last successful schedule. */ }
  },controller.signal);
  return ()=>{stop();controller.abort();};
 },[showDigest]);
 const checkDigest = async () => {
  setShowDigest(true);
  try {
   const res = await fetch("/api/reports/digest", applyAuth({}));
   if (!res.ok) throw new Error("Unable to read digest schedule.");
   setDigest(await res.json()); setError("");
  } catch (e) { setError(e instanceof Error ? e.message : "Unable to read digest schedule."); }
 };
 const download = async () => {
  setBusy(true); setError("");
  try {
   const query = new URLSearchParams({ format: "html", findings: "all" });
   if (start && end) { query.set("start", start); query.set("end", end); }
   const response = await fetch(`/api/reports/summary?${query}`, applyAuth({}));
   if (!response.ok) throw new Error("Audit export failed. Check API access and the selected period.");
   const file = URL.createObjectURL(await response.blob());
   const link = document.createElement("a"); link.href = file; link.download = `sentinel-audit-${Date.now()}.html`; link.click();
   window.setTimeout(() => URL.revokeObjectURL(file), 1000);
  } catch (e) { setError(e instanceof Error ? e.message : "Audit export failed"); }
  finally { setBusy(false); }
 };
 return <div><button disabled={busy || !start || !end} onClick={() => void download()}>{busy ? "Exporting audit…" : "Export audit HTML"}</button><small> Overview traffic period + complete findings history · Print → Save as PDF.</small>{" "}{!portalSession() && <button onClick={() => void checkDigest()}>Check digest schedule</button>}
 {digest && <p role="status">{digest.enabled ? `Digest enabled · next due ${new Date(digest.nextDue).toLocaleString()} · last successful delivery ${digest.lastSent.startsWith("0001") ? "none" : new Date(digest.lastSent).toLocaleString()} · failures ${digest.failures}. ${digest.lastError || ""}` : "Scheduled digest is disabled. Configure SENTINEL_DIGEST_WEBHOOK_URL and restart to enable weekly reports."}</p>}
 {error && <p role="alert">{error}</p>}</div>;
}

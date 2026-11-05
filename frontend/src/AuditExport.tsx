import { useState } from "react";
import { applyAuth } from "./api";

export default function AuditExport({ start, end }: { start?: string; end?: string }) {
 const [busy, setBusy] = useState(false);
 const [error, setError] = useState("");
 const [digest, setDigest] = useState<{ enabled: boolean; nextDue: string; lastSent: string; failures: number; lastError?: string }>();
 const checkDigest = async () => {
  try {
   const res = await fetch("/api/reports/digest", applyAuth({}));
   if (!res.ok) throw new Error("Unable to read digest schedule.");
   setDigest(await res.json()); setError("");
  } catch (e) { setError(e instanceof Error ? e.message : "Unable to read digest schedule."); }
 };
 const download = async () => {
  setBusy(true); setError("");
  try {
   const query = new URLSearchParams({ format: "html" });
   if (start && end) { query.set("start", start); query.set("end", end); }
   const response = await fetch(`/api/reports/summary?${query}`, applyAuth({}));
   if (!response.ok) throw new Error("Audit export failed. Check API access and the selected period.");
   const file = URL.createObjectURL(await response.blob());
   const link = document.createElement("a"); link.href = file; link.download = `sentinel-audit-${Date.now()}.html`; link.click();
   window.setTimeout(() => URL.revokeObjectURL(file), 1000);
  } catch (e) { setError(e instanceof Error ? e.message : "Audit export failed"); }
  finally { setBusy(false); }
 };
 return <div><button disabled={busy || !start || !end} onClick={() => void download()}>{busy ? "Exporting audit…" : "Export audit HTML"}</button><small> Selected overview period · open the downloaded file and Print → Save as PDF.</small>{" "}<button onClick={() => void checkDigest()}>Check digest schedule</button>
 {digest && <p role="status">{digest.enabled ? `Digest enabled · next due ${new Date(digest.nextDue).toLocaleString()} · last successful delivery ${digest.lastSent.startsWith("0001") ? "none" : new Date(digest.lastSent).toLocaleString()} · failures ${digest.failures}. ${digest.lastError || ""}` : "Scheduled digest is disabled. Configure SENTINEL_DIGEST_WEBHOOK_URL and restart to enable weekly reports."}</p>}
 {error && <p role="alert">{error}</p>}</div>;
}

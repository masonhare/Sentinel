import { useEffect, useState } from "react";
import type { ApiChange } from "./api/types";
import { applyAuth } from "./api/client";
import { portalSession } from "./portalSession";
type HistoryEvent = { id: number; authorId: string; author: string; at: string; comment: string; status: string };
export default function PortalNotes({ change }: { change: ApiChange }) {
  const [events, setEvents] = useState<HistoryEvent[]>([]);
  const [draft, setDraft] = useState(""); const [busy, setBusy] = useState(false);
  const [error, setError] = useState(""); const [saved, setSaved] = useState("");
  const url = `/api/changes/${encodeURIComponent(change.id)}/history`;
  useEffect(() => {
    const controller = new AbortController();
    async function load() {
      try {
        const r = await fetch(url, applyAuth({ signal: controller.signal }));
        if (!r.ok) throw new Error("Cannot read saved investigation history.");
        const value = await r.json(); if (!controller.signal.aborted) { setEvents(value); setError(""); }
      } catch (e) { if (!controller.signal.aborted) setError((e as Error).message); }
    }
    void load(); const timer = setInterval(() => void load(), 3000);
    return () => { controller.abort(); clearInterval(timer); };
  }, [url, saved]);
  async function post(e: React.FormEvent) {
    e.preventDefault(); setBusy(true); setError("");
    try {
      const r = await fetch(url, applyAuth({ method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ comment: draft }) }));
      if (!r.ok) throw new Error((await r.json()).error || "Comment was not saved.");
      setDraft(""); setSaved(`Comment saved at ${new Date().toLocaleTimeString()}`);
    } catch (e) { setError((e as Error).message); } finally { setBusy(false); }
  }
  return <section className="portal-history"><h3>Investigation history</h3>
    {change.notes && <article><strong>Unverified legacy note</strong><p>{change.notes}</p><small>Original typed reviewer: {change.reviewedBy || "not recorded"}. This was not attributed through an account.</small></article>}
    {events.map(v => <article key={v.id}><strong>{v.author}</strong><time dateTime={v.at}>{new Date(v.at).toLocaleString()}</time>{v.comment && <p>{v.comment}</p>}{v.status && <p>Review outcome: {v.status}</p>}</article>)}
    <form onSubmit={e => void post(e)}><label>Add a comment as {portalSession()?.user.name}<textarea required maxLength={4000} value={draft} onChange={e => setDraft(e.target.value)}/></label><button disabled={busy || !draft.trim()}>{busy ? "Saving…" : "Add comment"}</button></form>
    {saved && <p role="status">{saved}</p>}{error && <p role="alert">{error}</p>}
    <small>Comments are saved separately with your account and time. Adding a comment does not change the finding’s review outcome.</small>
  </section>;
}

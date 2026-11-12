import { useState } from "react";
import type { ApiChange } from "../../api/types";
import { updateNotes } from "../../api/client";
import { useViewState } from "../../viewState";
import "./BulkActions.css";
type Status = ApiChange["status"];
export default function BulkActions({ selected, review, setChecked, }: {
    selected: ApiChange[];
    review: (id: string, status: Status) => Promise<void>;
    setChecked: (ids: string[]) => void;
}) {
    const [note, setNote] = useState("");
    const [reviewer] = useViewState("reviewer.name", "");
    const [progress, setProgress] = useState<{
        done: number;
        total: number;
    } | null>(null);
    const [result, setResult] = useState("");
    const [failures, setFailures] = useState<string[]>([]);
    const running = progress !== null;
    async function apply(status: Status) {
        const targets = selected;
        const name = reviewer.trim();
        const extra = note.trim();
        const failedIds: string[] = [];
        const messages: string[] = [];
        let skipped = 0;
        setResult("");
        setFailures([]);
        setProgress({ done: 0, total: targets.length });
        for (const [index, change] of targets.entries()) {
            if (change.status === status && !extra) {
                skipped++;
            }
            else {
                try {
                    if ((extra || name)) {
                        const existing = change.notes ?? "";
                        const notes = extra ? (existing ? `${existing}\n\n${extra}` : extra) : existing;
                        await updateNotes(change.id, notes, name);
                    }
                    await review(change.id, status);
                }
                catch (e) {
                    failedIds.push(change.id);
                    messages.push(`${change.summary.slice(0, 60)}… — ${e instanceof Error ? e.message : "update failed"}`);
                }
            }
            setProgress({ done: index + 1, total: targets.length });
        }
        const updated = targets.length - failedIds.length - skipped;
        setProgress(null);
        setFailures(messages);
        setResult(`${updated} updated` +
            (skipped ? ` · ${skipped} already ${status}` : "") +
            (failedIds.length ? ` · ${failedIds.length} failed` : ""));
        setChecked(failedIds);
        if (!failedIds.length)
            setNote("");
    }
    if (!selected.length && !result)
        return null;
    return (<div className="bulk-actions" aria-busy={running}>
      {selected.length > 0 && (<>
          <div className="bulk-actions-row">
            <strong>{selected.length} selected</strong>
            <input value={note} onChange={(e) => setNote(e.target.value)} maxLength={1000} placeholder="Shared note (optional, added to each finding)" disabled={running}/>
            <button disabled={running} onClick={() => void apply("explained")}>Mark explained</button>
            <button disabled={running} onClick={() => void apply("dismissed")}>Dismiss</button>
            <button disabled={running} onClick={() => setChecked([])}>Clear</button>
          </div>
          {!reviewer.trim() && (<small>Tip: set your name in a finding's review panel to record who reviewed these.</small>)}
        </>)}
      {progress && (<p role="status">Updating {progress.done} / {progress.total}…</p>)}
      {result && !running && <p role="status">{result}</p>}
      {failures.length > 0 && (<div role="alert" className="notice error">
          <p>These findings were not updated and are still selected so you can retry:</p>
          <ul>{failures.map((f) => <li key={f}>{f}</li>)}</ul>
        </div>)}
    </div>);
}

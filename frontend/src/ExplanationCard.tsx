import { useViewState } from "./viewState";
import { useContext, useEffect, useRef, useState } from "react";
import { GuestExplanationContext } from "./explanationAccess";
import type { ApiChange, ApiExplanation } from "./api/types";
import { getExplanation } from "./api/client";
import { Badge, Empty, Panel } from "./ui";
import { date } from "./format";

const failureMessages: Record<string, string> = {
  provider_authentication_failed: "The AI provider rejected authentication.",
  provider_permission_denied: "The AI provider denied access for this key or project.",
  provider_quota_or_rate_limit: "The AI provider's quota or rate limit was reached.",
  provider_endpoint_or_model_not_found: "The configured AI endpoint or model was not found.",
  provider_invalid_request: "The AI provider rejected the request parameters.",
  provider_http_error: "The AI provider returned an error.",
  provider_invalid_response: "The AI provider returned an unsupported response.",
  provider_output_truncated: "The AI provider's reply was cut short.",
  provider_refused: "The AI provider declined to explain this finding.",
  provider_timeout: "The AI provider took too long to respond.",
  provider_unavailable: "The AI provider could not be reached.",
};

export default function ExplanationCard({ findings }: { findings: ApiChange[] }) {
  const [selectedId, setSelectedId] = useViewState(`explanation.selected.${findings[0]?.deviceId || "none"}`, "");
  const [search,setSearch]=useViewState(`explanation.search.${findings[0]?.deviceId||"none"}`,"");
  const filtered=findings.filter(f=>`${f.summary} ${f.id}`.toLowerCase().includes(search.toLowerCase()));
  const selected=filtered.find(f=>f.id===selectedId)||filtered[0];
  const index=Math.max(0,filtered.findIndex(f=>f.id===selected?.id));
  const page=Math.floor(index/50), visible=filtered.slice(page*50,page*50+50);

  return (
    <Panel title="Behavioral explanation" className="explanation">
      <label className="explanation-selector">Search findings <input value={search} onChange={e=>setSearch(e.target.value)} placeholder="Destination, description or finding ID" /></label>
      {selected ? (
        <>
          <label className="explanation-selector">
            Finding to explain
            <select
              value={selected.id}
              onChange={(event) => setSelectedId(event.target.value)}
            >
              {visible.map((finding, index) => (
                <option key={finding.id} value={finding.id}>
                  {page*50+index + 1}. {finding.summary.length > 100
                    ? `${finding.summary.slice(0, 100)}…`
                    : finding.summary}
                </option>
              ))}
            </select>
          </label>
          <div className="list-pagination"><small>{filtered.length.toLocaleString()} matching findings · page {page+1} of {Math.max(1,Math.ceil(filtered.length/50))}</small><div className="row"><button disabled={page===0} onClick={()=>setSelectedId(filtered[(page-1)*50].id)}>Previous</button><button disabled={(page+1)*50>=filtered.length} onClick={()=>setSelectedId(filtered[(page+1)*50].id)}>Next</button></div></div>
          <FindingExplanation key={selected.id} finding={selected} />
        </>
      ) : (
        <Empty>{findings.length?"No findings match your search.":"No recorded findings for this device to explain."}</Empty>
      )}
    </Panel>
  );
}

export function FindingExplanation({ finding }: { finding: ApiChange }) {
  const guest = useContext(GuestExplanationContext);
  // Live evidence, notifications and reviews can update the same finding.
  // Keep the generated answer until the user replaces it, even across views.
  const [saved, setSaved] = useViewState<{ result: ApiExplanation; updatedAt: string } | null>(`explanation.saved.${finding.id}`, null);
  const result = saved?.result;
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const request = useRef<AbortController | null>(null);

  useEffect(() => () => request.current?.abort(), []);

  async function generate() {
    request.current?.abort();
    const controller = new AbortController();
    request.current = controller;
    setError("");
    setBusy(true);
    try {
      const explanation = await getExplanation(finding.id, controller.signal);
      if (!controller.signal.aborted) {
        if (explanation.changeId !== finding.id) throw new Error("The explanation did not match the selected finding.");
        setSaved({ result: explanation, updatedAt: finding.updatedAt });
      }
    } catch (failure) {
      if (!controller.signal.aborted) {
        setError(failure instanceof Error ? failure.message : "Explanation unavailable.");
      }
    } finally {
      if (!controller.signal.aborted) setBusy(false);
    }
  }

  if (guest) return <p>Sign in to use AI explanations. Your local network evidence remains available.</p>;
  return (
    <div aria-busy={busy}>
      <p className="explanation-finding">{finding.summary}</p>
      <small>Recorded {date(finding.createdAt)} · Status: {finding.status}</small>
      <div className="explanation-actions">
        <button type="button" disabled={busy} onClick={generate}>
          {busy ? "Generating explanation…" : result ? "Generate again" : "Generate explanation"}
        </button>
      </div>
      {!result && !busy && !error && (
        <p>Generate an explanation of this finding's recorded evidence and current baseline.</p>
      )}
      {busy && <p role="status">Requesting an explanation from the backend…</p>}
      {error && <p role="alert" className="notice error">Explanation could not load: {error} Try again when the service is available.</p>}
      {result && (
        <div aria-live="polite">
          <div className="explanation-provenance">
            <Badge tone={result.source === "ai" ? "teal" : "blue"}>
              {result.source === "ai" ? "AI-GENERATED" : "LOCAL TEMPLATE"}
            </Badge>
            {result.model && <small>Model: {result.model}</small>}
          </div>
          {result.fallback && (
            <p role="status" className="notice">
              {failureMessages[result.fallbackReason || ""] || "AI generation was unavailable."}
              {result.providerHttpStatus ? ` HTTP ${result.providerHttpStatus}.` : ""}
              {" "}Showing a local template explanation instead.
            </p>
          )}
          <p className="explanation-text">{result.text}</p>
          {saved?.updatedAt !== finding.updatedAt && (
            <p className="notice">This finding has updated since this explanation was requested. The explanation is kept for reference; generate again to use the latest information.</p>
          )}
          <small>
            Baseline context: {result.baselineAvailable ? "available" : "not available"}.
            {" "}This explains one recorded finding, not all device activity. Check the text against its evidence; it does not establish an attack.
          </small>
        </div>
      )}
      <p className="explanation-disclosure">
        If AI is configured, generating sends limited finding evidence to that provider.
        Otherwise the backend uses a local template. Viewing this page does not generate explanations automatically.
      </p>
    </div>
  );
}

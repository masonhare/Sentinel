import { useEffect, useState } from "react";
import { applyAuth } from "./api/client";
import { invitationToken } from "./portalSession";

export default function InvitationPreview({ value }: { value: string }) {
  const [result, setResult] = useState<{ input: string; details?: { workspaceName: string; email: string; role: string; expires: string }; error?: string }>();
  const details = result?.input === value ? result.details : undefined;
  const error = result?.input === value ? result.error : undefined;
  useEffect(() => {
    if (!value.trim()) return;
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      fetch("/api/portal/invitation-details", applyAuth({ method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ token: invitationToken(value) }), signal: controller.signal })).then(async response => {
        const result = await response.json();
        if (!response.ok) throw new Error(result.error || "Invitation unavailable");
        if (!controller.signal.aborted) setResult({ input: value, details: result });
      }).catch(e => { if (!controller.signal.aborted) setResult({ input: value, error: e.message }); });
    }, 350);
    return () => { clearTimeout(timer); controller.abort(); };
  }, [value]);
  if (!value.trim()) return null;
  return <section aria-label="Invitation details" aria-live="polite">
    {!window.sentinelDesktop && details && <a href={`sentinel://open?url=${encodeURIComponent(location.origin+"/?invite="+encodeURIComponent(invitationToken(value)))}`}>Open in Sentinel desktop app</a>}
    {details ? <p>Invitation to <strong>{details.workspaceName}</strong><br/>For: {details.email || "The first person to accept this private link"}<br/>Access: Investigator<br/>Expires: {new Date(details.expires).toLocaleString()}<br/>{details.email ? "Use this exact email when signing in or creating your account." : "Sign in or create an account to accept. This link can be used once."} Your own workspace stays available.</p> : <p>{error || "Checking invitation..."}</p>}
  </section>;
}

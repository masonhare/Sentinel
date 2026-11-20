import { useCallback, useEffect, useRef, useState } from "react";
import App from "./App";
import { applyAuth } from "./api/client";
import { invitationToken, portalSession, setPortalSession, type PortalIdentity } from "./portalSession";
import { setViewNamespace } from "./viewState";
import "./Portal.css";
import InvitationPreview from "./InvitationPreview";

type Account = { user: PortalIdentity; csrf: string; desktopMode?: string };
type Workspace = { previousIDs?: string[]; id: string; name: string; role: string; collectionStatus: string };
async function portalRequest<T>(path: string, data?: unknown, signal?: AbortSignal): Promise<T> {
  const response = await fetch(path, applyAuth({ signal, credentials: "same-origin", ...(data === undefined ? {} : { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(data) }) }));
  const value = await response.json().catch(() => ({ error: "Portal request failed" }));
  if (!response.ok) {
    if (response.status === 401 && portalSession()) window.dispatchEvent(new Event("sentinel-session-expired"));
    throw new Error(value.error || "Portal request failed");
  }
  return value as T;
}
export default function Portal() {
  const [account, setAccount] = useState<Account>();
  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  const [selected, setSelected] = useState("");
  const [checking, setChecking] = useState(true);
  const [register, setRegister] = useState(false);
  const [email, setEmail] = useState(""); const [name, setName] = useState("");
  const [password, setPassword] = useState(""); const [registrationKey, setRegistrationKey] = useState("");
  const [invite, setInvite] = useState(() => new URLSearchParams(location.search).get("invite") || "");
  const [error, setError] = useState(""); const [busy, setBusy] = useState(false);
  const [recipient, setRecipient] = useState(""); const [rename, setRename] = useState("");
  const [invitationLink, setInvitationLink] = useState(""); const [notice, setNotice] = useState("");
  const [collectorCredential,setCollectorCredential] = useState("");
  const [manage, setManage] = useState(false);
  const [portalReachable,setPortalReachable] = useState(true);
  const pendingAction = useRef<AbortController | null>(null);
  const workspace = workspaces.find(w => w.id === selected);

  const select = useCallback((w: Workspace | undefined, a = account, keepFinding = false) => {
    if (!w || !a) return;
    pendingAction.current?.abort(); setBusy(false); setRecipient("");
    setPortalSession({ ...a, workspace: w.id, role: w.role });
    setViewNamespace(`portal-${a.user.id}-${w.id}`);
    setSelected(w.id); setError(""); setInvitationLink(""); setCollectorCredential(""); setNotice(""); setRename(w.name);
    const url = new URL(location.href); url.searchParams.set("workspace", w.id); if (!keepFinding) url.searchParams.delete("finding"); history.replaceState(null, "", url);
  }, [account]);

  useEffect(() => {
    // Invitation secrets stay out of subsequent URLs, referrers and persistent browser storage.
    const url = new URL(location.href); url.searchParams.delete("invite"); history.replaceState(null, "", url);
    const controller = new AbortController();
    const expired = () => { setPortalSession(undefined); setAccount(undefined); setSelected(""); setWorkspaces([]); setError("Your session ended. Sign in again."); };
    window.addEventListener("sentinel-session-expired", expired);
    portalRequest<Account>("/api/portal/me", undefined, controller.signal).then(a => { if (!controller.signal.aborted) setAccount(a); }).catch(() => {}).finally(() => { if (!controller.signal.aborted) setChecking(false); });
    return () => { controller.abort(); pendingAction.current?.abort(); window.removeEventListener("sentinel-session-expired", expired); };
  }, []);
  useEffect(() => {
    if (!account) return;
    const controller = new AbortController();
    setPortalSession({ ...account, workspace: "", role: "" });
    portalRequest<Workspace[]>("/api/portal/workspaces", undefined, controller.signal).then(async list => {
      if (controller.signal.aborted) return;
      // Initial desktop provisioning is automatic and targets an owned workspace,
      // never the invited workspace in a URL. Later launches use the saved pairing.
      if (account.desktopMode) {
        const own = list.find(w => w.role === "owner");
        if (own) {
          setPortalSession({ ...account, workspace: own.id, role: own.role });
          const connected = await portalRequest<{ workspace: string }>("/api/portal/desktop-collector", {}, controller.signal);
          if (controller.signal.aborted) return;
          const url = new URL(location.href); url.searchParams.set("workspace", connected.workspace); url.searchParams.delete("finding"); history.replaceState(null, "", url);
          setAccount({ ...account, desktopMode: undefined });
          return;
        }
      }
      const requested = new URLSearchParams(location.search).get("workspace");
      setWorkspaces(list);
      if (requested && !list.some(w => w.id === requested || w.previousIDs?.includes(requested))) { setError("You do not have access to the requested workspace."); return; }
      select(list.find(w => w.id === requested || (requested && w.previousIDs?.includes(requested))) || list[0], account, true);
    }).catch(e => { if (!controller.signal.aborted) setError(String(e.message)); });
    return () => controller.abort();
  }, [account, select]);
  // Poll memberships as well as evidence: revocation must remove the view, not retain old data.
  useEffect(() => {
    if (!account || !selected) return;
    const controller = new AbortController();
    const timer = window.setInterval(() => {
      portalRequest<Workspace[]>("/api/portal/workspaces", undefined, controller.signal).then(list => {
        if (controller.signal.aborted) return;
        setPortalReachable(true);
        setWorkspaces(list);
        if (!list.some(w => w.id === selected)) { setSelected(""); setError("Workspace access was revoked. Choose an available workspace."); }
      }).catch(() => { if(!controller.signal.aborted) setPortalReachable(false); });
    }, 4000);
    return () => { controller.abort(); clearInterval(timer); };
  }, [account, selected]);

  async function login(e: React.FormEvent) {
    e.preventDefault(); setBusy(true); setError("");
    try {
      const a = await portalRequest<Account>(`/api/portal/${register ? "register" : "login"}`, { email, password, ...(register ? { name, registrationKey, invitation: invitationToken(invite) } : {}) });
      setPortalSession({ ...a, workspace: "", role: "" }); setAccount(a); setPassword(""); setRegistrationKey("");
      // Registration with an invitation accepts it atomically; existing users accept after login.
      if (register && invite) { setInvite(""); const url = new URL(location.href); url.searchParams.delete("workspace"); history.replaceState(null, "", url); }
    } catch (e) { setError((e as Error).message); } finally { setBusy(false); }
  }
  async function action(path: string, data: unknown) {
    pendingAction.current?.abort();
    const controller = new AbortController(); pendingAction.current = controller;
    setBusy(true); setError(""); setNotice("");
    try {
      const result = await portalRequest<{ workspace?: string; token?: string; credential?: string; invitationURL?: string; emailState?: string; emailError?: string }>(`/api/portal/${path}`, data, controller.signal);
      if (controller.signal.aborted) return;
      if (result.token) { const url = new URL(location.origin + location.pathname); url.searchParams.set("invite", result.token); setInvitationLink(result.invitationURL || url.toString()); }
      if (result.credential) setCollectorCredential(result.credential);
      if (path === "revoke-collector") setCollectorCredential("");
      const list = await portalRequest<Workspace[]>("/api/portal/workspaces", undefined, controller.signal);
      if (controller.signal.aborted) return;
      setWorkspaces(list);
      setNotice(path === "pair-collector" ? "Collector credential created. Save it privately on the monitored computer; the previous credential is revoked." : path === "revoke-collector" ? "Collector access revoked. Saved history remains available." : path === "invite" ? "Invitation created for this email. Share the link privately; it expires in 48 hours." : path === "revoke" ? "Investigator access and pending invitations revoked." : path === "accept" ? "Invitation accepted. Select the clinic workspace below." : "Workspace updated.");
      if (result.emailState === "queued") setNotice("Invitation created and email queued to the technician account address. Check Email delivery history in Settings for the actual sending result. Access starts only after acceptance.");
      if (result.emailState === "not_queued") setError(`Invitation link created, but email was not queued: ${result.emailError || "Check sender settings"}. You can still share the private link.`);
      if (path === "accept") setInvite("");
    } catch (e) { if (!controller.signal.aborted) setError((e as Error).message); } finally { if (!controller.signal.aborted) setBusy(false); }
  }
  async function logout() {
    pendingAction.current?.abort();
    setBusy(true);
    try { await portalRequest("/api/portal/logout", {}); setPortalSession(undefined); setAccount(undefined); setSelected(""); setWorkspaces([]); setViewNamespace(); const url = new URL(location.href); url.searchParams.delete("workspace"); history.replaceState(null, "", url); }
    catch (e) { setError((e as Error).message); } finally { setBusy(false); }
  }
  if (checking) return <main className="portal-login"><p role="status">Connecting to Sentinel…</p></main>;
  if (!account) return <main className="portal-login"><form onSubmit={e => void login(e)} className="portal-card">
    <span className="portal-brand">SENTINEL</span><h1>{register ? "Create your account" : "Sign in"}</h1>
    <p>Access your network and workspaces you have been invited to.</p>
    <InvitationPreview value={invite}/>
    {register && <label>Your name<input required maxLength={120} autoComplete="name" value={name} onChange={e => setName(e.target.value)}/></label>}
    <label>Email<input required type="email" autoComplete="username" value={email} onChange={e => setEmail(e.target.value)}/></label>
    <label>Password<input required type="password" minLength={register ? 12 : undefined} autoComplete={register ? "new-password" : "current-password"} value={password} onChange={e => setPassword(e.target.value)}/></label>
    {register && <><label>Invitation link or token<input value={invite} onChange={e => setInvite(e.target.value)} autoComplete="off"/></label><label>Local operator setup key (without an invitation)<input type="password" value={registrationKey} onChange={e => setRegistrationKey(e.target.value)} autoComplete="off"/></label><small>Your own workspace starts empty. Collection is configured separately.</small></>}
    {error && <p role="alert">{error}</p>}<button disabled={busy}>{busy ? "Please wait…" : register ? "Create account" : "Sign in"}</button>
    <button type="button" onClick={() => { setRegister(!register); setError(""); }}>{register ? "I already have an account" : "Create an account / accept invitation"}</button>
    <small>Forgot your password? Contact the local Sentinel operator for account recovery.</small>
  </form></main>;
  return <><section className="portal-toolbar" aria-label="Account and workspace">
    <div><strong>{account.user.name}</strong><small>{account.user.email}</small></div>
    <label>Workspace<select value={selected} onChange={e => select(workspaces.find(w => w.id === e.target.value))}><option value="" disabled>Select workspace</option>{workspaces.map(w => <option key={w.id} value={w.id}>{w.name} — {w.role === "owner" ? "Owner" : "Investigator"}</option>)}</select></label>
    <span>{portalReachable ? workspace?.collectionStatus : "Cannot reach Sentinel portal · displayed data is stale"}</span><button onClick={() => setManage(!manage)}>Workspace access</button><button disabled={busy || !portalReachable} onClick={() => void logout()}>Sign out</button>
  </section>
  {!portalReachable && <p role="alert" className="portal-management">Cannot reach Sentinel portal. Displayed history is stale; changes cannot be saved until the connection resumes.</p>}
  {(manage || invite || error || notice) && <fieldset className="portal-management" disabled={!portalReachable}>
    {error && <p role="alert">{error}</p>}{notice && <p role="status">{notice}</p>}
    {(manage || invite) && <form onSubmit={e => { e.preventDefault(); void action("accept", { token: invitationToken(invite) }); }}><label>Accept a workspace invitation<input required value={invite} onChange={e => setInvite(e.target.value)}/></label><InvitationPreview value={invite}/><button disabled={busy}>Accept invitation</button></form>}
    {manage && workspace?.role === "owner" && <><form onSubmit={e => { e.preventDefault(); void action("rename", { name: rename }); }}><label>Workspace name<input required maxLength={100} value={rename} onChange={e => setRename(e.target.value)}/></label><button disabled={busy}>Save name</button></form>
      <form onSubmit={e => { e.preventDefault(); void action("invite", { email: recipient }); }}><label>Technician email<input required type="email" value={recipient} onChange={e => setRecipient(e.target.value)}/></label><button disabled={busy}>Create investigator invitation</button>{" "}<button type="button" disabled={busy || !recipient} onClick={() => void action("invite", { email: recipient, sendEmail: true })}>Create and email invitation</button>{" "}<button type="button" disabled={busy || !recipient} onClick={() => void action("revoke", { email: recipient })}>Revoke this email’s access</button></form>
      {invitationLink && <label>Private invitation link<textarea readOnly value={invitationLink} rows={2}/></label>}
      <small>The technician email is the account address invited to this workspace. To email the invitation, configure this workspace's SMTP sender in Settings and use a real inbox. Demo addresses without inboxes can use the private copied link. Invitation emails and audit recipients are separate; sending an audit does not grant access.</small>
      <h3>Connect this workspace’s collector</h3>
      <p>The collector runs on the monitored computer independently of browser sign-in. Its credential grants metadata submission to this workspace.</p>
      <div><button disabled={busy} onClick={() => void action("pair-collector", {})}>Create / rotate collector credential</button>{" "}<button disabled={busy} onClick={() => void action("revoke-collector", {})}>Revoke collector access</button></div>
      {collectorCredential && <label>Private collector credential — save in a local text file<textarea readOnly value={collectorCredential} rows={2}/></label>}
    </>}
  </fieldset>}
  {workspace ? <fieldset className="portal-workspace" disabled={!portalReachable}><App key={`${account.user.id}:${selected}`} initialFindingId={new URLSearchParams(location.search).get("finding") || undefined} account={{ name: account.user.name, role: workspace.role, collectionStatus: portalReachable ? workspace.collectionStatus : "Portal unavailable · stale data" }}/></fieldset>: <main className="portal-management">Select a workspace you have access to.</main>}
  </>;
}

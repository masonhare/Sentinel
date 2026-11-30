import { useCallback, useEffect, useRef, useState } from "react";
import App from "./App";
import { applyAuth } from "./api/client";
import { invitationToken, portalSession, setPortalSession, type PortalIdentity } from "./portalSession";
import { setViewNamespace } from "./viewState";
import "./Portal.css";
import InvitationPreview from "./InvitationPreview";
import WorkspaceAccessDialog from "./WorkspaceAccessDialog";
import PasswordRecovery from "./PasswordRecovery";
import SentinelLogo from "./SentinelLogo";
import LoadingScreen from "./LoadingScreen";

type Account = { user: PortalIdentity; csrf: string; desktopMode?: string };
type AccessEntry = {id:string;name:string;email:string;role:string;expires?:number};
type AccessList = {members:AccessEntry[];invitations:AccessEntry[]};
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
export default function Portal({ demo = false }: { demo?: boolean }) {
  const [account, setAccount] = useState<Account>();
  useEffect(() => { void window.sentinelDesktop?.sessionChanged?.().catch(() => {}); }, [account]);
  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  const [selected, setSelected] = useState("");
  const [checking, setChecking] = useState(true);
  const [workspaceLoading,setWorkspaceLoading] = useState(true);
  const [register, setRegister] = useState(false);
  const [forgot,setForgot] = useState(false);
  const [resetToken,setResetToken] = useState(()=>new URLSearchParams(location.hash.slice(1)).get("reset") || "");
  const [email, setEmail] = useState(""); const [name, setName] = useState("");
  const [invite, setInvite] = useState(() => new URLSearchParams(location.search).get("invite") || "");
  const [authNotice,setAuthNotice] = useState("");
  const [error, setError] = useState(""); const [busy, setBusy] = useState(false);
  const [recipient, setRecipient] = useState(""); const [rename, setRename] = useState("");
  const [invitationLink, setInvitationLink] = useState(""); const [notice, setNotice] = useState("");
  const [confirmLeave,setConfirmLeave] = useState(false);
  const [manage, setManage] = useState(false);
  const [shareMode,setShareMode] = useState<"link"|"email">("link");
  const [access,setAccess] = useState<AccessList>({members:[],invitations:[]});
  const [confirmRemoval,setConfirmRemoval] = useState<AccessEntry>();
  const [copied,setCopied] = useState(false);
  const [copying,setCopying] = useState(false);
  const [copyError,setCopyError] = useState("");
  const invitationField=useRef<HTMLTextAreaElement>(null);
  const [accessVersion,setAccessVersion] = useState(0);
  const [portalReachable,setPortalReachable] = useState(true);
  const [localCollector,setLocalCollector]=useState("");
  const pendingAction = useRef<AbortController | null>(null);
  const workspace = workspaces.find(w => w.id === selected);

  const select = useCallback((w: Workspace | undefined, a = account, keepFinding = false) => {
    if (!w || !a) return;
    pendingAction.current?.abort(); setBusy(false); setRecipient("");
    setPortalSession({ ...a, workspace: w.id, role: w.role });
    setViewNamespace(`portal-${a.user.id}-${w.id}`);
    setAccess({members:[],invitations:[]}); setConfirmRemoval(undefined); setConfirmLeave(false); setCopied(false);setCopyError("");
    setSelected(w.id); setError(""); setInvitationLink(""); setNotice(""); setRename(w.name);
    const url = new URL(location.href); url.searchParams.set("workspace", w.id); if (!keepFinding) url.searchParams.delete("finding"); history.replaceState(null, "", url);
  }, [account]);

  useEffect(() => {
    // Invitation secrets stay out of subsequent URLs, referrers and persistent browser storage.
    const url = new URL(location.href); url.searchParams.delete("invite"); if(new URLSearchParams(url.hash.slice(1)).has("reset"))url.hash=""; history.replaceState(null, "", url);
    const controller = new AbortController();
    const expired = () => { setPortalSession(undefined); setAccount(undefined); setSelected(""); setWorkspaces([]); setError("Your session ended. Sign in again."); };
    const accountEnded = (event: Event) => { expired();setError("");setAuthNotice((event as CustomEvent<string>).detail);setEmail("");setName("");setInvite("");setRegister(false);setViewNamespace();const url=new URL(location.href);url.searchParams.delete("workspace");url.searchParams.delete("finding");history.replaceState(null,"",url); };
    window.addEventListener("sentinel-account-ended",accountEnded);
    window.addEventListener("sentinel-session-expired", expired);
    portalRequest<Account>("/api/portal/me", undefined, controller.signal).then(a => { if (!controller.signal.aborted) setAccount(a); }).catch(() => {}).finally(() => { if (!controller.signal.aborted) setChecking(false); });
    return () => { controller.abort(); pendingAction.current?.abort(); window.removeEventListener("sentinel-session-expired", expired);window.removeEventListener("sentinel-account-ended",accountEnded); };
  }, []);
  useEffect(() => {
    if (!account) return;
    const controller = new AbortController();
    setPortalSession({ ...account, workspace: "", role: "" });
    portalRequest<Workspace[]>("/api/portal/workspaces", undefined, controller.signal).then(async list => {
      if (controller.signal.aborted) return;
      const ownWorkspace=list.find(w=>w.role==="owner");
      if(window.sentinelDesktop && ownWorkspace){
        setLocalCollector("Connecting this computer’s collector…");
        try{
          await window.sentinelDesktop.connect();
          if(controller.signal.aborted)return;
          setLocalCollector("");
        }catch(error){if(!controller.signal.aborted)setLocalCollector(error instanceof Error?error.message.replace(/^Error invoking remote method '[^']+': Error: /,""):"The local collector could not connect.");}
      }
      // Initial desktop provisioning is automatic and targets an owned workspace,
      // never the invited workspace in a URL. Later launches use the saved pairing.
      if (!window.sentinelDesktop && account.desktopMode) {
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
    }).catch(e => { if (!controller.signal.aborted) setError(String(e.message)); }).finally(()=>{if(!controller.signal.aborted)setWorkspaceLoading(false);});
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

  useEffect(()=>{
    if(!manage || workspace?.role!=="owner") return;
    const controller=new AbortController();
    portalRequest<AccessList>("/api/portal/access",undefined,controller.signal).then(value=>{if(!controller.signal.aborted)setAccess({members:value.members||[],invitations:value.invitations||[]});}).catch(e=>{if(!controller.signal.aborted)setError(e.message);});
    return()=>controller.abort();
  },[manage,selected,workspace?.role,accessVersion]);
  async function login(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    // Password managers can fill inputs without dispatching React change events.
    // Read the native form before state updates so displayed credentials are used.
    const fields = new FormData(e.currentTarget);
    const credentials = { email: String(fields.get("email") || ""), password: String(fields.get("password") || "") };
    setBusy(true); setError("");setAuthNotice("");
    try {
      const a = await portalRequest<Account>(`/api/portal/${register ? "register" : "login"}`, { ...credentials, ...(register ? { name: String(fields.get("name") || ""), ...(invite ? { invitation: invitationToken(invite) } : {}) } : {}) });
      setWorkspaceLoading(true);setPortalSession({ ...a, workspace: "", role: "" }); setAccount(a);
      // Registration with an invitation accepts it atomically; existing users accept after login.
      if (register && invite) { setInvite(""); const url = new URL(location.href); url.searchParams.delete("workspace"); history.replaceState(null, "", url); }
    } catch (e) { setError((e as Error).message); } finally { setBusy(false); }
  }
  async function action(path: string, data: unknown) {
    pendingAction.current?.abort();
    const controller = new AbortController(); pendingAction.current = controller;
    setBusy(true); setError(""); setNotice("");
    try {
      const result = await portalRequest<{ workspace?: string; token?: string; invitationURL?: string; emailState?: string; emailError?: string }>(`/api/portal/${path}`, data, controller.signal);
      if (controller.signal.aborted) return;
      if (result.token) { const url = new URL(location.origin + location.pathname); url.searchParams.set("invite", result.token); setInvitationLink(result.invitationURL || url.toString()); setCopied(false);setCopyError(""); }
      const list = await portalRequest<Workspace[]>("/api/portal/workspaces", undefined, controller.signal);
      if (controller.signal.aborted) return;
      setWorkspaces(list); setAccessVersion(v=>v+1); setConfirmRemoval(undefined);
      setNotice(path === "invite" ? "Invitation ready. Share it privately; it expires in 48 hours and can be accepted once." : path === "revoke-invite" ? "Invitation link revoked." : path === "revoke" ? "Investigator access and pending invitations revoked." : path === "accept" ? "Invitation accepted. Select the clinic workspace below." : "Workspace updated.");
      if (result.emailState === "queued") setNotice("Invitation created and email queued to the technician account address. Check Email delivery history in Settings for the actual sending result. Access starts only after acceptance.");
      if (result.emailState === "not_queued") setError(`Invitation link created, but email was not queued: ${result.emailError || "Check sender settings"}. You can still share the private link.`);
      if (path === "accept") { setInvite(""); const added = list.find(w=>!workspaces.some(old=>old.id===w.id)); if(added) { select(added); setNotice("Invitation accepted. You are now viewing the shared workspace."); } }
    } catch (e) { if (!controller.signal.aborted) setError((e as Error).message); } finally { if (!controller.signal.aborted) setBusy(false); }
  }
  async function copyInvitation() {
    if(copying)return;
    setCopying(true);setCopied(false);setCopyError("");
    try {
      if(window.sentinelDesktop?.copyInvitation){
        const result=await window.sentinelDesktop.copyInvitation(invitationLink);
        if(!result.ok)throw new Error("Copy failed");
      }else{
        if(!navigator.clipboard?.writeText)throw new Error("Clipboard unavailable");
        await navigator.clipboard.writeText(invitationLink);
      }
      setCopied(true);
    }catch{
      invitationField.current?.focus();invitationField.current?.select();
      setCopyError("Could not copy automatically. The link is selected; press Ctrl+C to copy it.");
    }finally{setCopying(false);}
  }
  async function leaveWorkspace() {
    if (!workspace || workspace.role !== "investigator") return;
    pendingAction.current?.abort();
    const controller = new AbortController(); pendingAction.current = controller;
    setBusy(true); setError(""); setNotice("");
    try {
      await portalRequest("/api/portal/leave", {}, controller.signal);
      if (controller.signal.aborted) return;
      const remaining = workspaces.filter(w => w.id !== workspace.id);
      setWorkspaces(remaining);
      select(remaining.find(w => w.role === "owner") || remaining[0]);
      setManage(false); setConfirmLeave(false);
      setNotice(`You left ${workspace.name}. Your own network is still available.`);
    } catch (e) { if (!controller.signal.aborted) setError((e as Error).message); }
    finally { if (!controller.signal.aborted) setBusy(false); }
  }
  function closeAccess() { setConfirmLeave(false); setManage(false); setInvite(""); setError(""); setNotice(""); }
  async function logout() {
    pendingAction.current?.abort();
    setBusy(true);
    try { await portalRequest("/api/portal/logout", {}); setPortalSession(undefined); setAccount(undefined); setSelected(""); setWorkspaces([]); setViewNamespace(); const url = new URL(location.href); url.searchParams.delete("workspace"); history.replaceState(null, "", url); }
    catch (e) { setError((e as Error).message); } finally { setBusy(false); }
  }
  function closeRecovery(message?: string) {
    setResetToken("");setForgot(false);setError("");setRegister(false);
    if(message){setPortalSession(undefined);setAccount(undefined);setSelected("");setWorkspaces([]);setViewNamespace();setAuthNotice(message);}
  }
  if(resetToken || forgot) return <PasswordRecovery token={resetToken} initialEmail={email} onBack={closeRecovery}/>;
  if (checking) return <LoadingScreen initial/>;
  if (account && workspaceLoading) return <LoadingScreen local={!!window.sentinelDesktop}/>;
  if (!account) return <main className="portal-login"><form key={register ? "register" : "login"} onSubmit={e => void login(e)} className="portal-card">
    <span className="portal-brand"><SentinelLogo className="portal-auth-logo"/>SENTINEL</span>
    {demo && <p>Clinic demo: sign in as john@clinic.com (John Manager) or tech@clinic.test (Bob IT). Open .sentinel/demo/portal/demo-accounts.json on the host computer for the initial demo passwords. If you changed a password, use your new one. These accounts are separate from real capture.</p>}<h1>{register ? "Create your account" : "Sign in"}</h1>
    <p>Access your network and workspaces you have been invited to.</p>
    {authNotice && <p role="status">{authNotice}</p>}
    <InvitationPreview value={invite}/>
    {register && <label>Your name<input name="name" required maxLength={120} autoComplete="name" defaultValue={name} onChange={e => setName(e.target.value)}/></label>}
    <label>Email<input name="email" autoFocus required type="email" autoComplete="username" defaultValue={email} onChange={e => setEmail(e.target.value)}/></label>
    <label>Password<input name="password" required type="password" minLength={register ? 12 : undefined} maxLength={1024} autoComplete={register ? "new-password" : "current-password"}/></label>
    {register && <><small>Use at least 12 characters for your password.</small>{invite && <button type="button" onClick={()=>{setInvite("");setError("");}}>Create account without invitation</button>}</>}
    {error && <p role="alert">{error}</p>}<button disabled={busy}>{busy ? "Please wait…" : register ? "Create account" : "Sign in"}</button>
    <button type="button" onClick={() => { setRegister(!register); setError(""); }}>{register ? "I already have an account" : "Create an account"}</button>
    {!register && <button type="button" onClick={e=>{const field=e.currentTarget.form?.elements.namedItem("email");if(field instanceof HTMLInputElement)setEmail(field.value);setForgot(true);setError("");}}>Forgot password?</button>}
    {window.sentinelDesktop && <button type="button" onClick={()=>{void window.sentinelDesktop?.guest().catch(failure=>setError(failure.message));}}>Continue as guest</button>}
  </form></main>;
  return <>
  <section className="portal-toolbar" aria-label="Account and workspace">
    <div><strong>{account.user.name}</strong><small>{account.user.email}</small></div>
    <label>Workspace<select value={selected} onChange={e => select(workspaces.find(w => w.id === e.target.value))}><option value="" disabled>Select workspace</option>{workspaces.map(w => <option key={w.id} value={w.id}>{w.name} — {w.role === "owner" ? "Owner" : "Investigator"}</option>)}</select></label>
    <span>{portalReachable ? workspace?.collectionStatus : "Cannot reach Sentinel portal · displayed data is stale"}</span><button aria-haspopup="dialog" aria-expanded={manage || !!invite} onClick={() => setManage(!manage)}>Workspace access</button><button disabled={busy || !portalReachable} onClick={() => void logout()}>Sign out</button>
  </section>
  {window.sentinelDesktop && localCollector && <div className="portal-feedback" role="status">{localCollector}</div>}
  {!portalReachable && <p role="alert" className="portal-management">Cannot reach Sentinel portal. Displayed history is stale; changes cannot be saved until the connection resumes.</p>}
  {!manage && !invite && (error || notice) && <div className="portal-feedback">{error && <p role="alert">{error}</p>}{notice && <p role="status">{notice}</p>}</div>}
  {(manage || invite) && <WorkspaceAccessDialog onClose={closeAccess}>{requestClose => <>
    <header className="access-heading access-dialog-heading"><div><h2 id="workspace-access-title">Workspace access</h2><p>{workspace?.name} · {workspace?.role === "owner" ? "Share this workspace and manage who can investigate." : "Review shared evidence and add investigation notes."}</p></div><button type="button" onClick={requestClose}>Close</button></header>
    <fieldset className="portal-management" disabled={!portalReachable}>
    {error && <p role="alert">{error}</p>}{notice && <p role="status">{notice}</p>}
    <div className="access-shell">
      {manage && workspace?.role === "owner" && <>
        <section className="access-card"><h3>Invite someone to investigate</h3><p>Investigators can view live evidence, add comments and record outcomes. They cannot manage workspace access.</p>
          <div className="access-method" role="group" aria-label="Invitation method"><button aria-pressed={shareMode==="link"} onClick={()=>{setShareMode("link");setInvitationLink("");}}>By link</button><button aria-pressed={shareMode==="email"} onClick={()=>{setShareMode("email");setInvitationLink("");}}>By email</button></div>
          {shareMode==="link" ? <div><p>No email needed. Only share this private, single-use link with the person you want to invite. Whoever accepts it first receives investigator access. Expires in 48 hours.</p><button className="access-primary" disabled={busy} onClick={()=>void action("invite",{})}>Generate link</button></div> : <form onSubmit={e=>{e.preventDefault();void action("invite",{email:recipient,sendEmail:true});}}><label>Recipient’s account email<input aria-label="Recipient’s account email" required type="email" value={recipient} onChange={e=>setRecipient(e.target.value)} placeholder="name@business.com"/><small>Only this account can accept. The invitation will be emailed to this address.</small></label><button className="access-primary" disabled={busy || !recipient}>Send invitation email</button></form>}
          {invitationLink && <div className="access-link-result"><label>Private invitation link<textarea ref={invitationField} readOnly value={invitationLink} rows={2}/></label><button disabled={busy||copying} onClick={()=>void copyInvitation()}>{copying?"Copying…":copied?"Copied":"Copy link"}</button>{copyError&&<p role="alert">{copyError}</p>}<small role={copied?"status":undefined}>{copied?"Invitation link copied. Share it privately with the person you want to invite.":"Share this link privately with the person you want to invite."}</small></div>}
        </section>
        <section className="access-card"><h3>People with access</h3>{access.members.map(person=><div className="access-person" key={person.id}><div><strong>{person.name}</strong><small>{person.email}</small></div><span>{person.role==="owner" ? "Owner" : "Investigator"}</span>{person.role!=="owner" && <button disabled={busy} onClick={()=>setConfirmRemoval(person)}>Remove access</button>}</div>)}{!access.members.length && <p>No access details available.</p>}
          {confirmRemoval && <div role="group" aria-label="Confirm access removal"><p>Remove {confirmRemoval.email} from this workspace and revoke their pending invitations? Their own network stays available.</p><button disabled={busy} onClick={()=>void action("revoke",{email:confirmRemoval.email})}>Confirm removal</button><button onClick={()=>setConfirmRemoval(undefined)}>Cancel</button></div>}
        </section>
        <section className="access-card"><h3>Pending invitations</h3>{access.invitations.length ? access.invitations.map(item=><div className="access-person" key={item.id}><div><strong>{item.email || "Private invitation link"}</strong><small>{item.email ? "Only the named account can accept" : "First person to accept · one use"} · Expires {new Date((item.expires||0)*1000).toLocaleString()}</small></div><button disabled={busy} onClick={()=>{void action("revoke-invite",{id:item.id});setInvitationLink("");}}>Revoke link</button></div>) : <p>No active invitations.</p>}</section>
      </>}
      {(manage || invite) && <details className="access-card" open={invite ? true : undefined}><summary>Join another workspace</summary><p>Paste a private invitation you received. A workspace navigation link cannot grant access.</p><form onSubmit={e => { e.preventDefault(); void action("accept", { token: invitationToken(invite) }); }}><label>Accept a workspace invitation<input required value={invite} onChange={e => setInvite(e.target.value)}/></label><button disabled={busy || !invite}>Accept invitation</button></form><InvitationPreview value={invite}/></details>}
      {manage && workspace?.role === "owner" && <details className="access-card"><summary>Workspace settings</summary><form onSubmit={e=>{e.preventDefault();void action("rename",{name:rename});}}><label>Workspace name<input required maxLength={100} value={rename} onChange={e=>setRename(e.target.value)}/></label><button disabled={busy}>Save name</button></form></details>}
      {manage && workspace?.role === "investigator" && <section className="access-card"><h3>Leave workspace</h3><p>Remove {workspace.name} from your workspace list. The owner’s data and your saved investigation notes stay in the workspace.</p>{confirmLeave ? <div role="group" aria-label="Confirm leaving workspace"><p>You’ll lose access to this workspace. You’ll need an invitation to join again.</p><div className="access-actions"><button disabled={busy} onClick={()=>void leaveWorkspace()}>{busy ? "Leaving…" : "Confirm leave"}</button><button disabled={busy} onClick={()=>setConfirmLeave(false)}>Cancel</button></div></div> : <button disabled={busy} onClick={()=>setConfirmLeave(true)}>Leave workspace</button>}</section>}

    </div>
  </fieldset></>}</WorkspaceAccessDialog>}
  {workspace ? <fieldset className="portal-workspace" disabled={!portalReachable}><App key={`${account.user.id}:${selected}`} initialFindingId={new URLSearchParams(location.search).get("finding") || undefined} account={{ name: account.user.name, role: workspace.role, workspaceName: workspace.name, collectionStatus: portalReachable ? workspace.collectionStatus : "Portal unavailable · stale data" }}/></fieldset>: <main className="portal-management">Select a workspace you have access to.</main>}
  </>;
}

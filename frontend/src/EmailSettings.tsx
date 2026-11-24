import { useEffect, useRef, useState } from "react";
import { applyAuth } from "./api/client";
import { Panel } from "./ui";
import { portalSession } from "./portalSession";
import "./EmailSettings.css";

type Config = {
  host: string; port: number; transport: string; username: string; from: string; senderName: string;
  managerName: string; replyTo: string; networkName: string; baseURL: string;
  alerts: string[]; digests: string[]; audits: string[]; immediate: boolean; auditEnabled: boolean;
  minimum: string; cooldownMinutes: number; hourlyLimit: number; digestSchedule: string;
  auditSchedule: string; hourUTC: number; weekdayUTC: number; auditHours: number;
};
type Settings = { demoMail?: boolean; config: Config; senderReady: boolean; nextDigest: number; nextAudit: number; scheduleError?: string };
type Delivery = { id: string; kind: string; finding: string; state: string; recipients: string[]; subject: string; created: number; attempts: number; error: string };
type Outcome = { finding: string; risk: string; outcome: string; reason: string };
type ReportSend = {id?:string;state:string;recipient:string;start:string;end:string;message:string;includeInvitation:boolean;replyTo:string;from:string;error?:string};
async function request<T>(path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const res = await fetch(`/api/email/${path}`, applyAuth({ signal, ...(body === undefined ? {} : { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }) }));
  const value = await res.json();
  if (!res.ok) throw new Error(value.error || "Email request failed");
  // Go encodes unset recipient slices as null on a fresh or reset workspace.
  if (path === "settings" && body === undefined && value.config) {
    for (const field of ["alerts", "digests", "audits"]) {
      value.config[field] = value.config[field] ?? [];
    }
  }
  return value;
}
const localTime = (date: Date) => new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
const scheduled = (unix: number) => unix ? new Date(unix * 1000).toLocaleString() : "Off";
const emailAction: Record<string, string> = {
  queued: "Queued for sending",
  excluded_policy: "Skipped: severity too low",
  suppressed_cooldown: "Skipped: repeat alert",
  deferred: "Not sent automatically",
  historical: "Skipped: older finding",
};
function emailReason(value: Outcome) {
  if (value.outcome === "excluded_policy") return "This finding was below the minimum severity selected for automatic emails.";
  if (value.outcome === "historical") return "This finding already existed when email monitoring started. It was kept in Sentinel without sending an immediate email.";
  if (value.outcome === "suppressed_cooldown") return "A similar alert at the same severity was recently emailed. The cooldown prevents another immediate email.";
  if (value.outcome === "queued") return "Added to the sending queue. Expand Sent emails for the sending result.";
  if (value.reason.startsWith("Hourly email limit")) return "The hourly email limit was reached. This finding can appear in the next scheduled digest if digests are enabled.";
  if (value.reason.startsWith("Historical evidence")) return "The supporting traffic was too old to send as a new live alert.";
  if (value.reason.startsWith("Collector is not")) return "Live collection was unavailable when this finding was checked. It can appear in an enabled digest.";
  return value.reason;
}
function findingLabel(id: string) {
  if (id.startsWith("new-destination-")) return "New destination";
  if (id.startsWith("new-device-")) return "New device";
  if (id.startsWith("volume-spike-")) return "Traffic spike";
  if (id.startsWith("off-hours-")) return "Unusual activity time";
  return "View finding";
}

function usesWorkInbox(c: Config) {
  return c.alerts.every(v => v === c.replyTo) && c.digests.every(v => v === c.replyTo);
}
function draft(c: Config, networkName?: string): Config {
  const morning = new Date(); morning.setHours(9, 0, 0, 0); morning.setDate(morning.getDate() + (1 - morning.getDay() + 7) % 7);
  return { ...c, ...(!c.replyTo ? { hourUTC: morning.getUTCHours(), weekdayUTC: morning.getUTCDay() } : {}),
    managerName: c.managerName || portalSession()?.user.name || "", networkName: c.networkName || networkName || "",
    ...(usesWorkInbox(c) && c.replyTo ? { alerts: [c.replyTo], digests: [c.replyTo] } : {}) };
}
function deliveryTime(c: Config, frequency: string) {
  if (frequency === "off") return "Off";
  const now = new Date(), next = new Date(); next.setUTCHours(c.hourUTC, 0, 0, 0);
  if (frequency === "weekly") next.setUTCDate(next.getUTCDate() + (c.weekdayUTC - next.getUTCDay() + 7) % 7);
  if (next <= now) next.setUTCDate(next.getUTCDate() + (frequency === "weekly" ? 7 : 1));
  return next.toLocaleString(undefined, { weekday: "short", hour: "numeric", minute: "2-digit", timeZoneName: "short" });
}

export default function EmailSettings({ networkName }: { networkName?: string } = {}) {
  const [settings, setSettings] = useState<Settings>();
  const [config, setConfig] = useState<Config>();
  const [workInbox, setWorkInbox] = useState(true);
  const [setupOpen, setSetupOpen] = useState(true);
  const [preview,setPreview]=useState<{subject:string;to:string;text:string;attachments:string[]}>();
  const [history, setHistory] = useState<Delivery[]>([]);
  const [outcomes, setOutcomes] = useState<Outcome[]>([]);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [recipient, setRecipient] = useState("");
  const [range, setRange] = useState("24h");
  const [start, setStart] = useState(() => localTime(new Date(Date.now() - 86400000)));
  const [end, setEnd] = useState(() => localTime(new Date()));
  const [message, setMessage] = useState("");
  const [includeInvite, setIncludeInvite] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const [auditKey, setAuditKey] = useState("");
  const [report,setReport]=useState<ReportSend>();
  const [resetEmail, setResetEmail] = useState(false);
  const controller = useRef<AbortController | null>(null);
  useEffect(() => {
    const current = new AbortController(); controller.current = current;
    const refresh = () => Promise.all([
      request<Delivery[]>("history", undefined, current.signal), request<Outcome[]>("outcomes", undefined, current.signal),
      request<Settings>("settings", undefined, current.signal),
    ]).then(([h, o, saved]) => { if (!current.signal.aborted) { setHistory(h); setOutcomes(o); setSettings(saved); } });
    request<Settings>("settings", undefined, current.signal).then(saved => {
      if (!current.signal.aborted) {
        const next = draft(saved.config, networkName);
        setSettings(saved); setConfig(next); setRecipient(saved.config.audits[0] || "");
        setWorkInbox(usesWorkInbox(saved.config));
        setSetupOpen(!saved.config.replyTo);
      }
    }).catch(e => { if (!current.signal.aborted) setError(e.message); });
    void refresh().catch(e => { if (!current.signal.aborted) setError(e.message); });
    const timer = window.setInterval(() => { void refresh().catch(e => { if (!current.signal.aborted) setError(e.message); }); }, 7000);
    return () => { current.abort(); clearInterval(timer); };
  }, [networkName]);
  if (!config) return <Panel title="Email alerts & IT reports"><p>{error || "Loading email settings..."}</p></Panel>;
  const ready = !!settings?.config.replyTo;
  const senderReady = !!settings?.senderReady;
  const auditReady = senderReady && ready && !!settings?.config.auditEnabled && !!settings?.config.audits.length;
  const reportState=history.find(item=>item.id===report?.id)?.state||report?.state;
  const reportTerminal=!!reportState&&['accepted','simulated','failed','uncertain','cancelled','canceled'].includes(reportState);
  const reportButton=reportState==='submitting'?(settings?.demoMail?'Creating preview…':'Sending report…'):reportState==='simulated'?'Report preview ready':reportState==='accepted'?'Report sent':reportState==='queued'?(settings?.demoMail?'Preparing preview…':'Queued for IT'):reportState==='retry'?'Retrying delivery…':reportState==='failed'?'Delivery failed':reportState==='uncertain'?'Delivery unconfirmed':reportState==='cancelled'||reportState==='canceled'?'Delivery cancelled':reportState==='request_failed'?'Try sending again':reportState?'Sending report…':settings?.demoMail?'Create report preview':'Send report to IT';
  function change<K extends keyof Config>(key: K, value: Config[K]) {
    if (!config) return;
    const next = { ...config, [key]: value };
    if (key === "auditEnabled" && !value) next.auditSchedule = "off";
    if (key === "replyTo" && workInbox) next.alerts = next.digests = value ? [String(value)] : [];
    setConfig(next); setDirty(true); setConfirm(false); setNotice("");
  }
  async function save(e: React.FormEvent) {
    e.preventDefault(); if (!config) return;
    if (!config.managerName || !config.networkName) { setError("Enter the manager and clinic names under ‘Names shown in emails’."); return; }
    if (config.auditEnabled && !config.audits.length) { setError("Add an IT support email, or turn off reports to IT."); return; }
    if ((config.immediate && !config.alerts.length) || (config.digestSchedule !== "off" && !config.digests.length)) { setError("Choose your work inbox or add recipients in advanced delivery options."); return; }
    setBusy(true); setError(""); setNotice("");
    try {
      const preferences = Object.fromEntries(Object.entries(config).filter(([key]) => !["host", "port", "transport", "username", "from", "senderName"].includes(key)));
      await request("settings", { config: { ...preferences, alerts: config.alerts.filter(Boolean), digests: config.digests.filter(Boolean), audits: config.audits.filter(Boolean) } }, controller.current?.signal);
      const saved = await request<Settings>("settings", undefined, controller.current?.signal);
      if (!controller.current?.signal.aborted) {
        setSettings(saved); setConfig(draft(saved.config, networkName));
        setRecipient(saved.config.audits[0] || ""); setDirty(false); setNotice("Email settings saved. Send a test email to check your inbox.");
      }
    } catch (e) { if (!controller.current?.signal.aborted) setError((e as Error).message); }
    finally { if (!controller.current?.signal.aborted) setBusy(false); }
  }
  async function send(kind: "test" | "audit") {
    if(busy||(kind==='audit'&&report&&report.state!=='request_failed'))return;
    const snapshot=kind==='audit'?(report||{state:'submitting',recipient,start:new Date(start).toISOString(),end:new Date(end).toISOString(),message,includeInvitation:includeInvite,replyTo:settings?.config.replyTo||'',from:settings?.config.from||''}):undefined;
    if(snapshot)setReport({...snapshot,state:'submitting',error:undefined});
    setBusy(true); setError(""); setNotice("");
    try {
      const result=await request<{ id: string;state?:string }>(kind, !snapshot ? { key: crypto.randomUUID() } : { key: auditKey, recipient:snapshot.recipient, start:snapshot.start, end:snapshot.end, message:snapshot.message, includeInvitation:snapshot.includeInvitation }, controller.current?.signal);
      if (!controller.current?.signal.aborted) {
        if(snapshot)setReport({...snapshot,id:result.id,state:result.state||'queued'});
        else setNotice(settings?.demoMail?"Demo preview queued. Open it in Demo outbox below. No email will be sent.":"Test email queued. Check your work inbox and the email activity below.");
        // Queue acceptance and history refresh are separate: a failed refresh must
        // never turn an accepted request into an invitation to send a duplicate.
        void request<Delivery[]>("history",undefined,controller.current?.signal).then(value=>{if(!controller.current?.signal.aborted)setHistory(value);}).catch(()=>{});
      }
    } catch (e) { if (!controller.current?.signal.aborted) {if(snapshot)setReport({...snapshot,state:'request_failed',error:(e as Error).message});else setError((e as Error).message);} }
    finally { if (!controller.current?.signal.aborted) setBusy(false); }
  }
  function reviewReport() {
    setReport(undefined);
    if (range !== "custom") { const until = new Date(); setEnd(until.toISOString()); setStart(new Date(until.getTime() - (range === "7d" ? 7 : 1) * 86400000).toISOString()); }
    setAuditKey(crypto.randomUUID()); setConfirm(true);
  }
  async function resetSettings() {
    setBusy(true); setError(""); setNotice("");
    try {
      await request("settings/reset", { confirmation: "RESET EMAIL SETTINGS" }, controller.current?.signal);
      const saved = await request<Settings>("settings", undefined, controller.current?.signal);
      if (!controller.current?.signal.aborted) {
        setConfig(draft(saved.config, networkName)); setSettings(saved); setWorkInbox(true); setSetupOpen(true);
        setRecipient(""); setMessage(""); setIncludeInvite(false); setConfirm(false); setAuditKey(""); setDirty(false); setResetEmail(false);
        setNotice("Email settings cleared for this workspace. Automatic emails are off. Accounts and network data were kept.");
      }
    } catch (e) { if (!controller.current?.signal.aborted) setError((e as Error).message); }
    finally { if (!controller.current?.signal.aborted) setBusy(false); }
  }
  const text = (key: keyof Config, label: string, type = "text", required = false) => <label className="email-field">{label}<input type={type} required={required} value={String(config[key] ?? "")} onChange={e => change(key, (type === "number" ? Number(e.target.value) : e.target.value) as never)} /></label>;
  const recipients = (key: "alerts" | "digests" | "audits", label: string) => <label className="email-field">{label}<input aria-label={label} inputMode="email" placeholder="name@business.com" value={config[key].join(", ")} onChange={e => change(key, e.target.value.split(",").map(s => s.trim()))} onBlur={() => { if (config[key].some(v => !v)) change(key, config[key].filter(Boolean)); }} /><small>For more than one inbox, separate addresses with commas.</small></label>;
  const choice = (id: string, title: string, description: string, checked: boolean, onChange: (checked: boolean) => void) => <label className="email-choice" htmlFor={id}><input id={id} type="checkbox" aria-labelledby={`${id}-label`} aria-describedby={`${id}-help`} checked={checked} onChange={e => onChange(e.target.checked)} /><span><strong id={`${id}-label`}>{title}</strong><small id={`${id}-help`}>{description}</small></span></label>;
  return <section className="email-settings" aria-label="Workspace email delivery">
    <div id="email-setup"><Panel title="Email alerts & IT reports">
      <div className="email-intro"><p>Manage notifications and send reports to IT.</p><span className={`email-setup-status ${dirty ? "pending" : ready ? "ready" : "pending"}`}>{dirty ? "Unsaved changes" : ready ? "Settings saved" : "Setup needed"}</span></div>
      {error && <p role="alert" className="notice error">{error}</p>}{notice && <p role="status" className="email-notice">{notice}</p>}
      {settings?.demoMail && <p className="notice" role="status"><strong>Demo email previews</strong>. No real emails are sent, including invitations and password resets. View report previews in Email activity. Reset email files are available only on the server computer in its demo-mail folder.</p>}
      <p className="email-caption">Automated sender: <strong>{settings?.config.from || "Not configured"}</strong>.</p>
      {!senderReady && <p role="alert" className="notice">Email delivery needs service operator setup. You can save your preferences now.</p>}
      {settings?.scheduleError && <p role="alert">{settings.scheduleError}</p>}
      <details className="email-setup-details" open={setupOpen} onToggle={e => setSetupOpen(e.currentTarget.open)}>
        <summary>{ready ? "Edit email setup" : "Set up email"}<small>{ready ? "Recipients and notification preferences" : "Your work inbox, IT’s email, and notification preferences"}</small></summary>
        <form onSubmit={save}><fieldset disabled={busy} className="email-form-body">
          <section className="email-step" aria-labelledby="email-step-2"><div className="email-step-heading"><span>1</span><div><h3 id="email-step-2">Choose who receives email</h3><p>{workInbox ? "Your work inbox receives alerts and replies from IT." : "IT replies arrive in your work inbox. Alerts use the separate addresses in advanced delivery options."}</p></div></div>
            <div className="email-grid">{text("replyTo", "Your work email", "email", true)}{recipients("audits", "IT support email")}</div>
            <details className="email-advanced" open={!config.managerName || !config.networkName ? true : undefined}><summary>Names shown in emails</summary><div className="email-grid">{text("managerName", "Manager name")}{text("networkName", "Clinic or business name")}</div></details>
          </section>
          <section className="email-step" aria-labelledby="email-step-3"><div className="email-step-heading"><span>2</span><div><h3 id="email-step-3">Choose what to send</h3><p>These choices take effect when you save. You can change them at any time.</p></div></div>
            {choice("email-immediate", "Email me important alerts", "Send new qualifying findings to your alert inbox. Repeated alerts are limited to reduce duplicate emails.", config.immediate, v => change("immediate", v))}
            {config.immediate && <div className="email-choice-options"><label className="email-field">Which findings?<select value={config.minimum} onChange={e => change("minimum", e.target.value)}><option value="high">High and critical — recommended</option><option value="critical">Critical only</option><option value="medium">Medium and higher</option><option value="low">All findings</option></select></label></div>}
            {choice("email-summary", "Send me a regular summary", "Combine findings into one scheduled email instead of checking every alert individually.", config.digestSchedule !== "off", v => change("digestSchedule", v ? "daily" : "off"))}
            {config.digestSchedule !== "off" && <div className="email-choice-options"><label className="email-field">Summary frequency<select value={config.digestSchedule} onChange={e => change("digestSchedule", e.target.value)}><option value="daily">Every day</option><option value="weekly">Every week</option></select></label><small>Next delivery: {deliveryTime(config, config.digestSchedule)} (your time). IT can change the delivery time below.</small></div>}
            {choice("email-audit", "Let me email reports to IT", "Use the report form below to ask IT for help. IT receives a report only when you send it, unless you add a schedule below.", config.auditEnabled, v => change("auditEnabled", v))}
            <details className="email-advanced"><summary>Advanced delivery options — for IT</summary>
              {choice("email-work-inbox", "Use my work email for alerts and summaries", "Turn this off to send alerts or summaries to different people.", workInbox, v => { setWorkInbox(v); if (v) { setConfig({ ...config, alerts: config.replyTo ? [config.replyTo] : [], digests: config.replyTo ? [config.replyTo] : [] }); setDirty(true); setConfirm(false); } })}
              {!workInbox && <div className="email-grid">{recipients("alerts", "Alert recipients")}{recipients("digests", "Summary recipients")}</div>}
              <div className="email-grid">{text("cooldownMinutes", "Wait between similar alerts (minutes)", "number")}{text("hourlyLimit", "Maximum alert emails per hour", "number")}
                <label className="email-field">Scheduled reports to IT<select disabled={!config.auditEnabled} value={config.auditSchedule} onChange={e => change("auditSchedule", e.target.value)}><option value="off">Off — send reports manually</option><option value="daily">Daily</option><option value="weekly">Weekly</option></select></label>
                {text("auditHours", "Hours included in scheduled reports", "number")}{text("hourUTC", "Delivery hour (0–23, UTC)", "number")}
                <label className="email-field">Weekly delivery day (UTC)<select value={config.weekdayUTC} onChange={e => change("weekdayUTC", Number(e.target.value))}>{["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"].map((v, i) => <option key={v} value={i}>{v}</option>)}</select></label>
                {text("baseURL", "Sentinel link used in emails", "url")}
              </div><p>Use real mailboxes for recipients. Demo sign-in addresses are not email inboxes. Live Sentinel links still require access to the clinic’s network and a separate workspace invitation.</p>
            </details>
          </section>
          <div className="email-save-bar"><button type="submit" className="email-primary">{busy ? "Saving..." : "Save email settings"}</button><small>{dirty ? "Save your changes before sending email." : ready ? "Settings are saved for this workspace." : "Save once to finish email setup."}</small></div>
        </fieldset></form>
      </details>
      <div className="email-test-bar"><div><strong>Check it works</strong><p>{settings?.demoMail ? "Create a local preview, then open it in Email activity below." : ready ? `Send a test to ${settings?.config.replyTo}. Then check that inbox.` : "Save the setup above, then send a test to your work inbox."}</p></div><button disabled={busy || dirty || !ready || !senderReady} onClick={() => void send("test")}>{settings?.demoMail?"Create test preview":"Send test email"}</button></div>
      <details className="email-reset"><summary>Clear email setup</summary><p>Clear this workspace’s recipients and notification preferences. Sentinel’s sending account stays connected.</p><button type="button" disabled={busy} onClick={() => setResetEmail(true)}>Reset email settings...</button>
        {resetEmail && <div className="notice" role="group" aria-label="Confirm email settings reset"><p>Clear this workspace’s recipients and preferences, turn off automatic emails, and cancel emails still waiting to send? Sentinel’s sending account stays connected. Accounts, network data, and past delivery history stay. Submitted emails cannot be recalled.</p><button type="button" disabled={busy} onClick={() => void resetSettings()}>Confirm reset email settings</button>{" "}<button type="button" disabled={busy} onClick={() => setResetEmail(false)}>Cancel</button></div>}
      </details>
    </Panel></div>
    <Panel title="Ask IT to review a report">
      <p>{report ? "Delivery status updates automatically." : confirm ? "Check the details below, then send your report." : "Choose a period and tell IT what you need help with."}</p>
      {!auditReady && <p className="email-report-help">Add IT’s email and enable “Let me email reports to IT” in <a href="#email-setup">email setup above</a>.</p>}
      {dirty && <p className="email-report-help">Save your email changes above before sending a report.</p>}
      <div hidden={!auditReady && !report}>
      <div hidden={confirm || !!report} className="email-report-editor"><div className="email-grid"><label className="email-field">Send report to<select disabled={!auditReady || busy} value={recipient} onChange={e => { setRecipient(e.target.value); setConfirm(false); }}>{!(settings?.config.audits.length) && <option value="">Add IT’s email in setup</option>}{(settings?.config.audits || []).map(v => <option key={v}>{v}</option>)}</select></label>
        <label className="email-field">Include activity from<select value={range} onChange={e => { setRange(e.target.value); if (e.target.value === "custom") { setStart(localTime(new Date(start))); setEnd(localTime(new Date(end))); } setConfirm(false); }}><option value="24h">Last 24 hours</option><option value="7d">Last 7 days</option><option value="custom">Choose dates</option></select></label>
      </div>
      {range === "custom" && <div className="email-grid"><label className="email-field">Report start (your local time)<input type="datetime-local" value={start} onChange={e => { setStart(e.target.value); setConfirm(false); }}/></label><label className="email-field">Report end (your local time)<input type="datetime-local" value={end} onChange={e => { setEnd(e.target.value); setConfirm(false); }}/></label></div>}
      <label className="email-field">What would you like IT to check?<textarea placeholder="For example: Is this laptop’s new backup traffic expected?" maxLength={4000} value={message} onChange={e => { setMessage(e.target.value); setConfirm(false); }}/></label>
      {choice("report-invitation", "Include a workspace invitation", "Sentinel creates a private, single-use link and adds it to this email. Expires in 48 hours; the first person to accept receives investigator access.", includeInvite, v => { setIncludeInvite(v); setConfirm(false); })}
      </div>
      {!confirm && !report ? <button type="button" className="email-primary" disabled={busy || dirty || !auditReady || !recipient || (range === "custom" && (!start || !end || new Date(start) >= new Date(end)))} onClick={reviewReport}>Review report email</button> : <div className="email-confirmation" role="group" aria-label="Report email review">
        <h3>{settings?.demoMail?"Review demo report":report ? "Report to IT" : "Ready to send"}</h3><dl><dt>To IT</dt><dd>{report?.recipient ?? recipient}</dd><dt>Replies go to you</dt><dd>{report?.replyTo ?? settings?.config.replyTo}</dd><dt>Sent from</dt><dd>{report?.from ?? settings?.config.from}</dd><dt>Workspace invitation</dt><dd>{(report?.includeInvitation ?? includeInvite) ? "Included · Investigator access · Single use · Expires in 48 hours" : "Not included"}</dd><dt>Activity period</dt><dd>{new Date(report?.start ?? start).toLocaleString()} – {new Date(report?.end ?? end).toLocaleString()}</dd></dl>
        <p>Attachment: network report with saved findings and investigation notes.</p>
        {(report?.message ?? message) && <p className="email-handoff-preview">{report?.message ?? message}</p>}
        <div className="email-report-actions"><button type="button" className="email-primary email-send-report" data-delivery-state={reportState || 'ready'} aria-live="polite" disabled={busy || (!!report && reportState!=='request_failed')} onClick={() => void send("audit")}>{reportButton}</button>{!report && <button type="button" disabled={busy} onClick={() => setConfirm(false)}>Keep editing</button>}{(reportTerminal || reportState==='request_failed') && <button type="button" onClick={()=>{setReport(undefined);setConfirm(false);if(reportTerminal){setAuditKey('');setMessage('');setIncludeInvite(false);}}}>{reportState==='request_failed'?'Edit report':'Write another report'}</button>}</div>
        {report?.error && <p role="alert">{report.error}</p>}
        {reportState==='simulated' && <p className="email-caption">Demo preview saved. No email was sent. Open it in Email activity below.</p>}
        {reportState==='accepted' && <p className="email-caption">Accepted by the email provider. Inbox delivery is not confirmed.</p>}
        {reportState==='uncertain' && <p className="email-caption">Check IT’s inbox before sending again; the provider’s response could not be confirmed.</p>}
        {reportState==='failed' && <p className="email-caption">The report could not be sent. Check email settings before creating another report.</p>}
      </div>}
      <p className="email-caption">IT replies go to your work email. An included invitation must be accepted to access the workspace.</p>
      </div>
    </Panel>
    <Panel title="Email activity">
      {preview&&<section className="email-demo-preview" aria-label="Demo email preview"><h3>{preview.subject}</h3><p>To: {preview.to}. Simulated, not sent.</p><pre style={{whiteSpace:"pre-wrap",overflowWrap:"anywhere"}}>{preview.text}</pre>{preview.attachments.length>0&&<p>Included attachments: {preview.attachments.join(", ")}. Full message files are saved in the server demo-mail folder.</p>}<button onClick={()=>setPreview(undefined)}>Close preview</button></section>}
      <details className="email-activity"><summary>{settings?.demoMail?"Demo outbox":"Sent emails"} <span>{history.length}</span></summary><p>{settings?.demoMail?"Simulated messages stay in this demo. They are never submitted to an email provider.":"Accepted means the provider accepted the email. Inbox delivery is not confirmed. Check the inbox before retrying an uncertain delivery."}</p>
        {history.length ? <div className="table-wrap"><table><thead><tr><th>Requested</th><th>Message</th><th>To</th><th>Result</th><th>Details</th></tr></thead><tbody>{history.map(v => <tr key={v.id}><td>{new Date(v.created * 1000).toLocaleString()}</td><td>{v.kind === "audit" ? "IT report" : v.kind === "test" ? "Test email" : v.kind === "alert" ? "Finding alert" : v.kind === "invitation" ? "Invitation" : "Summary"}</td><td>{v.recipients.join(", ")}</td><td>{v.state === "simulated" ? "Simulated - not sent" : v.state === "accepted" ? "Accepted by provider" : v.state.replaceAll("_", " ")}</td><td>{v.error || v.subject}{settings?.demoMail&&v.state==="simulated"&&<button onClick={()=>{void request<{subject:string;to:string;text:string;attachments:string[]}>(`preview?id=${encodeURIComponent(v.id)}`).then(setPreview).catch(e=>setError(e.message));}}>View preview</button>}</td></tr>)}</tbody></table></div> : <p>No emails requested yet. Start with a test email above.</p>}
      </details>
      <details className="email-activity"><summary>Why some alerts weren’t emailed <span>{outcomes.length}</span></summary><p>All findings stay in Alerts. Email rules decide which ones need a separate message.</p><p>Automatic alerts: {settings?.config.immediate ? "On" : "Off"}. Next summary: {scheduled(settings?.nextDigest || 0)}. Next scheduled IT report: {scheduled(settings?.nextAudit || 0)}.</p>
        {outcomes.length ? <div className="table-wrap"><table><thead><tr><th>Finding</th><th>Severity</th><th>Email action</th><th>Why</th></tr></thead><tbody>{outcomes.map(v => <tr key={v.finding}><td><a title={v.finding} href={`/?workspace=${encodeURIComponent(portalSession()?.workspace || "")}&finding=${encodeURIComponent(v.finding)}`}>{findingLabel(v.finding)}</a></td><td>{v.risk}</td><td>{emailAction[v.outcome] || v.outcome.replaceAll("_", " ")}</td><td>{emailReason(v)}</td></tr>)}</tbody></table></div> : <p>{settings?.config.immediate ? "No new findings have been checked for email yet." : "Automatic alerts are off. Enable them in email setup if you want an email for new important findings."}</p>}
      </details>
    </Panel>
  </section>;
}

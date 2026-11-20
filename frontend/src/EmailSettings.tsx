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
type Settings = { config: Config; passwordSet: boolean; nextDigest: number; nextAudit: number; scheduleError?: string };
type Delivery = { id: string; kind: string; finding: string; state: string; recipients: string[]; subject: string; created: number; attempts: number; error: string };
type Outcome = { finding: string; risk: string; outcome: string; reason: string };
async function request<T>(path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const res = await fetch(`/api/email/${path}`, applyAuth({ signal, ...(body === undefined ? {} : { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }) }));
  const value = await res.json();
  if (!res.ok) throw new Error(value.error || "Email request failed");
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
  if (value.outcome === "queued") return "Added to the sending queue. See Email delivery history above for the sending result.";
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

export default function EmailSettings() {
  const [settings, setSettings] = useState<Settings>();
  const [config, setConfig] = useState<Config>();
  const [password, setPassword] = useState("");
  const [clearPassword, setClearPassword] = useState(false);
  const [history, setHistory] = useState<Delivery[]>([]);
  const [outcomes, setOutcomes] = useState<Outcome[]>([]);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [recipient, setRecipient] = useState("");
  const [start, setStart] = useState(() => localTime(new Date(Date.now() - 86400000)));
  const [end, setEnd] = useState(() => localTime(new Date()));
  const [message, setMessage] = useState("");
  const [confirm, setConfirm] = useState(false);
  const [auditKey, setAuditKey] = useState("");
  const controller = useRef<AbortController | null>(null);
  useEffect(() => {
    const current = new AbortController(); controller.current = current;
    const refresh = () => Promise.all([
      request<Delivery[]>("history", undefined, current.signal),
      request<Outcome[]>("outcomes", undefined, current.signal),
      request<Settings>("settings", undefined, current.signal),
    ]).then(([h, o, s]) => { if (!current.signal.aborted) { setHistory(h); setOutcomes(o); setSettings(s); } });
    request<Settings>("settings", undefined, current.signal).then(s => {
      if (!current.signal.aborted) { setSettings(s); setConfig(s.config); setRecipient(s.config.audits?.[0] || ""); }
    }).catch(e => { if (!current.signal.aborted) setError(e.message); });
    void refresh().catch(e => { if (!current.signal.aborted) setError(e.message); });
    const timer = window.setInterval(() => { void refresh().catch(e => { if (!current.signal.aborted) setError(e.message); }); }, 7000);
    return () => { current.abort(); clearInterval(timer); };
  }, []);
  if (!config) return <Panel title="Email delivery"><p>{error || "Loading workspace email settings..."}</p></Panel>;
  function change<K extends keyof Config>(key: K, value: Config[K]) { setConfig(c => c && ({ ...c, [key]: value })); setDirty(true); setConfirm(false); }
  async function save(e: React.FormEvent) {
    e.preventDefault(); setBusy(true); setError(""); setNotice("");
    try {
      await request("settings", { config, password, clearPassword }, controller.current?.signal);
      const saved = await request<Settings>("settings", undefined, controller.current?.signal);
      if (!controller.current?.signal.aborted) { setPassword(""); setClearPassword(false); setSettings(saved); setConfig(saved.config); setRecipient(saved.config.audits[0] || ""); setDirty(false); setNotice("Email settings saved. Enabled automatic channels now use these settings."); }
    } catch (e) { if (!controller.current?.signal.aborted) setError((e as Error).message); }
    finally { if (!controller.current?.signal.aborted) setBusy(false); }
  }
  async function send(kind: "test" | "audit") {
    setBusy(true); setError(""); setNotice("");
    try {
      const result = await request<{ id: string }>(kind, kind === "test" ? { key: crypto.randomUUID() } : { key: auditKey, recipient, start: new Date(start).toISOString(), end: new Date(end).toISOString(), message }, controller.current?.signal);
      if (!controller.current?.signal.aborted) { setNotice(`Email queued (${result.id}). Check the delivery history for the actual SMTP outcome.`); setConfirm(false); setHistory(await request<Delivery[]>("history", undefined, controller.current?.signal)); }
    } catch (e) { if (!controller.current?.signal.aborted) setError((e as Error).message); }
    finally { if (!controller.current?.signal.aborted) setBusy(false); }
  }
  const text = (key: keyof Config, label: string, type = "text") => <label>{label}<input type={type} value={String(config[key] ?? "")} onChange={e => change(key, (type === "number" ? Number(e.target.value) : e.target.value) as never)} /></label>;
  const recipients = (key: "alerts" | "digests" | "audits", label: string) => <label>{label}<input placeholder="Individual or team addresses, separated by commas" value={(config[key] || []).join(", ")} onChange={e => change(key, e.target.value.split(",").map(s => s.trim()))} onBlur={() => change(key, config[key].filter(Boolean))} /></label>;
  const schedule = (key: "digestSchedule" | "auditSchedule", label: string) => <label>{label}<select value={config[key]} onChange={e => change(key, e.target.value)}><option value="off">Off</option><option value="daily">Daily</option><option value="weekly">Weekly</option></select></label>;
  return <section className="email-settings" aria-label="Workspace email delivery">
    <Panel title="Email delivery & audit reports">
      <p>Sentinel sends from the configured sender. Replies go to the manager's Reply-To address through the recipient's email client. Sentinel does not receive email replies or grant workspace access by sending a report.</p>
      <p>Use real inboxes you control for delivery tests. Demo sign-in addresses such as tech@clinic.test do not provide an email inbox.</p>
      {error && <p role="alert" className="notice error">{error}</p>}{notice && <p role="status">{notice}</p>}
      {settings?.scheduleError && <p role="alert">{settings.scheduleError}</p>}
      <form onSubmit={save}><fieldset disabled={busy}><legend>Sender and recipients for this workspace</legend>
        <button type="button" onClick={() => { change("host", "smtp.gmail.com"); change("port", 587); change("transport", "starttls"); }}>Use Gmail SMTP settings</button>
        <p>For Gmail, enable 2-Step Verification and create an app password. Use the Gmail sender address as the SMTP username; the sender must be permitted by your provider.</p>
        <div className="email-grid">
          {text("host", "SMTP server")}{text("port", "SMTP port", "number")}
          <label>Encrypted transport<select value={config.transport} onChange={e => change("transport", e.target.value)}><option value="starttls">Required STARTTLS</option><option value="tls">Implicit TLS</option></select></label>
          {text("username", "SMTP username (blank only for a server permitting unauthenticated TLS delivery)")}
          <label>SMTP password / app password<input autoComplete="new-password" type="password" value={password} onChange={e => { setPassword(e.target.value); setDirty(true); }} placeholder={settings?.passwordSet ? "Saved securely; leave blank to keep" : "Not configured"}/></label>
          <label><input type="checkbox" checked={clearPassword} onChange={e => { setClearPassword(e.target.checked); setDirty(true); }}/>Remove saved SMTP password</label>
          {text("from", "From: Sentinel sender address", "email")}{text("senderName", "Sender display name")}
          {text("managerName", "Requesting manager name")}{text("replyTo", "Reply-To: manager work address", "email")}
          {text("networkName", "Monitored network display name")}{text("baseURL", "Portal URL reachable by recipients", "url")}
          {recipients("alerts", "Immediate-alert recipients")}{recipients("digests", "Finding-digest recipients")}{recipients("audits", "Audit recipients (IT inboxes)")}
        </div>
        <p>Use the LAN HTTPS URL for recipients on this LAN. Localhost works only on this computer. An invitation or email does not make the portal accessible from outside your network.</p>
        <div className="email-grid">
          <label><input type="checkbox" checked={config.immediate} onChange={e => change("immediate", e.target.checked)}/>Enable immediate finding emails</label>
          <label>Minimum email severity<select value={config.minimum} onChange={e => change("minimum", e.target.value)}>{["low", "medium", "high", "critical"].map(v => <option key={v}>{v}</option>)}</select></label>
          {text("cooldownMinutes", "Equivalent-event cooldown (minutes)", "number")}{text("hourlyLimit", "Maximum immediate emails per hour", "number")}
          {schedule("digestSchedule", "Finding digest schedule")}
          <label><input type="checkbox" checked={config.auditEnabled} onChange={e => change("auditEnabled", e.target.checked)}/>Enable audit email delivery</label>
          {schedule("auditSchedule", "Separate audit schedule")}{text("auditHours", "Scheduled audit lookback (hours)", "number")}
          {text("hourUTC", "Schedule hour (0-23, UTC)", "number")}
          <label>Weekly schedule day (UTC)<select value={config.weekdayUTC} onChange={e => change("weekdayUTC", Number(e.target.value))}>{["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"].map((v, i) => <option key={v} value={i}>{v}</option>)}</select></label>
        </div>
        <p>Rate-limited findings remain visible below and enter the next enabled digest. Digests also include lower-severity findings. Historical/catch-up evidence is not sent as fresh live activity.</p>
        <button type="submit">{busy ? "Working..." : "Save email settings"}</button>
      </fieldset></form>
      <p>Next finding digest: {scheduled(settings?.nextDigest || 0)}. Next scheduled audit: {scheduled(settings?.nextAudit || 0)}. Manual sends do not change these schedules.</p>
      <p>Test destination: {settings?.config.replyTo || "Save the manager's address first"}. From: {settings?.config.from || "Not configured"}.</p>
      <button disabled={busy || dirty || !settings?.config.from} onClick={() => void send("test")}>Send test email to manager</button>
      {dirty && <p>Save settings before sending a test or audit.</p>}
    </Panel>
    <Panel title="Send audit report">
      <fieldset disabled={busy || dirty || !settings?.config.auditEnabled}>
        <div className="email-grid">
          <label>IT audit recipient<select value={recipient} onChange={e => { setRecipient(e.target.value); setConfirm(false); }}>{(settings?.config.audits || []).map(v => <option key={v}>{v}</option>)}</select></label>
          <label>Report start (your local time)<input type="datetime-local" value={start} onChange={e => { setStart(e.target.value); setConfirm(false); }}/></label>
          <label>Report end (your local time)<input type="datetime-local" value={end} onChange={e => { setEnd(e.target.value); setConfirm(false); }}/></label>
        </div>
        <label>Question or handoff message for IT<textarea maxLength={4000} value={message} onChange={e => { setMessage(e.target.value); setConfirm(false); }} /></label>
        {!confirm ? <button type="button" disabled={!recipient || !start || !end || new Date(start) >= new Date(end)} onClick={() => { setAuditKey(crypto.randomUUID()); setConfirm(true); }}>Review audit email</button> : <div className="notice">
          <p>From: {settings?.config.from}<br/>To: {recipient}<br/>Reply-To: {settings?.config.replyTo}<br/>Requested by: {settings?.config.managerName}<br/>Period: {start} to {end} (your local time)</p>
          <p>Sentinel will generate and attach an HTML audit snapshot, including saved investigation history. IT replies manually through Gmail/Outlook; portal comments are saved separately.</p>
          <button type="button" onClick={() => void send("audit")}>Confirm and queue audit email</button>{" "}<button type="button" onClick={() => setConfirm(false)}>Cancel</button>
        </div>}
      </fieldset>
      {!settings?.config.auditEnabled && <p>Configure audit recipients and enable audit delivery above first.</p>}
    </Panel>
    <Panel title="Email delivery history">
      <p>Email is tracked separately from webhooks. Accepted means the SMTP server accepted the message, not that it reached the inbox or was read. Uncertain means inspect the mailbox before sending again.</p>
      <div className="table-wrap"><table><thead><tr><th>Queued</th><th>Type</th><th>To</th><th>Outcome</th><th>Attempts</th><th>Details</th></tr></thead><tbody>{history.map(v => <tr key={v.id}><td>{new Date(v.created * 1000).toLocaleString()}</td><td>{v.kind}</td><td>{v.recipients.join(", ")}</td><td>{v.state}</td><td>{v.attempts}</td><td>{v.error || v.subject}</td></tr>)}</tbody></table></div>
      {!history.length && <p>No email deliveries queued for this workspace.</p>}
    </Panel>
    <Panel title="Automatic alert emails">
      <p>See which findings were queued for email and why others were skipped. All findings remain available in Alerts. Check Email delivery history above to see whether a queued message was accepted or failed.</p>
      <p>Automatic emails: {settings?.config.immediate ? "On" : "Off"}. Minimum severity: {settings?.config.minimum || "Not configured"}. Showing the latest 100 recorded checks.</p>
      <div className="table-wrap"><table><thead><tr><th>Finding</th><th>Severity</th><th>Email action</th><th>Why</th></tr></thead><tbody>{outcomes.map(v => <tr key={v.finding}><td><a title={v.finding} href={`/?workspace=${encodeURIComponent(portalSession()?.workspace || "")}&finding=${encodeURIComponent(v.finding)}`}>{findingLabel(v.finding)}</a><small className="faint"> {v.finding.slice(-8)}</small></td><td>{v.risk}</td><td>{emailAction[v.outcome] || v.outcome.replaceAll("_", " ")}</td><td>{emailReason(v)}</td></tr>)}</tbody></table></div>
      {!outcomes.length && <p>{settings?.config.immediate ? "No findings have been checked for automatic email yet." : "Automatic alert emails are off. Enable immediate finding emails above and save to start checking findings."}</p>}
    </Panel>
  </section>;
}

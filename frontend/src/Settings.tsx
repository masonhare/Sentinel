import { useViewState } from "./viewState";
import { useState } from "react";
import type { ReactNode } from "react";
import { Badge, Icon } from "./ui";
import { getAuthToken, setAuthToken, sendTestAlert } from "./api";
import { DiagnosticsPanel } from "./DiagnosticsPanel";

const defaults = {
  network: "192.168.1.0/24",
  capture: "en0 · Ethernet",
  discover: true,
  window: "14 days — recommended",
  baseline: "Keep learning",
  adapt: true,
  sensitivity: 65,
  volume: "25 connections / 10 min",
  traffic: "3.0× baseline",
  suppress: true,
  ai: false,
  severity: "Medium severity",
  email: true,
  slack: true,
  webhook: false,
  retention: "90 days",
  privacy: "Metadata only",
  hash: true,
  dns: true,
  account: "alex@homeoffice.net",
};
type Preferences = typeof defaults;
const key = "sentinel-design-settings-v1";
function readSettings(): Preferences {
  try {
    const saved = JSON.parse(localStorage.getItem(key) || "{}");
    return {
      ...defaults,
      ...Object.fromEntries(
        Object.entries(defaults).map(([name, value]) => [
          name,
          typeof saved[name] === typeof value ? saved[name] : value,
        ]),
      ),
    };
  } catch {
    return { ...defaults };
  }
}
function SettingsCard({
  title,
  subtitle,
  icon,
  badge,
  children,
}: {
  title: string;
  subtitle: string;
  icon: string;
  badge?: string;
  children: ReactNode;
}) {
  return (
    <section className="settings-card">
      <header>
        <span className="settings-icon">
          <Icon name={icon} />
        </span>
        <div>
          <h2>{title}</h2>
          <p>{subtitle}</p>
        </div>
        {badge && <Badge tone="teal">{badge}</Badge>}
      </header>
      <div className="settings-body">{children}</div>
    </section>
  );
}
export default function Settings() {
  const [saved, setSaved] = useState(readSettings);
  const [draft, setDraft] = useViewState("settings.preview.draft", saved);
  const [message, setMessage] = useState("");
  const [tokenInput, setTokenInput] = useState(() => getAuthToken());
  const [hasToken, setHasToken] = useState(() => Boolean(getAuthToken()));
  const [tokenMessage, setTokenMessage] = useState("");
  const [testAlertLoading, setTestAlertLoading] = useState(false);
  const [testAlertFeedback, setTestAlertFeedback] = useState<{
    type: "success" | "error";
    message: string;
  } | null>(null);

  const dirty = Object.keys(defaults).filter(
    (k) => draft[k as keyof Preferences] !== saved[k as keyof Preferences],
  ).length;

  async function handleSendTestAlert() {
    setTestAlertLoading(true);
    setTestAlertFeedback(null);
    try {
      const res = await sendTestAlert();
      setTestAlertFeedback({
        type: "success",
        message: res.message || `Test alert sent successfully to ${res.sinks} sink(s).`,
      });
    } catch (err) {
      setTestAlertFeedback({
        type: "error",
        message: err instanceof Error ? err.message : "Failed to dispatch test alert",
      });
    } finally {
      setTestAlertLoading(false);
    }
  }

  function change<K extends keyof Preferences>(name: K, value: Preferences[K]) {
    setDraft((current) => ({ ...current, [name]: value }));
    setMessage("");
  }
  function toggle(name: keyof Preferences, title: string, description: string) {
    return (
      <label className="toggle-row">
        <span>
          <strong>{title}</strong>
          <small>{description}</small>
        </span>
        <input
          className="switch"
          type="checkbox"
          checked={Boolean(draft[name])}
          onChange={(e) => change(name, e.target.checked)}
        />
      </label>
    );
  }
  function check(name: keyof Preferences, title: string, description: string) {
    return (
      <label className="check-row">
        <input
          type="checkbox"
          checked={Boolean(draft[name])}
          onChange={(e) => change(name, e.target.checked)}
        />
        <span>
          <strong>{title}</strong>
          <small>{description}</small>
        </span>
      </label>
    );
  }
  function select(
    name: keyof Preferences,
    label: string,
    options: string[],
    note?: string,
  ) {
    return (
      <label className="field">
        {label}
        <select
          value={String(draft[name])}
          onChange={(e) => change(name, e.target.value)}
        >
          {options.map((o) => (
            <option key={o}>{o}</option>
          ))}
        </select>
        {note && <small>{note}</small>}\n      </label>
    );
  }
  function input(name: keyof Preferences, label: string, note?: string) {
    return (
      <label className="field">
        {label}
        <input
          value={String(draft[name])}
          onChange={(e) => change(name, e.target.value)}
        />
        {note && <small>{note}</small>}
      </label>
    );
  }
  return (
    <>
      <DiagnosticsPanel preview={true} />
      <div className="settings-layout">
        <div className="settings-column">
          <SettingsCard
            title="Discovery & network scope"
            subtitle="Define how Sentinel identifies subnets and observes local nodes."
            icon="search"
          >
            {input(
              "network",
              "Monitored network range",
              "CIDR notation. Only local broadcast or routed subnets.",
            )}
            {select("capture", "Capture interface", [
              "en0 · Ethernet",
              "en1 · Wi-Fi",
              "bridge0 · Virtual",
            ])}
            {toggle(
              "discover",
              "Background discovery",
              "Continuously resolve device names and ports",
            )}
          </SettingsCard>
          <SettingsCard
            title="Baseline & learning mode"
            subtitle="Parameters that define normal network activity for your devices."
            icon="analysis"
            badge="PREVIEW"
          >
            {select("window", "Initial learning window", [
              "7 days — minimal",
              "14 days — recommended",
              "30 days — thorough",
            ])}
            {select("baseline", "Ongoing baseline adaptation", [
              "Lock after learning window",
              "Keep learning",
              "Manual retraining only",
            ])}
            {toggle(
              "adapt",
              "Weekly seasonality",
              "Model weekend and weekday differences separately",
            )}
            <label className="field">
              <span>
                Sensitivity: <strong>{draft.sensitivity}%</strong>
              </span>
              <input
                type="range"
                min="20"
                max="95"
                value={draft.sensitivity}
                onChange={(e) => change("sensitivity", Number(e.target.value))}
              />
              <small>
                Higher sensitivity detects subtle changes but increases false
                positives.
              </small>
            </label>
          </SettingsCard>
          <SettingsCard
            title="Triage heuristics"
            subtitle="Tune thresholds for what gets surfaced as an anomalous event."
            icon="filter"
            badge="DRAFT"
          >
            {select("volume", "Volume spike threshold", [
              "10 connections / 10 min",
              "25 connections / 10 min",
              "50 connections / 10 min",
            ])}
            {select("traffic", "Relative bandwidth deviation", [
              "2.0× baseline",
              "3.0× baseline",
              "5.0× baseline",
            ])}
            {toggle(
              "suppress",
              "Cooldown repeat suppression",
              "Suppress identical alerts for 15 minutes after initial detection",
            )}
          </SettingsCard>
        </div>
        <div className="settings-column">
          <SettingsCard
            title="AI Explanations"
            subtitle="Drafting heuristics, models, and fallback behavior."
            icon="sparkles"
            badge="OPTIONAL"
          >
            {toggle(
              "ai",
              "LLM Explanation drafts",
              "Show natural-language drafts alongside rule-based descriptions",
            )}
            <div className="notice warning">
              Network summaries will be sent to the configured model endpoint.
              No payload content or packet captures are included.
            </div>
            <label className="field">
              Provider endpoint
              <input
                value={
                  draft.ai
                    ? "https://api.openai.com/v1"
                    : "Not configured (local fallback active)"
                }
                disabled
              />
              <small>Configured via environment variables on the backend.</small>
            </label>
          </SettingsCard>
          <SettingsCard
            title="Alerts & notifications"
            subtitle="Route only actionable changes to the people who need them."
            icon="alerts"
          >
            {select(
              "severity",
              "Notify at or above",
              ["Low severity", "Medium severity", "High severity"],
              "Notification delivery is not implemented.",
            )}
            <div className="row">
              <Badge tone="blue">LOW</Badge>
              <Badge tone="yellow">MEDIUM</Badge>
              <Badge tone="orange">HIGH</Badge>
            </div>
            <hr />
            {toggle(
              "email",
              "Email digest",
              "alex@homeoffice.net · preview address",
            )}
            {toggle("slack", "Slack", "#network-alerts · preview channel")}
            {toggle("webhook", "Webhook", "Not configured")}
            <button
              type="button"
              className="wide"
              disabled={testAlertLoading}
              onClick={() => void handleSendTestAlert()}
              title="Dispatch a test alert to all configured notification sinks"
            >
              {testAlertLoading ? "Sending test alert…" : "Send test alert"}
            </button>
            {testAlertFeedback && (
              <p
                role="status"
                className={`notice ${testAlertFeedback.type === "success" ? "success" : "error"}`}
                style={{ marginTop: 10, marginBottom: 0 }}
              >
                {testAlertFeedback.message}
              </p>
            )}
          </SettingsCard>
          <SettingsCard
            title="Data retention & privacy"
            subtitle="Control how long evidence is available and what leaves this device."
            icon="database"
            badge="LOCAL-FIRST"
          >
            {select(
              "retention",
              "Event and flow retention",
              ["30 days", "90 days", "180 days"],
              "Retention cleanup is not yet configurable.",
            )}
            <div className="segmented">
              <button className="selected">Metadata only</button>
              <button disabled>Headers</button>
              <button disabled>Full packets</button>
            </div>
            {check(
              "hash",
              "Hash device identifiers in exports",
              "Replace MAC addresses and hostnames with pseudonymous IDs",
            )}
            {check(
              "dns",
              "Strip query parameters from DNS logs",
              "Store domain names only without full request paths",
            )}
          </SettingsCard>
          <SettingsCard
            title="Account & access"
            subtitle="Manage your administrator identity and active access."
            icon="shield"
          >
            {input(
              "account",
              "Account email",
              "Display draft only; no authentication service is connected.",
            )}
            <div className="two-columns">
              <div>
                <small>Role</small>
                <p>Administrator (preview)</p>
              </div>
              <div>
                <small>Last sign-in</small>
                <p>Not available</p>
              </div>
            </div>
            <div className="row">
              <span>Two-factor authentication</span>
              <Badge>NOT CONNECTED</Badge>
            </div>
            <hr />
            <div className="field">
              <span className="row">
                <strong>API Bearer Token</strong>
                <Badge tone={hasToken ? "green" : "gray"}>
                  {hasToken ? "TOKEN CONFIGURED" : "NO TOKEN"}
                </Badge>
              </span>
              <input
                type="password"
                placeholder="Enter secret token"
                value={tokenInput}
                onChange={(e) => {
                  setTokenInput(e.target.value);
                  setTokenMessage("");
                }}
              />
              <small>
                Saved locally. Passed as <code>Authorization: Bearer &lt;token&gt;</code> on API requests.
              </small>
            </div>
            <div className="row">
              <button
                type="button"
                onClick={() => {
                  setAuthToken(tokenInput);
                  const active = Boolean(getAuthToken());
                  setHasToken(active);
                  setTokenMessage(active ? "Token saved to browser storage." : "Token cleared.");
                }}
              >
                Save Token
              </button>
              <button
                type="button"
                disabled={!hasToken && !tokenInput}
                onClick={() => {
                  setAuthToken("");
                  setTokenInput("");
                  setHasToken(false);
                  setTokenMessage("Token cleared from browser storage.");
                }}
              >
                Clear Token
              </button>
            </div>
            {tokenMessage && <small role="status">{tokenMessage}</small>}
            <hr />
            <div className="two-columns">
              <button disabled>Manage account</button>
              <button disabled>Sign out</button>
            </div>
          </SettingsCard>
        </div>
      </div>
      <div className="settings-save">
        <div>
          <strong>
            {dirty ? `${dirty} unsaved changes` : "No unsaved changes"}
          </strong>
          <small>
            {message || "Draft preferences apply to this browser only."}
          </small>
        </div>
        <div className="row">
          <button
            onClick={() => {
              setDraft({ ...defaults });
              setMessage("Defaults restored to the draft.");
            }}
          >
            ↩ Reset defaults
          </button>
          <button
            disabled={!dirty}
            onClick={() => {
              setDraft(saved);
              setMessage("Draft changes discarded.");
            }}
          >
            Discard changes
          </button>
          <button
            className="primary"
            disabled={!dirty}
            onClick={() => {
              try {
                localStorage.setItem(key, JSON.stringify(draft));
                setSaved(draft);
                setMessage(
                  "Design draft saved locally. The service configuration was not changed.",
                );
              } catch {
                setMessage("Could not save: browser storage is unavailable.");
              }
            }}
          >
            ✓ Save draft
          </button>
        </div>
      </div>
      <p role="status" className="sr-only">
        {message}
      </p>
    </>
  );
}

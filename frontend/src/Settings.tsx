import { useViewState } from "./viewState";
import { useState } from "react";
import type { ReactNode } from "react";
import { Badge, Icon } from "./ui";
import { getAuthToken, setAuthToken } from "./api";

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
  const dirty = Object.keys(defaults).filter(
    (k) => draft[k as keyof Preferences] !== saved[k as keyof Preferences],
  ).length;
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
        {note && <small>{note}</small>}
      </label>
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
      <div className="settings-title">
        <div>
          <h2>
            Settings <Badge tone="teal">LOCAL PREVIEW</Badge>
          </h2>
          <p>
            Tune how Sentinel learns normal behavior, records evidence, and
            tells you when the network changes.
          </p>
        </div>
        <Badge tone="green">DESIGN SETTINGS</Badge>
      </div>
      <div className="notice">
        These controls save a design draft in this browser only. Capture
        configuration, notifications, retention, accounts, and AI do not have
        backend APIs yet.
      </div>
      <div className="two-columns settings-columns">
        <div className="stack">
          <SettingsCard
            title="Network & capture"
            subtitle="Choose what Sentinel observes and how traffic is collected."
            icon="map"
            badge="PREVIEW"
          >
            <div className="two-columns">
              {input(
                "network",
                "Monitored network",
                "256 addresses · private IPv4 range",
              )}
              {select(
                "capture",
                "Capture interface",
                ["en0 · Ethernet", "wlan0 · Wi-Fi"],
                "Interface configuration is not connected.",
              )}
            </div>
            <div className="inset">
              <Icon name="globe" />
              <div>
                Passive capture configuration
                <small>
                  Metadata only. No capture interface is opened by this preview.
                </small>
              </div>
            </div>
            {check(
              "discover",
              "Discover new devices automatically",
              "Preview preference; does not enable discovery.",
            )}
          </SettingsCard>
          <SettingsCard
            title="Behavioral baseline"
            subtitle="Define how much routine activity Sentinel should learn before scoring changes."
            icon="analysis"
            badge="DRAFT"
          >
            {select(
              "window",
              "Learning window",
              ["7 days", "14 days — recommended", "30 days"],
              "Long enough to capture weekday and weekend patterns for a small network.",
            )}
            <div className="segmented">
              {["Keep learning", "Lock baseline", "Scheduled"].map((v) => (
                <button
                  className={draft.baseline === v ? "selected" : ""}
                  key={v}
                  onClick={() => change("baseline", v)}
                >
                  {v}
                </button>
              ))}
            </div>
            {toggle(
              "adapt",
              "Adapt to recurring changes",
              "Does not modify the running detector’s baseline.",
            )}
            <div className="mini-stats">
              <div>
                <strong>37</strong>
                <small>Sample known devices</small>
              </div>
              <div>
                <strong>1,284</strong>
                <small>Sample relationships</small>
              </div>
              <div>
                <strong className="green">92%</strong>
                <small>Sample confidence</small>
              </div>
            </div>
          </SettingsCard>
          <SettingsCard
            title="Anomaly detection"
            subtitle="Set the evidence threshold for surfacing departures from normal behavior."
            icon="eye"
          >
            <label className="field">
              <span className="row">
                Anomaly sensitivity{" "}
                <strong className="push teal">{draft.sensitivity}%</strong>
              </span>
              <input
                aria-label="Anomaly sensitivity"
                type="range"
                min="0"
                max="100"
                value={draft.sensitivity}
                onChange={(e) => change("sensitivity", Number(e.target.value))}
              />
              <div className="row">
                <small>Fewer, higher-confidence alerts</small>
                <small className="push">More subtle deviations</small>
              </div>
            </label>
            <hr />
            <div className="two-columns">
              {input(
                "volume",
                "New destination volume",
                "Compared with each device’s usual peers",
              )}
              {input(
                "traffic",
                "Traffic change",
                "Draft threshold; does not update detection",
              )}
            </div>
            <div className="notice warning">
              Thresholds are a design preview. The current detector uses its
              configured rules.
            </div>
            {check(
              "suppress",
              "Suppress known software update bursts",
              "Preview only; suppression is not implemented.",
            )}
          </SettingsCard>
          <SettingsCard
            title="AI-generated explanations"
            subtitle="Turn detection evidence into plain-language summaries for faster review."
            icon="analysis"
            badge="OPTIONAL"
          >
            {toggle(
              "ai",
              "Explain anomalies with AI",
              "Preview only; no metadata is sent to an AI provider.",
            )}
            <div className="inset">
              <Icon name="shield" />
              <small>
                AI explanation generation is not connected. The analysis screen
                summarizes existing findings.
              </small>
            </div>
          </SettingsCard>
        </div>
        <div className="stack">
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
              <Badge>LOW</Badge>
              <Badge tone="teal">MEDIUM</Badge>
              <Badge tone="yellow">HIGH</Badge>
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
              className="wide"
              disabled
              title="Notification delivery has no backend endpoint"
            >
              Send test alert · unavailable
            </button>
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
              "Draft preference; export hashing is not implemented.",
            )}
            {check(
              "dns",
              "Include DNS query names",
              "Draft preference; does not alter stored observations.",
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
            ↶ Reset defaults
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

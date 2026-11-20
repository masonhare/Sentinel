import type { HealthResponse, RuntimeConfig } from "./api/types";
import { Badge, Empty, Panel } from "./ui";
import { collectorLabel, date, storageLabel } from "./format";
import NetworkReset from "./NetworkReset";
import { DiagnosticsPanel } from "./DiagnosticsPanel";
import EmailSettings from "./EmailSettings";
export default function ServiceSettings({ runtime, error, health, account, }: {
    account?: { name: string; role: string; collectionStatus?: string };
    runtime?: RuntimeConfig;
    error: string;
    health?: HealthResponse;
}) {
    const collector = account ? runtime?.collectorStatus?.runtime : runtime;
    const status = runtime?.collectorStatus;
    const reported = (value?: string) => value && !value.startsWith("0001") ? date(value) : "Not yet reported";
    return (<>
      {(!account || account.role === "owner") && <DiagnosticsPanel />}
      {account && <Panel title="Workspace connection">
        <p>Signed in as {account.name} - {account.role === "owner" ? "Owner" : "Investigator"}. Use Workspace access above to manage workspace access.</p>
        <p>{account.collectionStatus || "Checking collector"}. Browser sign-in and workspace selection do not start or stop collection.</p>
        <dl className="runtime-fields">
          <dt>Last collector contact</dt><dd>{reported(status?.lastContact)}</dd>
          <dt>Latest recorded observation</dt><dd>{reported(status?.lastObservation)}</dd>
          <dt>Capture status measured</dt><dd>{reported(status?.captureCheckedAt)}</dd>
          {status?.captureReason && <><dt>Capture status detail</dt><dd>{status.captureReason}</dd></>}
          <dt>Observations awaiting synchronization</dt><dd>{status?.backlog ?? "Not yet reported"}</dd>
          <dt>Last acknowledged batch</dt><dd>{status?.sequence ?? "Not yet reported"}</dd>
        </dl>
        <p>Collector configuration and diagnostics are its last synchronized measurements. Check the timestamps above when collection is offline. The portal retains synchronized history.</p>
      </Panel>}
      <div className="settings-title">
        <div>
          <h2>
            Service Configuration <Badge tone="teal">EFFECTIVE SETTINGS</Badge>
          </h2>
          <p>{account ? "Portal configuration and last synchronized collector settings." : "Configuration currently used by the running Go service."}</p>
        </div>
      </div>
      {error && (<div role="alert" className="notice error">
          Configuration could not load: {error}
        </div>)}
      {(!account || account.role === "owner") && <NetworkReset shared={!!account} enabled={account ? status?.connected === true : runtime?.networkCollectionAvailable === true}/>}
      <div className="two-columns">
        <Panel title="Service & HTTP">
          <dl className="runtime-fields">
            <dt>Service</dt>
            <dd>{runtime?.service || "—"}</dd>
            <dt>Environment</dt>
            <dd>{runtime?.environment || "—"}</dd>
            <dt>Port</dt>
            <dd>{runtime?.port || "—"}</dd>
            <dt>Request / shutdown timeout</dt>
            <dd>{runtime?.requestTimeout || "—"}</dd>
            <dt>CORS origins</dt>
            <dd>{runtime?.corsOrigins?.join(", ") || "None"}</dd>
            <dt>{account ? "Portal authentication" : "API Authentication"}</dt>
            <dd>
              {account ? <Badge tone="green">INDIVIDUAL ACCOUNT SESSION</Badge> : runtime?.authEnabled ? (<Badge tone="green">
                  ENABLED {runtime.authRequireRead ? "(READ & WRITE)" : "(MUTATING ONLY)"}
                </Badge>) : (<Badge tone="gray">DISABLED</Badge>)}
            </dd>
            <dt>Readiness</dt>
            <dd>{health?.message || "Unavailable"}</dd>
            <dt>Last readiness check</dt>
            <dd>{health ? date(health.checked) : "—"}</dd>
          </dl>
        </Panel>
        <Panel title="Collection & Scheduler">
          {collector ? (<dl className="runtime-fields">
              <dt>Configured collector</dt>
              <dd>{account && collector.demoMode ? "Synthetic observation stream" : collectorLabel(collector.collector, collector.pcapStreaming)}</dd>
              <dt>Fixture scenario</dt>
              <dd>{collector.fixtureScenario || "None"}</dd>
              <dt>Scheduled analysis</dt>
              <dd>
                {collector.scheduledAnalysis
                ? `Every ${collector.analysisInterval}`
                : "Off (not scheduled)"}
              </dd>
            </dl>) : (<Empty>Configuration unavailable.</Empty>)}
          <p>
            The scheduler runs collection, observation storage, and detection at
            this interval. An enabled scheduler is configuration, not proof of
            successful live capture.
          </p>
        </Panel>
        <Panel title="Storage">
          <dl className="runtime-fields">
            <dt>Observations</dt>
            <dd>{runtime ? storageLabel(runtime.observationStorage) : "—"}</dd>
            <dt>Baselines</dt>
            <dd>{runtime ? storageLabel(runtime.baselineStorage) : "—"}</dd>
            <dt>Findings & reviews</dt>
            <dd>{runtime ? storageLabel(runtime.findingStorage) : "—"}</dd>
          </dl>
          {account && <p>These storage settings describe the portal replica. Collector storage and retention are shown in its synchronized diagnostics. Attributed comments are saved centrally.</p>}
          <p>
            SQLite data, including findings and reviews, survives restart when
            the same database is used. Data stored in memory does not.
          </p>
        </Panel>
        <Panel title="Changing configuration">
          {account ? <><p>The portal operator configures the portal and collector processes separately. Restarting the collector pauses capture; restarting only the portal pauses access and synchronization while local collection continues.</p><p>Use Workspace access to pair or revoke the selected workspace collector. Owners configure email delivery below.</p></> : <>
          <p>
            Set the existing SENTINEL_* environment variables in the service
            terminal and restart the service. These values are read-only in the
            browser.
          </p>
          <pre className="configuration-example">
            {'$env:SENTINEL_ANALYSIS_INTERVAL = "30s"\n$env:SENTINEL_FIXTURE_SCENARIO = "volume-spike"\ngo run ./cmd/sentinel'}
          </pre>
          <small>
            The service supports configured PCAP and flow-log files. Reading
            a file does not start live capture from a network interface.
            Notifications and optional finding explanations are configured through
            backend environment variables. Retention is configured on the service; individual accounts are available through the separate shared portal.
          </small></>}
        </Panel>
      </div>
      {account?.role === "owner" && <EmailSettings />}
    </>);
}

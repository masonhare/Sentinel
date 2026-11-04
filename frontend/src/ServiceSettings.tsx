import type { HealthResponse, RuntimeConfig } from "./api/types";
import { Badge, Empty, Panel } from "./ui";
import { collectorLabel, date, storageLabel } from "./format";
import NetworkReset from "./NetworkReset";
import { DiagnosticsPanel } from "./DiagnosticsPanel";

export default function ServiceSettings({
  runtime,
  error,
  health,
}: {
  runtime?: RuntimeConfig;
  error: string;
  health?: HealthResponse;
}) {
  return (
    <>
      <DiagnosticsPanel preview={false} />
      <div className="settings-title">
        <div>
          <h2>
            Service Configuration <Badge tone="teal">EFFECTIVE SETTINGS</Badge>
          </h2>
          <p>Configuration currently used by the running Go service.</p>
        </div>
      </div>
      {error && (
        <div role="alert" className="notice error">
          Configuration could not load: {error}
        </div>
      )}
      <NetworkReset enabled={runtime?.collector === "pcap" && runtime.pcapStreaming === true} />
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
            <dd>{runtime?.corsOrigins.join(", ") || "None"}</dd>
            <dt>API Authentication</dt>
            <dd>
              {runtime?.authEnabled ? (
                <Badge tone="green">
                  ENABLED {runtime.authRequireRead ? "(READ & WRITE)" : "(MUTATING ONLY)"}
                </Badge>
              ) : (
                <Badge tone="gray">DISABLED</Badge>
              )}
            </dd>
            <dt>Readiness</dt>
            <dd>{health?.message || "Unavailable"}</dd>
            <dt>Last readiness check</dt>
            <dd>{health ? date(health.checked) : "—"}</dd>
          </dl>
        </Panel>
        <Panel title="Collection & Scheduler">
          {runtime ? (
            <dl className="runtime-fields">
              <dt>Configured collector</dt>
              <dd>{collectorLabel(runtime.collector, runtime.pcapStreaming)}</dd>
              <dt>Fixture scenario</dt>
              <dd>{runtime.fixtureScenario || "None"}</dd>
              <dt>Scheduled analysis</dt>
              <dd>
                {runtime.scheduledAnalysis
                  ? `Every ${runtime.analysisInterval}`
                  : "Off (not scheduled)"}
              </dd>
            </dl>
          ) : (
            <Empty>Configuration unavailable.</Empty>
          )}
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
          <p>
            SQLite data, including findings and reviews, survives restart when
            the same database is used. Data stored in memory does not.
          </p>
        </Panel>
        <Panel title="Changing configuration">
          <p>
            Set the existing SENTINEL_* environment variables in the service
            terminal and restart the service. These values are read-only in the
            browser.
          </p>
          <pre className="configuration-example">
            {
              '$env:SENTINEL_ANALYSIS_INTERVAL = "30s"\n$env:SENTINEL_FIXTURE_SCENARIO = "volume-spike"\ngo run ./cmd/sentinel'
            }
          </pre>
          <small>
            The service supports configured PCAP and flow-log files. Reading
            a file does not start live capture from a network interface.
            Notifications and optional finding explanations are configured through
            backend environment variables. Accounts and configurable retention
            have no implemented backend services.
          </small>
        </Panel>
      </div>
    </>
  );
}

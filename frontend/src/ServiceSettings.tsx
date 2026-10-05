import type { HealthResponse, RuntimeConfig } from "./api/types";
import { Badge, Empty, Panel } from "./ui";
import { date } from "./format";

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
              <dd>{runtime.collector}</dd>
              <dt>Fixture scenario</dt>
              <dd>{runtime.fixtureScenario || "None"}</dd>
              <dt>Scheduled analysis</dt>
              <dd>{runtime.scheduledAnalysis ? "Enabled" : "Disabled"}</dd>
              <dt>Analysis interval</dt>
              <dd>{runtime.analysisInterval}</dd>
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
            <dd>{runtime?.observationStorage || "—"}</dd>
            <dt>Baselines</dt>
            <dd>{runtime?.baselineStorage || "—"}</dd>
            <dt>Findings & reviews</dt>
            <dd>{runtime?.findingStorage || "—"}</dd>
          </dl>
          <p>
            SQLite observations and baselines survive restart. In-memory
            findings and reviews do not.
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
            PCAP and flow-log parsing adapters exist as Go packages, but the
            command does not yet wire them to an interface or router input.
            Notifications, AI, accounts, and configurable retention have no
            implemented backend services.
          </small>
        </Panel>
      </div>
    </>
  );
}

import type { ApiBaseline, ApiChange } from "../../api/types";
import { bytes } from "../../format";
import "./BaselineComparison.css";
import { isObservationOffHours } from "./baselineHelpers";
import Tooltip from "../Tooltip";

function range(min: number, max: number, show: (n: number) => string) {
  return min === max ? show(min) : `${show(min)} – ${show(max)}`;
}

function compare(value: number, min: number, max: number) {
  if (value > max) return "above";
  if (value < min) return "below";
  return "within";
}

export default function BaselineComparison({ change }: { change: ApiChange }) {
  const baseline: ApiBaseline | undefined = change.detectedBaseline;

  if (!baseline) {
    return (
      <div className="baseline-comparison">
        <h3>Baseline comparison</h3>
        <p className="baseline-empty">No baseline was saved with this finding.</p>
      </div>
    );
  }

  const observedBytes = change.evidence.reduce((sum, o) => sum + o.bytes, 0);
  const observedConnections = change.evidence.reduce(
    (sum, o) => sum + o.connections,
    0,
  );
  const destinations = [...new Set(change.evidence.map((o) => o.destination))];
  const newDestinations = destinations.filter(
    (d) => !baseline.normalDestinations.includes(d),
  );

  const volume = compare(
    observedBytes,
    baseline.normalVolume.min,
    baseline.normalVolume.max,
  );
  const connections = compare(
    observedConnections,
    baseline.normalConnections.min,
    baseline.normalConnections.max,
  );

  const offHoursEvidence = change.evidence.filter((o) =>
    isObservationOffHours(o.observedAt, baseline.normalActivity),
  );
  const offHoursCount = offHoursEvidence.length;
  const timingStatus = offHoursCount > 0 ? "above" : "within";

  return (
    <div className="baseline-comparison">
      <h3>Baseline comparison</h3>
      <table>
        <thead>
          <tr>
            <th>Metric</th>
            <th>Normal</th>
            <th>Observed</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>Traffic per {baseline.measurementWindow}</td>
            <td>
              {range(baseline.normalVolume.min, baseline.normalVolume.max, bytes)}
            </td>
            <td className={volume}>{bytes(observedBytes)}</td>
          </tr>
          <tr>
            <td>Connections per {baseline.measurementWindow}</td>
            <td>
              {range(
                baseline.normalConnections.min,
                baseline.normalConnections.max,
                String,
              )}
            </td>
            <td className={connections}>{observedConnections}</td>
          </tr>
          <tr>
            <td>
              <span>New destinations</span>{" "}
              <Tooltip content="Observed communication destinations outside the learned baseline history." />
            </td>
            <td>{baseline.normalDestinations.length} known</td>
            <td className={newDestinations.length ? "above" : "within"}>
              {newDestinations.length ? newDestinations.join(", ") : "None"}
            </td>
          </tr>
          {baseline.normalActivity && (
            <tr>
              <td>Activity timing</td>
              <td>
                {baseline.normalActivity.length
                  ? baseline.normalActivity
                      .map((w) => `${w.start} – ${w.end}`)
                      .join(", ") + " UTC"
                  : "24/7 UTC"}
              </td>
              <td className={timingStatus}>
                {offHoursCount > 0
                  ? `${offHoursCount} off-hours observation${offHoursCount > 1 ? "s" : ""}`
                  : "Within normal hours"}
              </td>
            </tr>
          )}
        </tbody>
      </table>
      <small>
        Observed values are totals of this finding's evidence. Baseline learned{" "}
        {new Date(baseline.learnedFrom).toLocaleString()} –{" "}
        {new Date(baseline.learnedUntil).toLocaleString()}.
      </small>
    </div>
  );
}

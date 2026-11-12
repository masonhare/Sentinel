import { startLiveUpdates } from "./liveUpdates";
import { useViewState } from "./viewState";
import { useEffect, useRef, useState } from "react";
import type { ApiDevice, ApiObservation } from "./api/types";
import { getObservations } from "./api/client";
import { bytes } from "./format";
import { Empty, Panel } from "./ui";

export default function ObservationExplorer({ device }: { device: ApiDevice }) {
  const initial = (() => {
    const end = new Date(new Date(device.lastSeen).getTime() + 1);
    return {
      deviceId: device.deviceId,
      start: new Date(end.getTime() - 7 * 86400000).toISOString().slice(0, -1),
      end: end.toISOString().slice(0, -1),
      protocol: "",
    };
  })();
  const [draft, setDraft] = useViewState(`observations.draft.${device.deviceId}`, initial);
  const [query, setQuery] = useViewState(`observations.query.${device.deviceId}`, { ...initial, version: 0 });
  const [result, setResult] = useState<{
    items: ApiObservation[];
    error: string;
    loading: boolean;
  }>({ items: [], error: "", loading: true });
  const [validation, setValidation] = useState("");
  const traffic = useRef({id:device.deviceId, revision:`${device.lastSeen}:${device.totalBytes}:${device.totalConnections}`});
  useEffect(()=>{traffic.current={id:device.deviceId,revision:`${device.lastSeen}:${device.totalBytes}:${device.totalConnections}`}},[device.deviceId,device.lastSeen,device.totalBytes,device.totalConnections]);
  useEffect(() => {
    const controller = new AbortController();
    let loadedRevision: string | undefined;
    const stop = startLiveUpdates(() => {
      const revision=query.deviceId===traffic.current.id ? traffic.current.revision : undefined;
      if (revision !== undefined && loadedRevision === revision) return Promise.resolve();
      return getObservations(
      query.deviceId,
      new Date(query.start + "Z").toISOString(),
      new Date(query.end + "Z").toISOString(),
      controller.signal,
      query.protocol,
    )
      .then((items) => {
        loadedRevision=revision;
        if (!controller.signal.aborted)
          setResult({ items, error: "", loading: false });
      })
      .catch((e) => {
        if (!controller.signal.aborted)
          setResult({
            items: [],
            error: e instanceof Error ? e.message : "Query failed",
            loading: false,
          });
      });
    }, controller.signal);
    return () => {stop();controller.abort();};
  }, [query]);
  function exportJSON() {
    const url = URL.createObjectURL(
      new Blob([JSON.stringify(result.items, null, 2)], {
        type: "application/json",
      }),
    );
    const link = document.createElement("a");
    link.href = url;
    link.download = "sentinel-observations.json";
    link.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
  return (
    <Panel title="Historical Observation Query">
      <p>
        Query any exact device ID over [start, end), with an optional
        case-insensitive protocol filter. Times below are UTC.
      </p>
      <form
        className="query-form"
        onSubmit={(e) => {
          e.preventDefault();
          const start = new Date(draft.start + "Z").getTime(),
            end = new Date(draft.end + "Z").getTime();
          if (
            !draft.deviceId.trim() ||
            !Number.isFinite(start) ||
            !Number.isFinite(end) ||
            end <= start
          ) {
            setValidation(
              "Enter a device ID and a valid end time after the start.",
            );
            return;
          }
          setValidation("");
          setResult({ items: [], error: "", loading: true });
          setQuery({ ...draft, version: query.version + 1 });
        }}
      >
        <label>
          Device ID
          <input
            aria-label="Observation device ID"
            required
            value={draft.deviceId}
            onChange={(e) => setDraft({ ...draft, deviceId: e.target.value })}
          />
        </label>
        <label>
          Start (UTC)
          <input
            aria-label="Observation start UTC"
            type="datetime-local"
            step="0.001"
            required
            value={draft.start}
            onChange={(e) => setDraft({ ...draft, start: e.target.value })}
          />
        </label>
        <label>
          End (UTC, excluded)
          <input
            aria-label="Observation end UTC"
            type="datetime-local"
            step="0.001"
            required
            value={draft.end}
            onChange={(e) => setDraft({ ...draft, end: e.target.value })}
          />
        </label>
        <label>
          Protocol
          <input
            aria-label="Observation protocol"
            placeholder="All protocols"
            value={draft.protocol}
            onChange={(e) => setDraft({ ...draft, protocol: e.target.value })}
          />
        </label>
        <button type="submit">Query observations</button>
      </form>
      {(validation || result.error) && (
        <p className="notice error" role="alert">
          {validation || result.error}
        </p>
      )}
      {result.loading ? (
        <p role="status">Querying stored observations…</p>
      ) : (
        <>
          <div className="toolbar">
            <span>
              {result.items.length} observations · {query.deviceId} ·{" "}
              {query.protocol || "all protocols"}
            </span>
            <button disabled={Boolean(result.error)} onClick={exportJSON}>
              Export query JSON
            </button>
          </div>
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  {[
                    "Device",
                    "Destination",
                    "Protocol",
                    "Bytes",
                    "Connections",
                    "Observed (UTC)",
                  ].map((h) => (
                    <th key={h}>{h}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {result.items.map((o, i) => (
                  <tr key={i}>
                    <td>{o.deviceId}</td>
                    <td>{o.destination}</td>
                    <td>{o.protocol}</td>
                    <td title={String(o.bytes)}>{bytes(o.bytes)}</td>
                    <td>{o.connections}</td>
                    <td>{new Date(o.observedAt).toISOString()}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            {!result.items.length && !result.error && (
              <Empty>No observations match this query.</Empty>
            )}
          </div>
          <small>Export contains the exact returned records.</small>
        </>
      )}
    </Panel>
  );
}

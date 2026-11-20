import { useState } from "react";
import { Panel } from "./ui";
import { clearNetworkViewState } from "./viewState";
import { applyAuth } from "./api";

export default function NetworkReset({ enabled, shared = false }: { enabled: boolean; shared?: boolean }) {
  const [armed, setArmed] = useState(false);
  const [confirmation, setConfirmation] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function reset() {
    setBusy(true);
    setError("");
    try {
      const response = await fetch(
        "/api/network/reset",
        applyAuth({
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            "X-Sentinel-Reset": "network",
          },
          body: JSON.stringify({ confirmation }),
        }),
      );
      const result = await response.json();
      if (!response.ok) throw new Error(result.error || "Network reset failed");
      clearNetworkViewState();
      window.location.reload();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Network reset failed");
      setBusy(false);
    }
  }

  return (
    <Panel title="Start a fresh network collection">
      <p>
        {shared ? "Clear this workspace’s collector data and its synchronized portal copy: " : "Clear the active database’s "}observations, imported-batch history, findings,
        investigation notes, baselines, learning history, device names/labels,
        MAC associations and DNS context. This cannot be undone through Sentinel.
      </p>
      <p>
        Collection continues from the active data source. Only traffic at or after
        the next one-second boundary is kept, and device discovery runs again.
        Learn and approve new baselines afterward. Counts can increase immediately
        as new activity arrives.
      </p>
      <small>
        This clears active network records, not capture files, logs, exported
        reports, other databases, API credentials or software settings. It is a
        logical database reset, not secure erasure of disk files.
        {shared && " Accounts, invitations, email settings and other workspaces are preserved. Pending alert, digest and audit emails for this workspace are cancelled; emails already submitted cannot be recalled."}
      </small>
      {!enabled && (
        <p>{shared ? "Connect this workspace’s collector before resetting. No reset is queued while it is offline." : "Available when a continuous network collection source is active."}</p>
      )}
      {!armed ? (
        <p>
          <button
            disabled={!enabled}
            onClick={() => {
              setArmed(true);
              setError("");
            }}
          >
            Reset network data…
          </button>
        </p>
      ) : (
        <form
          aria-label="Confirm network reset"
          onSubmit={(e) => {
            e.preventDefault();
            void reset();
          }}
        >
          <p>
            <strong>
              All active network history and review work will be deleted.
            </strong>
          </p>
          <label>
            Type RESET NETWORK to confirm{" "}
            <input
              autoComplete="off"
              value={confirmation}
              disabled={busy}
              onChange={(e) => setConfirmation(e.target.value)}
            />
          </label>
          <div className="row">
            <button
              type="submit"
              disabled={busy || confirmation !== "RESET NETWORK"}
            >
              {busy ? "Resetting…" : "Delete network data and start fresh"}
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={() => {
                setArmed(false);
                setConfirmation("");
                setError("");
              }}
            >
              Cancel
            </button>
          </div>
        </form>
      )}
      {error && <p role="alert">{error}</p>}
    </Panel>
  );
}

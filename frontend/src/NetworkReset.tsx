import { useState } from "react";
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
    <section className="settings-reset">
      <div className="settings-row">
        <div><h2>Reset network data</h2><p>Clear collected history and reviews to start fresh.</p>{!enabled && <small>{shared ? "Collector must be connected." : "An active collection source is required."}</small>}</div>
      {!armed ? (
        <div>
          <button
            disabled={!enabled}
            onClick={() => {
              setArmed(true);
              setError("");
            }}
          >
            Reset network data…
          </button>
        </div>
      ) : null}
      </div>
      {armed && (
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
          <p>Collection restarts with new activity. You will need to learn and approve profiles again.</p>
          {shared && <p>Accounts, invitations, email settings and other workspaces are preserved. Pending workspace emails are cancelled; sent emails cannot be recalled.</p>}
          <details className="settings-reset-details"><summary>What gets cleared</summary><p>Collected observations, imported-batch history, findings, investigation notes, baselines, learning history, device names and labels, MAC associations and DNS context{shared ? ", from both this collector and its synchronized workspace copy" : ""}. Capture files, logs, exported reports, credentials and software settings are kept. This is a database reset, not secure file erasure.</p></details>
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
    </section>
  );
}

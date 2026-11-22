import type { RuntimeConfig } from "./api/types";
import { date } from "./format";
import DiscoverySettings from "./DiscoverySettings";
import NetworkReset from "./NetworkReset";
import AccountSettings from "./AccountSettings";
import EmailSettings from "./EmailSettings";
import "./ServiceSettings.css";
export default function ServiceSettings({ runtime, error, account, }: {
    account?: { name: string; role: string; workspaceName?: string; collectionStatus?: string };
    runtime?: RuntimeConfig;
    error: string;
}) {
    const status = runtime?.collectorStatus;
    const reported = (value?: string) => value && !value.startsWith("0001") ? date(value) : "Not yet reported";
    return (<div className="settings-page">
      <section className="settings-network" aria-label="Network settings">
      <div className="settings-row settings-status-row">
        <div><h2>Collection status</h2><p>{account ? `Last activity: ${reported(status?.lastObservation)}` : "Network monitoring"}</p></div>
        <span className={`settings-status-pill ${status?.connected || (!account && runtime?.networkCollectionAvailable) ? "connected" : "disconnected"}`}>{account?.collectionStatus || (runtime?.networkCollectionAvailable ? "Collection available" : "Checking collection status")}</span>
      </div>
      {(!account || account.role === "owner") && <NetworkReset shared={!!account} enabled={account ? status?.connected === true : runtime?.networkCollectionAvailable === true}/>}
      </section>
      {error && (<div role="alert" className="notice error">
          Collection status could not be refreshed. Try again shortly.
        </div>)}

      {(!account || account.role === "owner") && <DiscoverySettings connected={account ? status?.connected === true : runtime?.networkCollectionAvailable === true} />}
      {account && <AccountSettings />}
      {account?.role === "owner" && <EmailSettings networkName={account.workspaceName} />}
    </div>);
}

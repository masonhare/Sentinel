import { startLiveUpdates } from "./liveUpdates";
import { useViewState, useViewRestoration } from "./viewState";
import { lazy, Suspense, useEffect, useState } from "react";
import type { ApiChange, ApiDevice, HealthResponse, RuntimeConfig, } from "./api/types";
import { getChangeSummaries, getDevices, getHealth, getRuntime, updateChange, } from "./api/client";
import { Badge, Icon } from "./ui";
import { Devices, DeviceDetail, Alerts, NetworkMap, Analysis, } from "./pages";
import LiveDashboard from "./LiveDashboard";
const ServiceSettings = lazy(() => import("./ServiceSettings"));
import DiscoveryPanel from "./DiscoveryPanel";
import "./App.css";
import SentinelLogo from "./SentinelLogo";
import { GuestExplanationContext } from "./explanationAccess";
import SkeletonLoader from "./components/SkeletonLoader/SkeletonLoader";
const navigation = [
    ["Dashboard", "dashboard"],
    ["Devices", "devices"],
    ["Alerts", "alerts"],
    ["Network Map", "map"],
    ["Behavioral Analysis", "analysis"],
    ["Settings", "settings"]
] as const;
type Page = (typeof navigation)[number][0] | "Device Detail";
const pageTitles: Record<Page, string> = {
    Dashboard: "Security & Network Dashboard",
    Devices: "Discovered Devices",
    Alerts: "Alerts & findings",
    "Network Map": "Logical Network Map",
    "Behavioral Analysis": "Deep Behavioral Analysis Engine",
    Settings: "Settings",
    "Device Detail": "Device Detail",
};
export default function App({ account, initialFindingId,guest=false }: { account?: { name: string; role: string; workspaceName?: string; collectionStatus?: string }; initialFindingId?: string;guest?:boolean } = {}) {
    const [storedPage, setPage] = useViewState<Page>("app.page", "Dashboard");
    const page = Object.hasOwn(pageTitles, storedPage) ? storedPage : "Dashboard";
    const [devices, setDevices] = useState<ApiDevice[]>([]);
    const [changes, setChanges] = useState<ApiChange[]>([]);
    const [health, setHealth] = useState<HealthResponse>();
    const [runtime, setRuntime] = useState<RuntimeConfig>();
    const [runtimeError, setRuntimeError] = useState("");
    const [error, setError] = useState("");
    const [busy, setBusy] = useState(true);
    const [refresh, setRefresh] = useState(0);
    const [search, setSearch] = useViewState(`app.search.${page}`, "");
    const [selected, setSelected] = useViewState("app.device", "");
    useEffect(() => { if (initialFindingId) setPage("Alerts"); }, [initialFindingId, setPage]);
    useViewRestoration(`false.${page}.${page === "Device Detail" || page === "Behavioral Analysis" ? selected : ""}`);
    useEffect(() => {
        const reload = () => setRefresh(value => value + 1);
        window.addEventListener("sentinel-device-updated", reload);
        return () => window.removeEventListener("sentinel-device-updated", reload);
    }, []);
    useEffect(() => {
        const controller = new AbortController();
        let loading = false;
        const reloadInventory = async () => {
            if (loading) return;
            loading = true;
            try {
                const value = await getDevices(controller.signal);
                if (!controller.signal.aborted) setDevices(value);
            } catch { /* Retain the last successful inventory during a transient failure. */ }
            finally { loading = false; }
        };
        window.addEventListener("sentinel-identification-updated", reloadInventory);
        return () => { controller.abort(); window.removeEventListener("sentinel-identification-updated", reloadInventory); };
    }, []);
    useEffect(() => {
        const controller = new AbortController();
        const stop = startLiveUpdates(async () => {
            const [h,d,c,r] = await Promise.allSettled([
                getHealth(controller.signal), getDevices(controller.signal),
                getChangeSummaries(controller.signal), getRuntime(controller.signal)
            ]);
            if (controller.signal.aborted) return;
            if (h.status === "fulfilled") setHealth(h.value);
            if (d.status === "fulfilled") setDevices(d.value);
            if (c.status === "fulfilled") setChanges(c.value);
            if (r.status === "fulfilled") { setRuntime(r.value); setRuntimeError(""); }
            else setRuntimeError(String(r.reason.message));
            setError([h,d,c].filter(v => v.status === "rejected").map(v => v.status === "rejected" ? String(v.reason.message) : "").join("; "));
            setBusy(false);
        }, controller.signal);
        return () => { stop(); controller.abort(); };
    }, [refresh]);
    const shownDevices = devices;
    const shownChanges = changes;
    const device = shownDevices.find((d) => d.deviceId === selected) || shownDevices[0];
    function navigate(next: Page) {
        setPage(next);
    }
    function openDevice(id: string) {
        setSelected(id);
        navigate("Device Detail");
    }
    async function review(id: string, status: ApiChange["status"]) {
        const saved = await updateChange(id, status);
        setChanges((current) => current.map((c) => (c.id === id ? { ...saved, evidence: [] } : c)));
        setRefresh((current) => current + 1);
    }
    return (<GuestExplanationContext.Provider value={guest}><div className="sentinel-app">
      <aside className="sidebar">
        <a href="#dashboard" aria-label="Sentinel dashboard" className="brand" onClick={(e) => {
            e.preventDefault();
            navigate("Dashboard");
        }}>
          <span className="brand-icon">
            <SentinelLogo/>
          </span>
          <span>
            <strong>SENTINEL</strong>
            <small>NET-OPS</small>
          </span>
        </a>
        <nav aria-label="Main navigation">
          {navigation.map(([name, icon]) => (<button key={name} aria-label={name} className={page === name ||
                (page === "Device Detail" && name === "Devices")
                ? "nav-item active"
                : "nav-item"} onClick={() => navigate(name)} aria-current={page === name ? "page" : undefined}>
              <Icon name={icon}/>
              <span>{name}</span>
            </button>))}
        </nav>
        <div className="sensor">
          <span className={`dot ${health?.ready ? "green" : "orange"}`}/>
          <span>
            {busy
            ? "CONNECTING"
            : error
                ? "API UNAVAILABLE"
                : health?.ready
                    ? "SENTINEL :: READY"
                    : "NOT READY"}
          </span>
          <small>
            {health?.environment || "Local API · port 8080"}
          </small>
        </div>
      </aside>
      <main className="main">
        <header className="topbar">
          <h1>
            {page === "Device Detail"
            ? `${pageTitles[page]} :: ${device?.name || "Device"}`
            : pageTitles[page]}
          </h1>
          {!account && <Badge>S-O_LAN_01</Badge>}
          <div className="header-controls">
            <label className="search">
              <Icon name="search" size={16}/>
              <input aria-label="Search network" placeholder="Search network..." value={search} onChange={(e) => setSearch(e.target.value)}/>
            </label>
            <div className="admin">
              <span className="avatar">{account?.name.slice(0, 1) || (guest?"G":"A")}</span>
              <div>
                {account?.name || (guest?"Guest":"Admin")}<small>{account?.role || (guest?"Local only":"Local operator")}</small>
              </div>
            </div>
          </div>
        </header>
        <div className="modebar">
          <span>
            {guest?`${runtime?.demoMode?"SIMULATION · ":""}Guest workspace · this computer only`:account ? `${runtime?.demoMode ? "SIMULATION · " : ""}Shared workspace · ${account.collectionStatus || "Checking collector"}` : runtime?.demoMode ? "SIMULATION · Sample network data · no live capture · local notification receiver" : "Live API · stored observations"}
          </span>
          <div>
            <Badge>{error ? "API unavailable" : "API connected"}</Badge>
            <span className="live-update-label">{error ? "Updates unavailable" : account ? "Shared workspace updates" : "Live updates"}</span>
          </div>
        </div>
        <div className="content" key={`${page}-false`}>
          {error && (<div role="alert" className="notice error">
              Cannot load the API: {error}. Reconnecting automatically. Sample data has not been substituted.
            </div>)}
          {busy && (<div role="status" className="notice">
              Loading stored network data…
            </div>)}
          {page === "Dashboard" && (<LiveDashboard devices={devices} changes={changes} health={health} runtime={runtime} apiError={error} refresh={refresh} search={search} onDevice={openDevice} onAlerts={() => navigate("Alerts")} onSettings={() => navigate("Settings")}/>)}
          {page === "Devices" && (<>{runtime?.networkCollectionAvailable && <DiscoveryPanel devices={devices}/>}<Devices devices={shownDevices} search={search} onDevice={openDevice}/></>)}
          {page === "Device Detail" && (<DeviceDetail key={`false-${device?.deviceId}`} device={device} changes={shownChanges} onBack={() => navigate("Devices")}/>)}
          {page === "Alerts" && (<Alerts initialFindingId={initialFindingId} findingStorage={runtime?.findingStorage} devices={shownDevices} changes={shownChanges} search={search} review={review} onDevice={openDevice}/>)}
          {page === "Network Map" && (<NetworkMap refresh={refresh} devices={shownDevices} changes={shownChanges} device={device} search={search} onSelect={setSelected} onDevice={openDevice}/>)}
          {page === "Behavioral Analysis" && (<Analysis refresh={refresh} key={`false-${device?.deviceId}`} device={device} devices={shownDevices} changes={shownChanges} onSelect={setSelected}/>)}
          {page === "Settings" && <Suspense fallback={<SkeletonLoader shape="card" count={3} label="Loading settings…" />}><ServiceSettings runtime={runtime} error={runtimeError} account={account}/></Suspense>}
        </div>
      </main>
    </div></GuestExplanationContext.Provider>);
}

import { useViewState, useViewRestoration } from "./viewState";
import { useEffect, useState } from "react";
import type {
  ApiChange,
  ApiDevice,
  HealthResponse,
  RuntimeConfig,
} from "./api/types";
import {
  getChangeSummaries,
  getDevices,
  getHealth,
  getRuntime,
  updateChange,
} from "./api/client";
import { previewChanges, previewDevices } from "./data/designPreview";
import { Badge, Icon } from "./ui";
import {
  Dashboard,
  Devices,
  DeviceDetail,
  Alerts,
  NetworkMap,
  Analysis,
} from "./pages";
import Settings from "./Settings";
import LiveDashboard from "./LiveDashboard";
import ServiceSettings from "./ServiceSettings";
import "./App.css";

const navigation = [
  ["Dashboard", "dashboard"],
  ["Devices", "devices"],
  ["Alerts", "alerts"],
  ["Network Map", "map"],
  ["Behavioral Analysis", "analysis"],
  ["Settings", "settings"],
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

export default function App() {
  const [storedPage, setPage] = useViewState<Page>("app.page", "Dashboard");
  const page = Object.hasOwn(pageTitles, storedPage) ? storedPage : "Dashboard";
  const [preview, setPreview] = useViewState("app.preview", false);
  const [devices, setDevices] = useState<ApiDevice[]>([]);
  const [changes, setChanges] = useState<ApiChange[]>([]);
  const [sampleChanges, setSampleChanges] = useState(previewChanges);
  const [health, setHealth] = useState<HealthResponse>();
  const [runtime, setRuntime] = useState<RuntimeConfig>();
  const [runtimeError, setRuntimeError] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(true);
  const [autoRefresh, setAutoRefresh] = useViewState("app.autoRefresh", false);
  const [refresh, setRefresh] = useState(0);
  const [search, setSearch] = useViewState(`app.search.${page}`, "");
  const [selected, setSelected] = useViewState("app.device", "laptop-a");
  useViewRestoration(`${preview}.${page}.${page === "Device Detail" || page === "Behavioral Analysis" ? selected : ""}`);
  useEffect(() => {
    const reload = () => setRefresh(value => value + 1);
    window.addEventListener("sentinel-device-updated", reload);
    return () => window.removeEventListener("sentinel-device-updated", reload);
  }, []);
  useEffect(() => {
    if (preview) return;
    const controller = new AbortController();
    Promise.allSettled([
      getHealth(controller.signal).then(value => {if (!controller.signal.aborted) setHealth(value);return value;}),
      getDevices(controller.signal).then(value => {if (!controller.signal.aborted) setDevices(value);return value;}),
      getChangeSummaries(controller.signal).then(value => {if (!controller.signal.aborted) setChanges(value);return value;}),
    ])
      .then(([h, d, c]) => {
        if (controller.signal.aborted) return;
        setHealth(h.status === "fulfilled" ? h.value : undefined);
        setDevices(d.status === "fulfilled" ? d.value : []);
        setChanges(c.status === "fulfilled" ? c.value : []);
        const failures = [h, d, c].filter((v) => v.status === "rejected");
        setError(
          failures
            .map((v) =>
              v.status === "rejected" ? String(v.reason.message) : "",
            )
            .join("; "),
        );
      })
      .finally(() => {
        if (!controller.signal.aborted) setBusy(false);
      });
    getRuntime(controller.signal)
      .then((value) => {
        if (!controller.signal.aborted) {
          setRuntime(value);
          setRuntimeError("");
        }
      })
      .catch((e) => {
        if (!controller.signal.aborted) {
          setRuntime(undefined);
          setRuntimeError(
            e instanceof Error ? e.message : "Configuration unavailable",
          );
        }
      });
    return () => controller.abort();
  }, [preview, refresh]);
  useEffect(() => {
    if (preview || !autoRefresh) return;
    const timer = window.setInterval(() => {
      setBusy(true);
      setRefresh((value) => value + 1);
    }, 30000);
    return () => window.clearInterval(timer);
  }, [preview, autoRefresh]);
  const shownDevices = preview ? previewDevices : devices;
  const shownChanges = preview ? sampleChanges : changes;
  const device =
    shownDevices.find((d) => d.deviceId === selected) || shownDevices[0];
  function navigate(next: Page) {
    setPage(next);
  }
  function openDevice(id: string) {
    setSelected(id);
    navigate("Device Detail");
  }
  async function review(id: string, status: ApiChange["status"]) {
    if (preview) {
      setSampleChanges((current) =>
        current.map((c) => (c.id === id ? { ...c, status } : c)),
      );
      return;
    }
    const saved = await updateChange(id, status);
    setChanges((current) => current.map((c) => (c.id === id ? {...saved, evidence: []} : c)));
    setRefresh((current) => current + 1);
  }
  return (
    <div className="sentinel-app">
      <aside className="sidebar">
        <a
          href="#dashboard"
          aria-label="Sentinel dashboard"
          className="brand"
          onClick={(e) => {
            e.preventDefault();
            navigate("Dashboard");
          }}
        >
          <span className="brand-icon">
            <Icon name="shield" />
          </span>
          <span>
            <strong>SENTINEL</strong>
            <small>NET-OPS</small>
          </span>
        </a>
        <nav aria-label="Main navigation">
          {navigation.map(([name, icon]) => (
            <button
              key={name}
              aria-label={name}
              className={
                page === name ||
                (page === "Device Detail" && name === "Devices")
                  ? "nav-item active"
                  : "nav-item"
              }
              onClick={() => navigate(name)}
              aria-current={page === name ? "page" : undefined}
            >
              <Icon name={icon} />
              <span>{name}</span>
            </button>
          ))}
        </nav>
        <div className="sensor">
          <span
            className={`dot ${preview || health?.ready ? "green" : "orange"}`}
          />
          <span>
            {preview
              ? "DESIGN PREVIEW"
              : busy
                ? "CONNECTING"
                : error
                  ? "API UNAVAILABLE"
                  : health?.ready
                    ? "SENTINEL :: READY"
                    : "NOT READY"}
          </span>
          <small>
            {preview
              ? "Sample data · no network capture"
              : health?.environment || "Local API · port 8080"}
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
          <Badge>S-O_LAN_01</Badge>
          <div className="header-controls">
            <button
              type="button"
              className="topbar-diagnostics-btn"
              onClick={() => navigate("Settings")}
              title="Open System Diagnostics & Operational Telemetry"
              aria-label="System Diagnostics"
            >
              <Icon name="activity" size={15} />
              <span>Diagnostics</span>
            </button>
            <label className="search">
              <Icon name="search" size={16} />
              <input
                aria-label="Search network"
                placeholder="Search network..."
                value={search}
                onChange={(e) => setSearch(e.target.value)}
              />
            </label>
            <div className="admin">
              <span className="avatar">A</span>
              <div>
                Admin<small>Local operator</small>
              </div>
            </div>
          </div>
        </header>
        <div className="modebar">
          <span>
            {preview
              ? "Design preview · sample data"
              : "Live API · stored observations"}
          </span>
          <div>
            <button
              className={!preview ? "selected" : ""}
              onClick={() => {
                setPreview(false);
                setError("");
                setHealth(undefined);
                setDevices([]);
                setChanges([]);
                setBusy(true);
                setRefresh((n) => n + 1);
              }}
            >
              Live API
            </button>
            <button
              className={preview ? "selected" : ""}
              onClick={() => {
                setPreview(true);
                setBusy(false);
                setError("");
              }}
            >
              Design preview
            </button>
            {!preview && (
              <label className="auto-refresh">
                <input
                  type="checkbox"
                  checked={autoRefresh}
                  onChange={(e) => setAutoRefresh(e.target.checked)}
                />
                Refresh every 30s
              </label>
            )}
            {!preview && (
              <button
                onClick={() => {
                  setBusy(true);
                  setRefresh((n) => n + 1);
                }}
              >
                Refresh
              </button>
            )}
          </div>
        </div>
        <div className="content" key={`${page}-${preview}`}>
          {!preview && error && (
            <div role="alert" className="notice error">
              Cannot load the API: {error}. Start the Go service and click
              Refresh. Sample data has not been substituted.
            </div>
          )}
          {busy && !preview && (
            <div role="status" className="notice">
              Loading stored network data…
            </div>
          )}
          {page === "Dashboard" && preview && (
            <Dashboard
              devices={shownDevices}
              changes={shownChanges}
              preview={preview}
              search={search}
              onAlerts={() => navigate("Alerts")}
              onDevice={openDevice}
            />
          )}
          {page === "Dashboard" && !preview && (
            <LiveDashboard
              devices={devices}
              changes={changes}
              health={health}
              runtime={runtime}
              apiError={error}
              refresh={refresh}
              search={search}
              onDevice={openDevice}
              onAlerts={() => navigate("Alerts")}
              onSettings={() => navigate("Settings")}
            />
          )}
          {page === "Devices" && (
            <Devices
              devices={shownDevices}
              preview={preview}
              search={search}
              onDevice={openDevice}
            />
          )}
          {page === "Device Detail" && (
            <DeviceDetail
              key={`${preview}-${device?.deviceId}`}
              device={device}
              changes={shownChanges}
              preview={preview}
              onBack={() => navigate("Devices")}
            />
          )}
          {page === "Alerts" && (
            <Alerts
              findingStorage={runtime?.findingStorage}
              devices={shownDevices}
              changes={shownChanges}
              search={search}
              review={review}
              onDevice={openDevice}
              preview={preview}
            />
          )}
          {page === "Network Map" && (
            <NetworkMap
              refresh={refresh}
              devices={shownDevices}
              changes={shownChanges}
              device={device}
              preview={preview}
              search={search}
              onSelect={setSelected}
              onDevice={openDevice}
            />
          )}
          {page === "Behavioral Analysis" && (
            <Analysis
              refresh={refresh}
              key={`${preview}-${device?.deviceId}`}
              device={device}
              devices={shownDevices}
              changes={shownChanges}
              preview={preview}
              onSelect={setSelected}
            />
          )}
          {page === "Settings" &&
            (preview ? (
              <Settings />
            ) : (
              <ServiceSettings
                runtime={runtime}
                error={runtimeError}
                health={health}
              />
            ))}
        </div>
      </main>
    </div>
  );
}

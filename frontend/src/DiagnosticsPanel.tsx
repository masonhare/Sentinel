import {startLiveUpdates} from "./liveUpdates";
import { useCallback, useEffect, useRef, useState } from "react";
import { getDiagnostics } from "./api/client";
import type { ApiDiagnostics } from "./api/types";
import { Badge, Empty, Icon } from "./ui";
import { formatBytes, sanitizeWebhookUrl } from "./diagnosticsUtils";
import Tooltip from "./components/Tooltip";
import "./DiagnosticsPanel.css";

export function DiagnosticsPanel() {
    const [data, setData] = useState<ApiDiagnostics | null>(null);
    const [error, setError] = useState<string | null>(null);
    const [isTabHidden, setIsTabHidden] = useState<boolean>(typeof document !== "undefined" ? document.visibilityState === "hidden" : false);
    const [announcement, setAnnouncement] = useState<string>("");
    // Rate tracking
    const [rates, setRates] = useState<{
        ingestedRate: number;
        droppedRate: number;
    }>({
        ingestedRate: 0,
        droppedRate: 0,
    });
    const prevRef = useRef<{
        ingested: number;
        dropped: number;
        timestamp: number;
    } | null>(null);
    const fetchTelemetries = useCallback(async (signal?: AbortSignal) => {
        try {
            const res = await getDiagnostics(signal);
            const now = Date.now();
            // Calculate rates if previous check exists
            if (prevRef.current && res.collection) {
                const elapsedSec = (now - prevRef.current.timestamp) / 1000;
                if (elapsedSec > 0.5) {
                    const currentTotalDropped = (res.collection.droppedRecords || 0) + (res.collection.capacityRejections || 0);
                    const deltaIngested = res.collection.ingested - prevRef.current.ingested;
                    const deltaDropped = currentTotalDropped - prevRef.current.dropped;
                    setRates({
                        ingestedRate: Math.max(0, Math.round(deltaIngested / elapsedSec)),
                        droppedRate: Math.max(0, Math.round(deltaDropped / elapsedSec)),
                    });
                }
            }
            if (res.collection) {
                prevRef.current = {
                    ingested: res.collection.ingested || 0,
                    dropped: (res.collection.droppedRecords || 0) + (res.collection.capacityRejections || 0),
                    timestamp: now,
                };
            }
            setData(res);
            setError(null);
            setAnnouncement(`Diagnostics updated at ${new Date().toLocaleTimeString()}`);
        }
        catch (err: unknown) {
            if (signal?.aborted)
                return;
            const msg = err instanceof Error ? err.message : "Failed to load diagnostics";
            setError(msg);
            setAnnouncement(`Error fetching diagnostics: ${msg}`);
        }
    }, []);
    // Monitor visibility state to pause/resume polling
    useEffect(() => {
        if (typeof document === "undefined")
            return;
        const handleVisibilityChange = () => {
            const hidden = document.visibilityState === "hidden";
            setIsTabHidden(hidden);
        };
        document.addEventListener("visibilitychange", handleVisibilityChange);
        return () => {
            document.removeEventListener("visibilitychange", handleVisibilityChange);
        };
    }, []);
    useEffect(() => {
        const controller = new AbortController();
        const stop = startLiveUpdates(() => fetchTelemetries(controller.signal),controller.signal);
        return () => {stop();controller.abort();};
    }, [fetchTelemetries]);
    // Derived Collection metrics
    const collection = data?.collection;
    const bufferEntries = collection?.bufferEntries ?? 0;
    const bufferCapacity = collection?.bufferCapacity ?? 1;
    const bufferUtil = collection?.bufferUtilizationPercent !== undefined && collection.bufferUtilizationPercent >= 0
        ? collection.bufferUtilizationPercent
        : bufferCapacity > 0
            ? (bufferEntries / bufferCapacity) * 100
            : 0;
    const isBufferWarning = bufferUtil >= 80;
    // Derived Storage metrics
    const storage = data?.storage;
    const walRatio = storage && storage.databaseBytes > 0
        ? ((storage.walBytes / storage.databaseBytes) * 100).toFixed(1)
        : "0.0";
    // Derived Alert Dispatcher metrics
    const dispatcher = data?.dispatcher;
    const webhookSuccessRate = dispatcher && dispatcher.webhookAttempts > 0
        ? `${((dispatcher.webhookDelivered / dispatcher.webhookAttempts) * 100).toFixed(1)}%`
        : "No attempts";
    return (<section className="panel diagnostics-panel" aria-label="System Diagnostics & Operational Telemetry">
      <div className="diagnostics-panel-header">
        <div className="diagnostics-title-group">
          <span className={`diagnostics-pulse-dot ${error ? "error" : isTabHidden ? "paused" : ""}`} title={error
            ? "Telemetry error"
            : isTabHidden
                ? "Paused (tab backgrounded)"
                : "Live telemetry updates"}/>
          <h3>
            <Icon name="activity"/>
            <span>Operational Diagnostics &amp; Telemetry</span>
          </h3>
          <Badge tone={error ? "orange" : isTabHidden ? "yellow" : "teal"}>
            {error ? "Degraded" : isTabHidden ? "Tab Inactive (Paused)" : "Realtime Pipeline"}
          </Badge>
        </div>

        <div className="diagnostics-controls">
          <small>Live updates</small>
          {data?.checkedAt && (<small className="faint" title={`Started at: ${data.startedAt}`}>
              Updated: {new Date(data.checkedAt).toLocaleTimeString()}
            </small>)}
        </div>
      </div>

      <div role="status" aria-live="polite" className="sr-only diagnostics-sr-announcements">
        {announcement}
      </div>

      {error && (<div className="notice error" role="alert">
          <strong>Diagnostics Error:</strong> {error}
        </div>)}

      {!data && <Empty>{error ? "Diagnostics could not be loaded. Sentinel will retry automatically when the backend is available." : "Loading diagnostics…"}</Empty>}
      {data && (<div className="diagnostics-grid">
          {/* 1. Collection Telemetry Card */}
          <div className="diagnostics-card" data-testid="collection-telemetry">
            <div className="diagnostics-card-header">
              <h4 className="diagnostics-card-title">
                <Icon name="sparkles" size={17}/>
                <span>Collection Telemetry</span>
              </h4>
              <Badge tone={collection?.running ? "green" : "muted"}>
                {collection?.running ? "Collector Active" : "Collector Idle"}
              </Badge>
            </div>

            {/* Streaming buffer gauge */}
            <div className="buffer-gauge-wrap">
              <div className="buffer-gauge-header">
                <strong>Streaming Buffer Capacity</strong>
                <span style={{
                color: isBufferWarning ? "var(--orange)" : "var(--teal)",
                fontWeight: 600,
            }}>
                  {bufferCapacity > 0 ? `${bufferEntries.toLocaleString()} / ${bufferCapacity.toLocaleString()} entries (${bufferUtil.toFixed(1)}%)` : "Not available from this source"}
                </span>
              </div>

              <div className="buffer-gauge-track" role="meter" aria-label="Streaming buffer capacity utilization" aria-valuenow={Math.round(bufferUtil)} aria-valuemin={0} aria-valuemax={100} aria-valuetext={`${bufferEntries.toLocaleString()} of ${bufferCapacity.toLocaleString()} entries (${bufferUtil.toFixed(1)}%)`}>
                <div className={`buffer-gauge-bar ${isBufferWarning ? "warning" : ""}`} style={{ width: `${Math.min(100, Math.max(0, bufferUtil))}%` }}/>
              </div>

              <div className="buffer-gauge-subtext">
                <span>Flush cadence: {collection?.flushInterval || "5s"}</span>
                <span>Flush failures: {collection?.flushFailures ?? 0}</span>
              </div>

              {isBufferWarning && (<div className="buffer-warning-banner" role="alert">
                  <Icon name="alerts" size={16}/>
                  <span>
                    <strong>Warning: Buffer utilization exceeds 80%.</strong> High packet arrival
                    rate may cause drop events.
                  </span>
                </div>)}
            </div>

            {/* Ingestion & Drop counters with rate per second */}
            <div className="telemetry-kv-grid">
              <div className="telemetry-kv-item">
                <span className="telemetry-kv-label">Ingested {collection?.unit || "Packets"}</span>
                <span className="telemetry-kv-value">
                  {(collection?.ingested ?? 0).toLocaleString()}
                </span>
                <span className="telemetry-kv-meta">
                  Live Rate: <strong>{rates.ingestedRate.toLocaleString()}</strong> /sec
                </span>
              </div>

              <div className="telemetry-kv-item">
                <span className="telemetry-kv-label">Dropped Observations</span>
                <span className="telemetry-kv-value" style={{
                color: (collection?.droppedRecords ?? 0) > 0 ? "var(--orange)" : "var(--text-primary)",
            }}>
                  {((collection?.droppedRecords ?? 0) + (collection?.capacityRejections ?? 0)).toLocaleString()}
                </span>
                <span className="telemetry-kv-meta">
                  Live Rate: <strong>{rates.droppedRate.toLocaleString()}</strong> /sec
                </span>
              </div>

              <div className="telemetry-kv-item full-width">
                <span className="telemetry-kv-label">Collector Details <Tooltip content="Network traffic collection engine. Collects IP packets, ARP, ICMP, and flow metrics across local interfaces." /></span>
                <span className="telemetry-kv-meta"><span>{collection?.note || "Standard collector"}</span><br />Capture-driver drops: {collection?.driverDropsAvailable ? "Source available" : "Not measured"}<br />Receiver socket drops: {collection?.socketDropsAvailable ? `${collection.socketDrops ?? 0} · ${collection.socketDropSource}` : "Not measured on this source/platform"}</span>
              </div>
            </div>
          </div>

          {/* 2. Storage Telemetry Card */}
          <div className="diagnostics-card" data-testid="storage-telemetry">
            <div className="diagnostics-card-header">
              <h4 className="diagnostics-card-title">
                <Icon name="database" size={17}/>
                <span>Storage Telemetry</span>
              </h4>
              <Badge tone="teal">
                {storage?.mode === "sqlite" ? "SQLite WAL Engine" : storage?.mode || "Memory"}
              </Badge>
            </div>

            <div className="telemetry-kv-grid">
              <div className="telemetry-kv-item">
                <span className="telemetry-kv-label">Database File Size</span>
                <span className="telemetry-kv-value">{formatBytes(storage?.databaseBytes ?? 0)}</span>
                <span className="telemetry-kv-meta">
                  Connections: {storage?.openConnections ?? 0} open, {storage?.inUseConnections ?? 0} in-use
                </span>
              </div>

              <div className="telemetry-kv-item">
                <span className="telemetry-kv-label">WAL Growth Indicator <Tooltip content="Write-Ahead Logging (WAL) journal file. Periodically checkpointed back into the primary SQLite database." /></span>
                <span className="telemetry-kv-value">{formatBytes(storage?.walBytes ?? 0)}</span>
                <span className="telemetry-kv-meta">
                  {storage && storage.walBytes > 0 ? (<Badge tone={storage.walBytes > 10 * 1024 * 1024 ? "yellow" : "teal"}>
                      WAL {walRatio}% of DB
                    </Badge>) : (<Badge tone="green">Checkpointed (0 B)</Badge>)}
                </span>
              </div>

              <div className="telemetry-kv-item full-width">
                <span className="telemetry-kv-label">Storage Row Counts</span>
                <div className="rows-counts-list">
                  <div className="row-count-chip">
                    <small>Observations</small>
                    <strong>{(storage?.rows?.observations ?? 0).toLocaleString()}</strong>
                  </div>
                  <div className="row-count-chip">
                    <small>Baselines</small>
                    <strong>{(storage?.rows?.baseline_snapshots ?? 0).toLocaleString()}</strong>
                  </div>
                  <div className="row-count-chip">
                    <small>Findings</small>
                    <strong>{(storage?.rows?.behavioral_changes ?? 0).toLocaleString()}</strong>
                  </div>
                  <div className="row-count-chip">
                    <small>Learning State</small>
                    <strong>{(storage?.rows?.live_learning_state ?? 0).toLocaleString()}</strong>
                  </div>
                </div>
              </div>

              <div className="telemetry-kv-item full-width">
                <span className="telemetry-kv-label">Vacuum &amp; Retention Status</span>
                <div style={{ display: "flex", flexDirection: "column", gap: 6, marginTop: 4 }}>
                  <div style={{ display: "flex", justifyContent: "space-between", fontSize: 12 }}>
                    <span style={{ color: "var(--text-muted)" }}>Vacuum Mode:</span>
                    <span>
                      {storage?.vacuumStatus === "incremental_page_reuse"
                ? "Incremental page reuse (WAL mode)"
                : storage?.vacuumStatus || "Page reuse"}
                      {storage?.freelistPages ? ` (${storage.freelistPages} freelist pages)` : ""}
                    </span>
                  </div>
                  <div style={{ display: "flex", justifyContent: "space-between", fontSize: 12 }}>
                    <span style={{ color: "var(--text-muted)" }}>Retention Policy:</span>
                    <strong style={{ color: "var(--teal)" }}>
                      {storage?.retentionStatus || "Configured per environment"}
                    </strong>
                  </div>
                </div>
              </div>
            </div>
          </div>

          {/* 3. Alert Dispatcher Telemetry Card */}
          <div className="diagnostics-card" data-testid="dispatcher-telemetry">
            <div className="diagnostics-card-header">
              <h4 className="diagnostics-card-title">
                <Icon name="alerts" size={17}/>
                <span>Alert Dispatcher Telemetry</span>
              </h4>
              <Badge tone={(dispatcher?.webhookFailed ?? 0) > 0 ? "yellow" : "green"}>
                {webhookSuccessRate}{dispatcher?.webhookAttempts ? " Delivered" : ""}{dispatcher?.simulated ? " · simulated" : ""}
              </Badge>
            </div>

            <div className="telemetry-kv-grid">
              <div className="telemetry-kv-item">
                <span className="telemetry-kv-label">Delivery Counters</span>
                <div style={{ display: "flex", gap: 12, marginTop: 4 }}>
                  <div>
                    <span style={{ fontSize: 10, color: "var(--text-muted)", display: "block" }}>
                      QUEUED
                    </span>
                    <strong style={{ fontFamily: "monospace", fontSize: 15 }}>
                      {(dispatcher?.alertsQueued ?? 0).toLocaleString()}
                    </strong>
                  </div>
                  <div>
                    <span style={{ fontSize: 10, color: "var(--green)", display: "block" }}>
                      DELIVERED
                    </span>
                    <strong style={{
                fontFamily: "monospace",
                fontSize: 15,
                color: "var(--green)",
            }}>
                      {(dispatcher?.webhookDelivered ?? 0).toLocaleString()}
                    </strong>
                  </div>
                  <div>
                    <span style={{ fontSize: 10, color: "var(--orange)", display: "block" }}>
                      FAILED
                    </span>
                    <strong style={{
                fontFamily: "monospace",
                fontSize: 15,
                color: (dispatcher?.webhookFailed ?? 0) > 0
                    ? "var(--orange)"
                    : "var(--text-primary)",
            }}>
                      {(dispatcher?.webhookFailed ?? 0).toLocaleString()}
                    </strong>
                  </div>
                </div>
              </div>

              <div className="telemetry-kv-item">
                <span className="telemetry-kv-label">HTTP Latency &amp; Last Delivery</span>
                <span className="telemetry-kv-value">
                  {(dispatcher?.lastAttemptLatencyMs ?? 0) > 0
                ? `${(dispatcher?.lastAttemptLatencyMs ?? 0).toFixed(1)} ms`
                : "—"}
                </span>
                <span className="telemetry-kv-meta">
                  Last:{" "}
                  {dispatcher?.lastDeliveryAt && !dispatcher.lastDeliveryAt.startsWith("0001")
                ? new Date(dispatcher.lastDeliveryAt).toLocaleTimeString()
                : "No deliveries yet"}
                </span>
              </div>

              <div className="telemetry-kv-item full-width">
                <span className="telemetry-kv-label">Webhook destination (sanitized)</span>
                <div className="sanitized-url-preview" title="Webhook destination with sensitive tokens and credentials redacted">
                  {sanitizeWebhookUrl(dispatcher?.targetUrl)}
                </div>
                {dispatcher?.lastError && <small>Last failure: {dispatcher.lastError}</small>}
              </div>
            </div>
          </div>
        </div>)}
    </section>);
}

export default DiagnosticsPanel;

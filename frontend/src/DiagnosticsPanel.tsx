import { useCallback, useEffect, useRef, useState } from "react";
import { getDiagnostics } from "./api/client";
import type { ApiDiagnostics } from "./api/types";
import { Badge, Icon } from "./ui";
import "./DiagnosticsPanel.css";

export function formatBytes(b: number): string {
  if (b === 0) return "0 B";
  if (b < 1024) return `${b} B`;
  const kb = b / 1024;
  if (kb < 1024) return `${kb.toFixed(1)} KB`;
  const mb = kb / 1024;
  if (mb < 1024) return `${mb.toFixed(1)} MB`;
  const gb = mb / 1024;
  return `${gb.toFixed(2)} GB`;
}

export function sanitizeWebhookUrl(url?: string): string {
  if (!url || !url.trim()) return "None configured (stdout log sink only)";
  try {
    const parsed = new URL(url);
    if (parsed.password) {
      parsed.password = "••••••••";
    }
    // Mask Slack/webhook path tokens if present
    if (parsed.pathname.includes("/services/")) {
      const parts = parsed.pathname.split("/");
      if (parts.length >= 4) {
        for (let i = 3; i < parts.length; i++) {
          if (parts[i].length > 4) {
            parts[i] = parts[i].slice(0, 2) + "••••••••";
          }
        }
        parsed.pathname = parts.join("/");
      }
    }
    // Mask query params containing secrets/tokens
    const sensitive = ["token", "key", "secret", "auth", "api_key", "apikey", "webhook"];
    for (const [key] of parsed.searchParams) {
      if (sensitive.some((s) => key.toLowerCase().includes(s))) {
        parsed.searchParams.set(key, "••••••••");
      }
    }
    return decodeURI(parsed.toString());
  } catch {
    if (url.length > 24) {
      return url.slice(0, 16) + "••••••••" + url.slice(-4);
    }
    return url;
  }
}

// Sample fallback for preview / offline demo mode
const previewDiagnostics: ApiDiagnostics = {
  startedAt: new Date(Date.now() - 3600000 * 4).toISOString(),
  checkedAt: new Date().toISOString(),
  uptimeSeconds: 14400,
  collection: {
    available: true,
    running: true,
    unit: "packets",
    ingested: 48920,
    capacityRejections: 0,
    droppedRecords: 12,
    flushFailures: 0,
    bufferEntries: 2450,
    bufferCapacity: 10000,
    bufferUtilizationPercent: 24.5,
    flushInterval: "5s",
    driverDropsAvailable: true,
    note: "PCAP packet capture active on interface eth0",
  },
  storage: {
    mode: "sqlite",
    databaseBytes: 14680064,
    walBytes: 2097152,
    rows: {
      observations: 18450,
      baseline_snapshots: 42,
      behavioral_changes: 8,
      live_learning_state: 1,
      imported_batches: 3,
    },
    openConnections: 3,
    inUseConnections: 1,
    connectionWaitCount: 0,
    connectionWaitSeconds: 0,
    freelistPages: 18,
    vacuumStatus: "incremental_page_reuse",
    retentionDays: 30,
    retentionStatus: "Active: 30 days (cleanup every 24h0m0s)",
  },
  dispatcher: {
    alertsQueued: 8,
    webhookAttempts: 8,
    webhookDelivered: 8,
    webhookFailed: 0,
    lastAttemptAt: new Date(Date.now() - 120000).toISOString(),
    lastDeliveryAt: new Date(Date.now() - 120000).toISOString(),
    lastAttemptLatencyMs: 42.6,
    targetUrl: "https://hooks.slack.com/services/T00000000/B00000000/XXXXXXXXXXXXXXXXXXXXXXXX",
  },
  errors: [],
};

export type DiagnosticsPanelProps = {
  preview?: boolean;
};

export function DiagnosticsPanel({ preview = false }: DiagnosticsPanelProps) {
  const [data, setData] = useState<ApiDiagnostics | null>(preview ? previewDiagnostics : null);
  const [loading, setLoading] = useState<boolean>(!preview);
  const [error, setError] = useState<string | null>(null);
  const [autoRefresh, setAutoRefresh] = useState<boolean>(true);
  const [isTabHidden, setIsTabHidden] = useState<boolean>(
    typeof document !== "undefined" ? document.visibilityState === "hidden" : false,
  );
  const [announcement, setAnnouncement] = useState<string>("");

  // Rate tracking
  const [rates, setRates] = useState<{ ingestedRate: number; droppedRate: number }>({
    ingestedRate: 0,
    droppedRate: 0,
  });

  const prevRef = useRef<{
    ingested: number;
    dropped: number;
    timestamp: number;
  } | null>(null);

  const fetchTelemetries = useCallback(
    async (signal?: AbortSignal) => {
      if (preview) {
        setData(previewDiagnostics);
        setLoading(false);
        return;
      }
      try {
        setLoading(true);
        const res = await getDiagnostics(signal);
        const now = Date.now();

        // Calculate rates if previous check exists
        if (prevRef.current && res.collection) {
          const elapsedSec = (now - prevRef.current.timestamp) / 1000;
          if (elapsedSec > 0.5) {
            const currentTotalDropped =
              (res.collection.droppedRecords || 0) + (res.collection.capacityRejections || 0);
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
            dropped:
              (res.collection.droppedRecords || 0) + (res.collection.capacityRejections || 0),
            timestamp: now,
          };
        }

        setData(res);
        setError(null);
        setAnnouncement(`Diagnostics updated at ${new Date().toLocaleTimeString()}`);
      } catch (err: unknown) {
        if (signal?.aborted) return;
        const msg = err instanceof Error ? err.message : "Failed to load diagnostics";
        setError(msg);
        setAnnouncement(`Error fetching diagnostics: ${msg}`);
      } finally {
        setLoading(false);
      }
    },
    [preview],
  );

  // Monitor visibility state to pause/resume polling
  useEffect(() => {
    if (typeof document === "undefined") return;

    const handleVisibilityChange = () => {
      const hidden = document.visibilityState === "hidden";
      setIsTabHidden(hidden);
      if (!hidden && autoRefresh) {
        fetchTelemetries();
      }
    };

    document.addEventListener("visibilitychange", handleVisibilityChange);
    return () => {
      document.removeEventListener("visibilitychange", handleVisibilityChange);
    };
  }, [autoRefresh, fetchTelemetries]);

  // Periodic polling interval (5 seconds cadence)
  useEffect(() => {
    if (preview) return;
    const controller = new AbortController();
    fetchTelemetries(controller.signal);

    if (!autoRefresh) {
      return () => controller.abort();
    }

    const interval = setInterval(() => {
      if (typeof document !== "undefined" && document.visibilityState !== "hidden") {
        fetchTelemetries();
      }
    }, 5000);

    return () => {
      controller.abort();
      clearInterval(interval);
    };
  }, [autoRefresh, preview, fetchTelemetries]);

  // Derived Collection metrics
  const collection = data?.collection;
  const bufferEntries = collection?.bufferEntries ?? 0;
  const bufferCapacity = collection?.bufferCapacity ?? 1;
  const bufferUtil =
    collection?.bufferUtilizationPercent !== undefined && collection.bufferUtilizationPercent >= 0
      ? collection.bufferUtilizationPercent
      : bufferCapacity > 0
        ? (bufferEntries / bufferCapacity) * 100
        : 0;
  const isBufferWarning = bufferUtil >= 80;

  // Derived Storage metrics
  const storage = data?.storage;
  const walRatio =
    storage && storage.databaseBytes > 0
      ? ((storage.walBytes / storage.databaseBytes) * 100).toFixed(1)
      : "0.0";

  // Derived Alert Dispatcher metrics
  const dispatcher = data?.dispatcher;
  const webhookSuccessRate =
    dispatcher && dispatcher.webhookAttempts > 0
      ? `${((dispatcher.webhookDelivered / dispatcher.webhookAttempts) * 100).toFixed(1)}%`
      : "100%";

  return (
    <section
      className="panel diagnostics-panel"
      aria-label="System Diagnostics & Operational Telemetry"
    >
      <div className="diagnostics-panel-header">
        <div className="diagnostics-title-group">
          <span
            className={`diagnostics-pulse-dot ${error ? "error" : isTabHidden || !autoRefresh ? "paused" : ""}`}
            title={
              error
                ? "Telemetry error"
                : isTabHidden
                  ? "Paused (tab backgrounded)"
                  : !autoRefresh
                    ? "Auto-refresh paused"
                    : "Live telemetry streaming (5s interval)"
            }
          />
          <h3>
            <Icon name="activity" />
            <span>Operational Diagnostics &amp; Telemetry</span>
          </h3>
          <Badge tone={error ? "orange" : isTabHidden ? "yellow" : "teal"}>
            {error ? "Degraded" : isTabHidden ? "Tab Inactive (Paused)" : "Realtime Pipeline"}
          </Badge>
        </div>

        <div className="diagnostics-controls">
          <label className="auto-refresh" style={{ cursor: "pointer" }}>
            <input
              type="checkbox"
              checked={autoRefresh}
              onChange={(e) => setAutoRefresh(e.target.checked)}
              aria-label="Toggle 5-second automatic refresh"
            />
            <span>Auto-refresh (5s)</span>
          </label>

          <button
            type="button"
            className="text-button"
            onClick={() => fetchTelemetries()}
            disabled={loading}
            aria-label="Refresh diagnostics now"
            style={{ display: "inline-flex", alignItems: "center", gap: 4 }}
          >
            <span>{loading ? "Refreshing..." : "Refresh now"}</span>
          </button>

          {data?.checkedAt && (
            <small className="faint" title={`Started at: ${data.startedAt}`}>
              Updated: {new Date(data.checkedAt).toLocaleTimeString()}
            </small>
          )}
        </div>
      </div>

      <div role="status" aria-live="polite" className="sr-only" style={{ display: "none" }}>
        {announcement}
      </div>

      {error && (
        <div className="notice error" role="alert">
          <strong>Diagnostics Error:</strong> {error}
        </div>
      )}

      {data && (
        <div className="diagnostics-grid">
          {/* 1. Collection Telemetry Card */}
          <div className="diagnostics-card" data-testid="collection-telemetry">
            <div className="diagnostics-card-header">
              <h4 className="diagnostics-card-title">
                <Icon name="sparkles" size={17} />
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
                <span
                  style={{
                    color: isBufferWarning ? "var(--orange)" : "var(--teal)",
                    fontWeight: 600,
                  }}
                >
                  {bufferEntries.toLocaleString()} / {bufferCapacity.toLocaleString()} entries (
                  {bufferUtil.toFixed(1)}%)
                </span>
              </div>

              <div
                className="buffer-gauge-track"
                role="meter"
                aria-label="Streaming buffer capacity utilization"
                aria-valuenow={Math.round(bufferUtil)}
                aria-valuemin={0}
                aria-valuemax={100}
                aria-valuetext={`${bufferEntries.toLocaleString()} of ${bufferCapacity.toLocaleString()} entries (${bufferUtil.toFixed(1)}%)`}
              >
                <div
                  className={`buffer-gauge-bar ${isBufferWarning ? "warning" : ""}`}
                  style={{ width: `${Math.min(100, Math.max(0, bufferUtil))}%` }}
                />
              </div>

              <div className="buffer-gauge-subtext">
                <span>Flush cadence: {collection?.flushInterval || "5s"}</span>
                <span>Flush failures: {collection?.flushFailures ?? 0}</span>
              </div>

              {isBufferWarning && (
                <div className="buffer-warning-banner" role="alert">
                  <Icon name="alerts" size={16} />
                  <span>
                    <strong>Warning: Buffer utilization exceeds 80%.</strong> High packet arrival
                    rate may cause drop events.
                  </span>
                </div>
              )}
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
                <span
                  className="telemetry-kv-value"
                  style={{
                    color:
                      (collection?.droppedRecords ?? 0) > 0 ? "var(--orange)" : "var(--text-primary)",
                  }}
                >
                  {(
                    (collection?.droppedRecords ?? 0) + (collection?.capacityRejections ?? 0)
                  ).toLocaleString()}
                </span>
                <span className="telemetry-kv-meta">
                  Live Rate: <strong>{rates.droppedRate.toLocaleString()}</strong> /sec
                </span>
              </div>

              <div className="telemetry-kv-item full-width">
                <span className="telemetry-kv-label">Collector Details</span>
                <span className="telemetry-kv-meta">{collection?.note || "Standard collector"}</span>
              </div>
            </div>
          </div>

          {/* 2. Storage Telemetry Card */}
          <div className="diagnostics-card" data-testid="storage-telemetry">
            <div className="diagnostics-card-header">
              <h4 className="diagnostics-card-title">
                <Icon name="database" size={17} />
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
                <span className="telemetry-kv-label">WAL Growth Indicator</span>
                <span className="telemetry-kv-value">{formatBytes(storage?.walBytes ?? 0)}</span>
                <span className="telemetry-kv-meta">
                  {storage && storage.walBytes > 0 ? (
                    <Badge tone={storage.walBytes > 10 * 1024 * 1024 ? "yellow" : "teal"}>
                      WAL {walRatio}% of DB
                    </Badge>
                  ) : (
                    <Badge tone="green">Checkpointed (0 B)</Badge>
                  )}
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
                <Icon name="alerts" size={17} />
                <span>Alert Dispatcher Telemetry</span>
              </h4>
              <Badge tone={(dispatcher?.webhookFailed ?? 0) > 0 ? "yellow" : "green"}>
                {webhookSuccessRate} Delivered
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
                    <strong
                      style={{
                        fontFamily: "monospace",
                        fontSize: 15,
                        color: "var(--green)",
                      }}
                    >
                      {(dispatcher?.webhookDelivered ?? 0).toLocaleString()}
                    </strong>
                  </div>
                  <div>
                    <span style={{ fontSize: 10, color: "var(--orange)", display: "block" }}>
                      FAILED
                    </span>
                    <strong
                      style={{
                        fontFamily: "monospace",
                        fontSize: 15,
                        color:
                          (dispatcher?.webhookFailed ?? 0) > 0
                            ? "var(--orange)"
                            : "var(--text-primary)",
                      }}
                    >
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
                  {dispatcher?.lastDeliveryAt
                    ? new Date(dispatcher.lastDeliveryAt).toLocaleTimeString()
                    : "No deliveries yet"}
                </span>
              </div>

              <div className="telemetry-kv-item full-width">
                <span className="telemetry-kv-label">Target Webhook URL Preview (Sanitized)</span>
                <div
                  className="sanitized-url-preview"
                  title="Webhook destination with sensitive tokens and credentials redacted"
                >
                  {sanitizeWebhookUrl(dispatcher?.targetUrl)}
                </div>
              </div>
            </div>
          </div>
        </div>
      )}
    </section>
  );
}

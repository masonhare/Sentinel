import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, waitFor, fireEvent, act } from "@testing-library/react";
import { DiagnosticsPanel } from "./DiagnosticsPanel";
import { formatBytes, sanitizeWebhookUrl } from "./diagnosticsUtils";
import * as client from "./api/client";
import { notifyLiveUpdate } from "./liveUpdates";
import type { ApiDiagnostics } from "./api/types";
vi.mock("./api/client", () => ({
    getDiagnostics: vi.fn(),
}));
const mockDiagnosticsNormal: ApiDiagnostics = {
    startedAt: "2026-11-03T00:00:00Z",
    checkedAt: "2026-11-03T02:00:00Z",
    uptimeSeconds: 7200,
    collection: {
        available: true,
        running: true,
        unit: "packets",
        ingested: 50000,
        capacityRejections: 0,
        droppedRecords: 10,
        flushFailures: 0,
        bufferEntries: 2500,
        bufferCapacity: 10000,
        bufferUtilizationPercent: 25.0,
        flushInterval: "5s",
        driverDropsAvailable: true,
        note: "PCAP packet capture active on eth0",
    },
    storage: {
        mode: "sqlite",
        databaseBytes: 15728640, // 15 MB
        walBytes: 1048576, // 1 MB
        rows: {
            observations: 12000,
            baseline_snapshots: 45,
            behavioral_changes: 7,
            live_learning_state: 2,
        },
        openConnections: 4,
        inUseConnections: 1,
        connectionWaitCount: 0,
        connectionWaitSeconds: 0,
        freelistPages: 12,
        vacuumStatus: "incremental_page_reuse",
        retentionDays: 30,
        retentionStatus: "Active: 30 days (cleanup every 24h0m0s)",
    },
    dispatcher: {
        alertsQueued: 5,
        webhookAttempts: 5,
        webhookDelivered: 5,
        webhookFailed: 0,
        lastAttemptAt: "2026-11-03T01:50:00Z",
        lastDeliveryAt: "2026-11-03T01:50:00Z",
        lastAttemptLatencyMs: 38.4,
        targetUrl: "https://hooks.slack.com/services/T123/B456/SECRETTOKEN789",
    },
    errors: [],
};
const mockDiagnosticsWarning: ApiDiagnostics = {
    ...mockDiagnosticsNormal,
    collection: {
        ...mockDiagnosticsNormal.collection,
        bufferEntries: 8500,
        bufferCapacity: 10000,
        bufferUtilizationPercent: 85.0,
    },
};
describe("DiagnosticsPanel Telemetry View", () => {
 it("distinguishes measured receiver loss from unavailable capture-driver loss",async()=>{
 vi.mocked(client.getDiagnostics).mockResolvedValue({...mockDiagnosticsNormal,collection:{...mockDiagnosticsNormal.collection,driverDropsAvailable:false,socketDropsAvailable:true,socketDrops:7,socketDropSource:"Linux SO_RXQ_OVFL"}});
 render(<DiagnosticsPanel/>);
 expect(await screen.findByText(/Receiver socket drops: 7/)).toHaveTextContent("Capture-driver drops: Not measured");
 });
    it("labels missing buffer telemetry rather than claiming zero capacity", async () => {
        vi.mocked(client.getDiagnostics).mockResolvedValue({...mockDiagnosticsNormal, collection: {...mockDiagnosticsNormal.collection, available: false, bufferEntries: 0, bufferCapacity: 0}});
        render(<DiagnosticsPanel />);
        expect(await screen.findByText("Not available from this source")).toBeInTheDocument();
        expect(screen.queryByText(/0 \/ 0 entries/)).not.toBeInTheDocument();
    });
    beforeEach(() => {
        vi.clearAllMocks();
    });
    afterEach(() => {
        vi.restoreAllMocks();
    });
    it("renders collection, storage, and alert dispatcher telemetry cards", async () => {
        vi.mocked(client.getDiagnostics).mockResolvedValue(mockDiagnosticsNormal);
        render(<DiagnosticsPanel />);
        expect(await screen.findByTestId("collection-telemetry")).toBeInTheDocument();
        expect(screen.getByTestId("storage-telemetry")).toBeInTheDocument();
        expect(screen.getByTestId("dispatcher-telemetry")).toBeInTheDocument();
        // Verify Collection metrics
        expect(screen.getByText("Streaming Buffer Capacity")).toBeInTheDocument();
        expect(screen.getByText(/2,500 \/ 10,000 entries/)).toBeInTheDocument();
        expect(screen.getByText("Flush cadence: 5s")).toBeInTheDocument();
        expect(screen.getByText("PCAP packet capture active on eth0")).toBeInTheDocument();
        // Verify Storage metrics
        expect(screen.getByText("15.0 MB")).toBeInTheDocument(); // DB size
        expect(screen.getByText("1.0 MB")).toBeInTheDocument(); // WAL size
        expect(screen.getByText("12,000")).toBeInTheDocument(); // observations
        expect(screen.getByText("45")).toBeInTheDocument(); // baselines
        expect(screen.getByText("7")).toBeInTheDocument(); // findings
        expect(screen.getByText("Active: 30 days (cleanup every 24h0m0s)")).toBeInTheDocument();
        // Verify Dispatcher metrics
        expect(screen.getByText("38.4 ms")).toBeInTheDocument();
        expect(screen.getByText("100.0% Delivered")).toBeInTheDocument();
    });
    it("displays buffer warning notice when buffer utilization exceeds 80%", async () => {
        vi.mocked(client.getDiagnostics).mockResolvedValue(mockDiagnosticsWarning);
        render(<DiagnosticsPanel />);
        expect(await screen.findByText(/Warning: Buffer utilization exceeds 80%/)).toBeInTheDocument();
        expect(screen.getByText(/8,500 \/ 10,000 entries \(85.0%\)/)).toBeInTheDocument();
        const meter = screen.getByRole("meter");
        expect(meter).toHaveAttribute("aria-valuenow", "85");
    });
    it("calculates packet ingestion rate and dropped rate across polling refreshes", async () => {
        const firstCall = { ...mockDiagnosticsNormal };
        const secondCall: ApiDiagnostics = {
            ...mockDiagnosticsNormal,
            collection: {
                ...mockDiagnosticsNormal.collection,
                ingested: 51000, // +1000 in 1 second
                droppedRecords: 15, // +5
            },
        };
        let callCount = 0;
        vi.mocked(client.getDiagnostics).mockImplementation(() => {
            callCount++;
            return Promise.resolve(callCount === 1 ? firstCall : secondCall);
        });
        // Mock Date.now to control elapsedSec
        const nowSpy = vi.spyOn(Date, "now");
        nowSpy.mockReturnValue(1000000);
        render(<DiagnosticsPanel />);
        expect(await screen.findByText("50,000")).toBeInTheDocument();
        nowSpy.mockReturnValue(1002000);
        // The shared update clock revalidates without a refresh button.
        expect(screen.queryByRole("button", {name: /refresh diagnostics now/i})).not.toBeInTheDocument();
        await act(async () => { await new Promise(resolve => setTimeout(resolve, 1100)); });
        // Wait for the rate to calculate: (51000 - 50000) / 2s = 500 /s
        await waitFor(() => {
            expect(screen.getByText("500")).toBeInTheDocument();
        });
    });
    it("pauses polling when document visibilityState is hidden and resumes when visible", async () => {
        vi.useFakeTimers();
        vi.mocked(client.getDiagnostics).mockResolvedValue(mockDiagnosticsNormal);
        render(<DiagnosticsPanel />);
        await act(async () => {
            await Promise.resolve();
        });
        expect(client.getDiagnostics).toHaveBeenCalledTimes(1);
        // Set tab hidden
        await act(async () => {
            Object.defineProperty(document, "visibilityState", {
                configurable: true,
                value: "hidden",
            });
            fireEvent(document, new Event("visibilitychange"));
            await Promise.resolve();
        });
        // Advance 10 seconds while hidden -> no extra calls
        await act(async () => {
            vi.advanceTimersByTime(10000);
            await Promise.resolve();
        });
        expect(client.getDiagnostics).toHaveBeenCalledTimes(1);
        // Set tab visible again
        await act(async () => {
            Object.defineProperty(document, "visibilityState", {
                configurable: true,
                value: "visible",
            });
            fireEvent(document, new Event("visibilitychange"));
            await Promise.resolve();
        });
        // Immediately resumes and calls fetch
        expect(client.getDiagnostics).toHaveBeenCalledTimes(2);
        vi.useRealTimers();
    });
    it("recovers from an initial diagnostics failure automatically without a retry control", async () => {
        vi.mocked(client.getDiagnostics).mockRejectedValueOnce(new Error("Backend offline")).mockResolvedValue(mockDiagnosticsNormal);
        render(<DiagnosticsPanel />);
        expect(await screen.findByText(/Sentinel will retry automatically/)).toBeInTheDocument();
        expect(screen.queryByRole("button", { name: /try again|refresh/i })).not.toBeInTheDocument();
        await act(async () => { notifyLiveUpdate(); });
        expect(await screen.findByTestId("collection-telemetry")).toBeInTheDocument();
        expect(screen.queryByText(/Sentinel will retry automatically/)).not.toBeInTheDocument();
    });
    it("sanitizes target webhook URL to protect sensitive tokens", () => {
        // Slack token URL
        const slackUrl = "https://hooks.slack.com/services/T00000000/B00000000/SECRETTOKEN123456";
        const sanitizedSlack = sanitizeWebhookUrl(slackUrl);
        expect(sanitizedSlack).not.toContain("SECRETTOKEN123456");
        expect(sanitizedSlack).toContain("••••••••");
        // URL with query parameter token
        const queryUrl = "https://alert.example.com/webhook?token=supersecret123&env=prod";
        const sanitizedQuery = sanitizeWebhookUrl(queryUrl);
        expect(sanitizedQuery).not.toContain("supersecret123");
        expect(sanitizedQuery).toContain("token=••••••••");
        expect(sanitizedQuery).toContain("env=prod");
        // URL with basic auth password
        const authUrl = "https://user:password123@alert.example.com/sink";
        const sanitizedAuth = sanitizeWebhookUrl(authUrl);
        expect(sanitizedAuth).not.toContain("password123");
        expect(sanitizedAuth).toContain("••••••••");
        expect(sanitizeWebhookUrl("https://hooks.slack.com/services/REDACTED?token=REDACTED"))
            .toBe("https://hooks.slack.com/services/REDACTED?token=REDACTED");
        // Empty URL
        expect(sanitizeWebhookUrl("")).toBe("None configured (stdout log sink only)");
    });
    it("formats bytes accurately for telemetry indicators", () => {
        expect(formatBytes(0)).toBe("0 B");
        expect(formatBytes(512)).toBe("512 B");
        expect(formatBytes(2048)).toBe("2.0 KB");
        expect(formatBytes(15728640)).toBe("15.0 MB");
        expect(formatBytes(1073741824)).toBe("1.00 GB");
    });
});

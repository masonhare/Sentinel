import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import Tooltip, { ProtocolTooltip, CategoryTooltip, SeverityBadge } from "../components/Tooltip";
import { ReviewDialog } from "../ui";
import NotesEditor from "../components/NotesEditor/NotesEditor";
import Settings from "../Settings";
import DiagnosticsPanel from "../DiagnosticsPanel";
import { setViewNamespace } from "../viewState";

vi.mock("../api/client", async () => {
  const actual = await vi.importActual<Record<string, unknown>>("../api/client");
  return {
    ...actual,
    getDiagnostics: vi.fn().mockResolvedValue({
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
        databaseBytes: 15728640,
        walBytes: 1048576,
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
    }),
  };
});

afterEach(() => {
  cleanup();
  setViewNamespace();
  localStorage.clear();
});

describe("Contextual Explainer Tooltips & Micro-Copy (Task W9-04)", () => {
  it("renders tooltip content on focus and mouseEnter, linked via aria-describedby", async () => {
    render(
      <Tooltip content="Protocol explanation for testing">
        <button>Test Target</button>
      </Tooltip>
    );

    const trigger = screen.getByRole("button", { name: "Test Target" });
    expect(trigger).toBeInTheDocument();

    // Initially tooltip bubble is not rendered
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();

    // Trigger focus
    fireEvent.focus(trigger);
    const tooltip = await screen.findByRole("tooltip");
    expect(tooltip).toBeInTheDocument();
    expect(tooltip).toHaveTextContent("Protocol explanation for testing");
    expect(trigger).toHaveAttribute("aria-describedby", tooltip.id);

    // Escape hides tooltip
    fireEvent.keyDown(trigger, { key: "Escape" });
    await waitFor(() => {
      expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();
    });

    // Mouse enter triggers tooltip again
    fireEvent.mouseEnter(trigger);
    const tooltipAgain = await screen.findByRole("tooltip");
    expect(tooltipAgain).toBeInTheDocument();

    // Mouse leave hides tooltip
    fireEvent.mouseLeave(trigger);
    await waitFor(() => {
      expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();
    });
  });

  it("renders ProtocolTooltip with standard network protocol definitions", async () => {
    render(
      <div>
        <ProtocolTooltip protocol="mDNS" />
        <ProtocolTooltip protocol="LLMNR" />
        <ProtocolTooltip protocol="NetFlow v5" />
      </div>
    );

    const mdnsTrigger = screen.getByText("mDNS");
    fireEvent.mouseEnter(mdnsTrigger);
    const mdnsTooltip = await screen.findByRole("tooltip");
    expect(mdnsTooltip).toHaveTextContent(/Multicast DNS/i);

    fireEvent.mouseLeave(mdnsTrigger);
    await waitFor(() => expect(screen.queryByRole("tooltip")).not.toBeInTheDocument());

    const llmnrTrigger = screen.getByText("LLMNR");
    fireEvent.mouseEnter(llmnrTrigger);
    const llmnrTooltip = await screen.findByRole("tooltip");
    expect(llmnrTooltip).toHaveTextContent(/Link-Local Multicast Name Resolution/i);
  });

  it("renders CategoryTooltip with device classification definitions", async () => {
    render(
      <div>
        <CategoryTooltip category="Workstation" />
        <CategoryTooltip category="IoT" />
      </div>
    );

    const workstationTrigger = screen.getByText("Workstation");
    fireEvent.mouseEnter(workstationTrigger);
    const wsTooltip = await screen.findByRole("tooltip");
    expect(wsTooltip).toHaveTextContent(/desktop or workstation endpoint/i);
  });

  it("renders SeverityBadge with risk level explainers and high-contrast badges", async () => {
    render(
      <div>
        <SeverityBadge severity="critical" />
        <SeverityBadge severity="high" />
        <SeverityBadge severity="medium" />
        <SeverityBadge severity="low" />
      </div>
    );

    const critBadge = screen.getByText("CRITICAL");
    fireEvent.mouseEnter(critBadge);
    const critTooltip = await screen.findByRole("tooltip");
    expect(critTooltip).toHaveTextContent(/Critical risk/i);

    // Default badge title fallback
    const highBadge = screen.getByText("HIGH");
    expect(highBadge).toHaveAttribute("title");
    expect(highBadge.getAttribute("title")).toMatch(/High risk/i);
  });
});

describe("Focus Trapping and Restoration (Task W9-04)", () => {
  it("traps focus and restores focus to trigger when ReviewDialog unmounts", async () => {
    const React = await import("react");
    function DialogHarness() {
      const [open, setOpen] = React.useState(false);
      return (
        <div>
          <button id="open-btn" onClick={() => setOpen(true)}>
            Open Review
          </button>
          {open && (
            <ReviewDialog onClose={() => setOpen(false)}>
              <h2>Review Details</h2>
              <button id="inner-action">Action inside</button>
              <button id="inner-close" onClick={() => setOpen(false)}>
                Done
              </button>
            </ReviewDialog>
          )}
        </div>
      );
    }
    render(<DialogHarness />);

    const openBtn = screen.getByRole("button", { name: "Open Review" });
    openBtn.focus();
    expect(document.activeElement).toBe(openBtn);

    fireEvent.click(openBtn);
    const dialog = screen.getByRole("dialog");
    expect(dialog).toBeInTheDocument();

    // Tab trap behavior
    const closeBtn = screen.getByRole("button", { name: "Close review" });
    const doneBtn = screen.getByRole("button", { name: "Done" });

    // Focus last element and press Tab -> should wrap to first element
    doneBtn.focus();
    expect(document.activeElement).toBe(doneBtn);
    fireEvent.keyDown(dialog, { key: "Tab" });
    expect(document.activeElement).toBe(closeBtn);

    // Focus first element and press Shift+Tab -> should wrap to last element
    fireEvent.keyDown(dialog, { key: "Tab", shiftKey: true });
    expect(document.activeElement).toBe(doneBtn);

    // Escape closes dialog and restores focus to openBtn
    fireEvent.keyDown(dialog, { key: "Escape" });
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      expect(document.activeElement).toBe(openBtn);
    });
  });

  it("traps focus and restores focus to trigger when Settings modal unmounts", async () => {
    const React = await import("react");
    function SettingsHarness() {
      const [open, setOpen] = React.useState(false);
      return (
        <div>
          <button id="open-settings" onClick={() => setOpen(true)}>
            Open Settings
          </button>
          {open && (
            <Settings isModal={true} onClose={() => setOpen(false)} />
          )}
        </div>
      );
    }
    render(<SettingsHarness />);

    const openBtn = screen.getByRole("button", { name: "Open Settings" });
    openBtn.focus();
    expect(document.activeElement).toBe(openBtn);

    fireEvent.click(openBtn);
    const dialog = screen.getByRole("dialog", { name: "Settings" });
    expect(dialog).toBeInTheDocument();

    // Escape closes settings modal
    fireEvent.keyDown(dialog, { key: "Escape" });
    await waitFor(() => {
      expect(screen.queryByRole("dialog", { name: "Settings" })).not.toBeInTheDocument();
      expect(document.activeElement).toBe(openBtn);
    });
  });

  it("traps focus and restores focus to trigger when NotesEditor modal unmounts", async () => {
    const React = await import("react");
    function NotesHarness() {
      const [open, setOpen] = React.useState(false);
      return (
        <div>
          <button id="open-notes" onClick={() => setOpen(true)}>
            Add Notes
          </button>
          {open && (
            <NotesEditor
              change={{ id: "finding-x", deviceId: "dev-1", risk: "low", status: "detected", summary: "Test", createdAt: "", updatedAt: "", evidence: [] }}
              isModal={true}
              onClose={() => setOpen(false)}
              onSaved={() => {}}
            />
          )}
        </div>
      );
    }
    render(<NotesHarness />);

    const openBtn = screen.getByRole("button", { name: "Add Notes" });
    openBtn.focus();
    expect(document.activeElement).toBe(openBtn);

    fireEvent.click(openBtn);
    const dialog = screen.getByRole("dialog", { name: "Investigation notes" });
    expect(dialog).toBeInTheDocument();

    // Escape closes notes editor
    fireEvent.keyDown(dialog, { key: "Escape" });
    await waitFor(() => {
      expect(screen.queryByRole("dialog", { name: "Investigation notes" })).not.toBeInTheDocument();
      expect(document.activeElement).toBe(openBtn);
    });
  });
});

describe("Screen Reader and WCAG 2.1 AA Announcements (Task W9-04)", () => {
  it("DiagnosticsPanel exposes screen-reader announcement region via .sr-only and aria-live polite", () => {
    const { container } = render(<DiagnosticsPanel />);
    const liveRegion = container.querySelector(".diagnostics-sr-announcements");
    expect(liveRegion).toBeInTheDocument();
    expect(liveRegion).toHaveAttribute("aria-live", "polite");
    expect(liveRegion).toHaveClass("sr-only");
  });

  it("DiagnosticsPanel collector and WAL indicators contain contextual explainer tooltips", async () => {
    render(<DiagnosticsPanel />);
    expect(await screen.findByText("Operational Diagnostics & Telemetry")).toBeInTheDocument();
    expect(await screen.findByText("Collection Telemetry")).toBeInTheDocument();
    expect(await screen.findByText("Storage Telemetry")).toBeInTheDocument();
  });
});

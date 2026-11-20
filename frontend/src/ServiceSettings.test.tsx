import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import ServiceSettings from "./ServiceSettings";
import type { RuntimeConfig } from "./api/types";

vi.mock("./DiagnosticsPanel", () => ({ DiagnosticsPanel: () => <div>Collector diagnostic measurements</div> }));
vi.mock("./EmailSettings", () => ({ default: () => <div>Workspace email settings</div> }));
afterEach(cleanup);
const portal: RuntimeConfig = { service: "Portal service", environment: "portal", port: 8083, requestTimeout: "30s", analysisInterval: "0s", scheduledAnalysis: false, observationStorage: "sqlite", baselineStorage: "sqlite", findingStorage: "sqlite", collector: "portal", fixtureScenario: "", corsOrigins: [], collectorStatus: { configured: true, connected: false, captureHealthy: false, status: "Collector disconnected / live updates unavailable", lastContact: "2026-11-19T18:00:00Z", lastObservation: "2026-11-19T17:59:00Z", backlog: 12, initialComplete: true, sequence: 20 } };

it("preserves Settings sections and distinguishes source settings from the portal", () => {
  const runtime = { ...portal, collectorStatus: { ...portal.collectorStatus!, runtime: { ...portal, service: "Source service", demoMode: true, scheduledAnalysis: true, analysisInterval: "1s" } } };
  render(<ServiceSettings runtime={runtime} error="" account={{ name: "Manager", role: "owner", collectionStatus: portal.collectorStatus!.status }}/>);
  expect(screen.getByText("Collector diagnostic measurements")).toBeInTheDocument();
  for (const title of ["Service & HTTP", "Collection & Scheduler", "Storage", "Changing configuration", "Workspace connection"]) expect(screen.getByText(title)).toBeInTheDocument();
  expect(screen.getByText("Portal service")).toBeInTheDocument();
  expect(screen.getByText("Every 1s")).toBeInTheDocument();
  expect(screen.getByText("Synthetic observation stream")).toBeInTheDocument();
  expect(screen.getByText(/Collector disconnected/)).toBeInTheDocument();
  expect(screen.getByRole("button", {name: /Reset network data/})).toBeDisabled();
  expect(screen.queryByRole("button", { name: /Delete network/ })).not.toBeInTheDocument();
});

it("does not invent source settings before synchronization or expose owner diagnostics to investigators", () => {
  render(<ServiceSettings runtime={portal} error="" account={{ name: "Technician", role: "investigator" }}/>);
  expect(screen.getByText("Configuration unavailable.")).toBeInTheDocument();
  expect(screen.queryByText("Collector diagnostic measurements")).not.toBeInTheDocument();
  expect(screen.queryByRole("button", {name: /Reset network data/})).not.toBeInTheDocument();
  expect(screen.getByText("INDIVIDUAL ACCOUNT SESSION")).toBeInTheDocument();
});

it("restores reset for a connected workspace owner", () => {
 render(<ServiceSettings runtime={{...portal,collectorStatus:{...portal.collectorStatus!,connected:true}}} error="" account={{name:"Manager",role:"owner"}}/>);
 expect(screen.getByRole("button",{name: /Reset network data/})).toBeEnabled();
 expect(screen.getByText(/Accounts, invitations, email settings and other workspaces are preserved/)).toBeInTheDocument();
});

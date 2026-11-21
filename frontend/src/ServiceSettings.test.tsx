import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import ServiceSettings from "./ServiceSettings";
import type { RuntimeConfig } from "./api/types";

vi.mock("./DiscoverySettings", () => ({default: () => <div>Device discovery settings</div>}));
vi.mock("./DiagnosticsPanel", () => ({ DiagnosticsPanel: () => <div>Collector diagnostic measurements</div> }));
vi.mock("./EmailSettings", () => ({ default: () => <div>Workspace email settings</div> }));
afterEach(cleanup);
const portal: RuntimeConfig = { service: "Portal service", environment: "portal", port: 8083, requestTimeout: "30s", analysisInterval: "0s", scheduledAnalysis: false, observationStorage: "sqlite", baselineStorage: "sqlite", findingStorage: "sqlite", collector: "portal", fixtureScenario: "", corsOrigins: [], collectorStatus: { configured: true, connected: false, captureHealthy: false, status: "Collector disconnected / live updates unavailable", lastContact: "2026-11-19T18:00:00Z", lastObservation: "2026-11-19T17:59:00Z", backlog: 12, initialComplete: true, sequence: 20 } };

it("shows manager settings without developer diagnostics", () => {
  const runtime = { ...portal, collectorStatus: { ...portal.collectorStatus!, runtime: { ...portal, service: "Source service", demoMode: true, scheduledAnalysis: true, analysisInterval: "1s" } } };
  render(<ServiceSettings runtime={runtime} error="" account={{ name: "Manager", role: "owner", collectionStatus: portal.collectorStatus!.status }}/>);
  for (const title of ["Collector diagnostic measurements", "Advanced diagnostics", "Service & HTTP", "Collection & Scheduler", "Storage", "Starting and stopping Sentinel", "Collector connection details", "Portal service", "Every 1s"]) expect(screen.queryByText(title)).not.toBeInTheDocument();
  expect(screen.getByRole("heading", {name:"Collection status"})).toBeInTheDocument();
  expect(screen.getByText("Workspace email settings")).toBeInTheDocument();
  expect(screen.getByText(/Collector disconnected/)).toBeInTheDocument();
  expect(screen.getByRole("button", {name: /Reset network data/})).toBeDisabled();
  expect(screen.queryByRole("button", { name: /Delete network/ })).not.toBeInTheDocument();
});

it("does not invent source settings before synchronization or expose owner diagnostics to investigators", () => {
  render(<ServiceSettings runtime={portal} error="" account={{ name: "Technician", role: "investigator" }}/>);
  expect(screen.getByRole("heading",{name:"Collection status"})).toBeInTheDocument();
  expect(screen.queryByText("Collector diagnostic measurements")).not.toBeInTheDocument();
  expect(screen.queryByRole("button", {name: /Reset network data/})).not.toBeInTheDocument();
  expect(screen.queryByText("Workspace email settings")).not.toBeInTheDocument();
  expect(screen.getByRole("button",{name:"Change password"})).toBeInTheDocument();
  expect(screen.getByRole("button",{name:"Delete account…"})).toBeInTheDocument();
});

it("restores reset for a connected workspace owner", () => {
 render(<ServiceSettings runtime={{...portal,collectorStatus:{...portal.collectorStatus!,connected:true}}} error="" account={{name:"Manager",role:"owner"}}/>);
 expect(screen.getByRole("button",{name: /Reset network data/})).toBeEnabled();
 fireEvent.click(screen.getByRole("button",{name:/Reset network data/}));
 expect(screen.getByText(/Accounts, invitations, email settings and other workspaces are preserved/)).toBeInTheDocument();
});

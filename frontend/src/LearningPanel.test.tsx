import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import LearningPanel from "./LearningPanel";
import type {ApiDevice} from './api/types';

vi.mock("./api", () => ({ applyAuth: (init: RequestInit) => init }));
const snapshot = { DeviceID: "192.168.8.25", Version: "old", NormalVolume: { Min: 0, Max: 100 }, MeasurementWindow: 60e9, SampleWindows: 180, ActiveWindows: 80, LearnedFrom: "2026-11-04T09:00:00Z", LearnedUntil: "2026-11-04T12:00:00Z", NormalDestinations: ["peer"], NormalProtocols: ["https"] };
const proposal = { id: "drift-test", deviceId: snapshot.DeviceID, base: snapshot, candidate: { ...snapshot, NormalVolume: { Min: 0, Max: 300 } }, reasons: ["Sustained volume shift"], status: "pending", createdAt: "2026-11-04T12:00:20Z" };

describe("baseline drift review", () => {
 beforeEach(() => { localStorage.clear(); });
 afterEach(() => { vi.unstubAllGlobals(); });
 it.each([false,true])('requires a fresh heartbeat to start learning: %s',async healthy=>{
  vi.stubGlobal('fetch',vi.fn().mockResolvedValue({ok:true,json:async()=>({enabled:true,phase:'untrained',captureHealthy:healthy,collectorConnected:healthy,profiles:[],versions:[],identities:{},aliases:{},dns:[]})}));
  render(<LearningPanel devices={[]} onDevice={()=>{}}/>);
  const button=await screen.findByRole('button',{name:'Start baseline learning'});
  await waitFor(()=>{if(healthy)expect(button).toBeEnabled();else expect(screen.getByText(/The collector is disconnected/)).toBeInTheDocument();});
  if(!healthy)expect(button).toBeDisabled();
 });
 for(const eligible of [false,true])it(`enables review only when a profile is eligible: ${eligible}`,async()=>{
  vi.stubGlobal('fetch',vi.fn().mockResolvedValue({ok:true,json:async()=>({enabled:true,phase:'learning',captureHealthy:true,profiles:[{deviceId:snapshot.DeviceID,eligible,approved:false,reason:'Learning',snapshot}],versions:[],identities:{},aliases:{},dns:[]})}));
  const device={id:snapshot.DeviceID,deviceId:snapshot.DeviceID,name:'Laptop',status:'online',type:'Computer',totalBytes:0,totalConnections:0,openChangeCount:0} as ApiDevice;
  render(<LearningPanel devices={[device]} onDevice={()=>{}}/>);const button=await screen.findByRole('button',{name:'Review proposed baselines'});
  if(eligible)expect(button).toBeEnabled();else expect(button).toBeDisabled();
 });
 for (const action of ["approve", "dismiss"]) {
  it(`submits explicit ${action} with the reviewed proposal ID`, async () => {
   const fetcher = vi.fn().mockResolvedValue({ ok: true, json: async () => ({ enabled: true, phase: "monitoring", profiles: [], versions: [], identities: {}, aliases: {}, drift: [proposal] }) });
   vi.stubGlobal("fetch", fetcher);
   render(<LearningPanel devices={[]} onDevice={() => {}} />);
   const button = await screen.findByRole("button", { name: action === "approve" ? "Approve replacement baseline" : "Dismiss proposal" });
   expect(screen.getByText("Sustained volume shift")).toBeInTheDocument();
   fireEvent.click(button);
   await waitFor(() => expect(fetcher).toHaveBeenCalledWith(`/api/live/learning/drift-${action}`, expect.objectContaining({ method: "POST", body: JSON.stringify({ target: "drift-test" }) })));
  });
 }
 it("shows a rejected approval without claiming it succeeded", async () => {
  vi.stubGlobal("fetch", vi.fn().mockImplementation((_url, init) => Promise.resolve({ ok: !init?.method, json: async () => init?.method ? { error: "baseline changed" } : { enabled: true, phase: "monitoring", profiles: [], versions: [], identities: {}, aliases: {}, drift: [proposal] } })));
  render(<LearningPanel devices={[]} onDevice={() => {}} />);
  fireEvent.click(await screen.findByRole("button", { name: "Approve replacement baseline" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("baseline changed");
 });
});

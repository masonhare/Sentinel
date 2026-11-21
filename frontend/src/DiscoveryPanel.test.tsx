import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, render, screen } from "@testing-library/react";
import DiscoveryPanel from "./DiscoveryPanel";
import type { ApiDevice } from "./api/types";

afterEach(() => { cleanup(); vi.useRealTimers(); vi.unstubAllGlobals(); vi.restoreAllMocks(); });
const response = (value: object) => ({ ok: true, json: async () => value });
const base = {available:true, engine:"native", stage:"fingerprinting", hosts:3, scope:["10.4.0.0/24"], batchTotal:4, batchCompleted:1, probesCompleted:9, probesPending:3, activeTargets:["10.4.0.7"], sweepRunning:true};
const device = (reason: string): ApiDevice => ({id:reason,deviceId:reason,ipAddress:"10.4.0.7",name:"Unidentified",type:"Unknown device",status:"online",lastSeen:"2026-11-11T00:00:00Z",totalBytes:1,totalConnections:1,openChangeCount:0,identification:{category:"Unknown device",group:"Unknown",confidence:"unknown",evidence:[],reason}});
it("labels repeated sweeps and removes the obsolete inventory refresh button",async()=>{
 vi.stubGlobal("fetch",vi.fn().mockResolvedValue(response({...base,sweepPass:2,sweepTotal:254,sweepCompleted:10})));
 render(<DiscoveryPanel/>);await settle();expect(screen.getByText(/Search pass 2/)).toBeInTheDocument();
 expect(screen.queryByRole("button",{name:"Refresh device inventory"})).not.toBeInTheDocument();
 expect(screen.getByText(/Existing inventory is retained/)).toBeInTheDocument();
});
async function settle() { await act(async()=>{await Promise.resolve();await Promise.resolve();}); }

it("labels measured batch progress separately from discovery and unknown results", async()=>{
 vi.stubGlobal("fetch",vi.fn().mockResolvedValue(response(base)));
 render(<DiscoveryPanel devices={[{...device("Identification pending: awaiting check"),deviceId:"10.4.0.7"},device("No supported identifying information")]} />);await settle();
 expect(screen.queryByRole("progressbar",{name:"Device identification checks"})).not.toBeInTheDocument();
 expect(screen.getByText("Current batch: 1 / 4 address checks.")).toBeInTheDocument();
 expect(screen.getByText("10.4.0.7")).toBeInTheDocument();
 expect(screen.getByRole("progressbar",{name:"Observed address identification"})).toHaveAttribute("max","2");
 expect(screen.getByRole("progressbar",{name:"Observed address identification"})).toHaveAttribute("value","1");
 expect(screen.getByText("Being checked").nextElementSibling).toHaveTextContent("1");
 expect(screen.getByText("Type still unknown").nextElementSibling).toHaveTextContent("1");
 expect(screen.getByText("Waiting for identification").nextElementSibling).toHaveTextContent("0");
});

it("refreshes inventory when another check finishes and explains completed unknowns",async()=>{
 vi.useFakeTimers();
 const fetch=vi.fn().mockResolvedValueOnce(response(base)).mockResolvedValue(response({...base,batchCompleted:4,probesCompleted:12,probesPending:0,sweepRunning:false,sweepTotal:254,sweepCompleted:254,sweepFinishedAt:"2026-11-11T00:00:00Z",activeTargets:[],stage:"ready"}));
 vi.stubGlobal("fetch",fetch);
 const changed=vi.fn();window.addEventListener("sentinel-identification-updated",changed);
 try {
 render(<DiscoveryPanel/>);await settle();
 await act(async()=>{await vi.advanceTimersByTimeAsync(5000)});
 expect(changed).toHaveBeenCalledTimes(1);
 expect(screen.queryByRole("progressbar",{name:"Device identification checks"})).not.toBeInTheDocument();
 expect(screen.getByText(/12 address checks completed since discovery restarted/)).toBeInTheDocument();
 expect(screen.getByText(/Unknown means the check finished without enough identifying information/)).toBeInTheDocument();
 expect(screen.queryByRole("progressbar",{name:"Finding additional local devices"})).not.toBeInTheDocument();
 expect(screen.queryByRole("progressbar",{name:"Local network address search"})).not.toBeInTheDocument();
 expect(screen.getByText(/254 \/ 254 possible addresses searched; 3 responses/)).toBeInTheDocument();
 expect(screen.getByText(/Network search: finished/)).toBeInTheDocument();
 await act(async()=>{await vi.advanceTimersByTimeAsync(5000)});expect(changed).toHaveBeenCalledTimes(1);
 } finally {window.removeEventListener("sentinel-identification-updated",changed);}
});

it("shows measured search progress and keeps partial results after a time limit",async()=>{
 vi.stubGlobal("fetch",vi.fn().mockResolvedValue(response({...base,sweepRunning:false,sweepTotal:1022,sweepCompleted:640,sweepLimited:true,sweepFinishedAt:"2026-11-11T00:00:00Z"})));
 render(<DiscoveryPanel/>);await settle();
 expect(screen.queryByRole("progressbar",{name:"Local network address search"})).not.toBeInTheDocument();
 expect(screen.getByText(/640 \/ 1022 possible addresses searched/)).toBeInTheDocument();
 expect(screen.getByText(/Search reached its time limit/)).toBeInTheDocument();
});

it("does not show invented percentage progress before a batch exists",async()=>{
 vi.stubGlobal("fetch",vi.fn().mockResolvedValue(response({...base,batchTotal:0,batchCompleted:0,probesPending:0,sweepRunning:false})));
 render(<DiscoveryPanel/>);await settle();
 expect(screen.queryByRole("progressbar")).not.toBeInTheDocument();
});

it("shows a status error instead of claiming completion when the API fails",async()=>{
 vi.stubGlobal("fetch",vi.fn().mockResolvedValue({ok:false,status:503}));
 render(<DiscoveryPanel/>);await settle();
 expect(screen.getByText("Discovery status is unavailable.")).toBeInTheDocument();
 expect(screen.queryByRole("progressbar")).not.toBeInTheDocument();
});

it("replaces completed history with queued and active progress for newly observed addresses",async()=>{
 vi.useFakeTimers();
 const idle={...base,stage:"ready",batchTotal:1,batchCompleted:1,probesCompleted:10,probesPending:0,activeTargets:[],sweepRunning:false};
 const fetch=vi.fn().mockResolvedValue(response(idle));vi.stubGlobal("fetch",fetch);
 const view=render(<DiscoveryPanel/>);await settle();
 expect(screen.getByText(/10 address checks completed since discovery restarted/)).toBeInTheDocument();
 expect(screen.queryByRole("progressbar")).not.toBeInTheDocument();
 view.rerender(<DiscoveryPanel devices={[device("Identification pending: new address")]}/>);
 expect(screen.getByText("Waiting for identification").nextElementSibling).toHaveTextContent("1");
 expect(screen.getByRole("progressbar",{name:"Observed address identification"})).toHaveAttribute("max","1");
 fetch.mockResolvedValue(response({...idle,stage:"fingerprinting",batchNumber:8,batchTotal:3,batchCompleted:1,probesPending:2,sweepRunning:true,sweepPass:4,sweepReason:"new_addresses",sweepTotal:254,sweepCompleted:12}));
 await act(async()=>{await vi.advanceTimersByTimeAsync(1000)});
 expect(screen.queryByRole("progressbar",{name:"Device identification checks"})).not.toBeInTheDocument();
 expect(screen.getByText(/Triggered by new addresses/)).toBeInTheDocument();
 expect(screen.queryByRole("progressbar",{name:"Local network address search"})).not.toBeInTheDocument();
});

it("clears completed progress and shows a fresh-scan state after network reset",async()=>{
 vi.useFakeTimers();
 vi.stubGlobal("fetch",vi.fn().mockResolvedValueOnce(response({...base,batchTotal:16,batchCompleted:16,probesCompleted:20,probesPending:18,sweepTotal:1022,sweepCompleted:170})).mockResolvedValue(response({available:true,engine:"native",stage:"resetting",batchTotal:0,batchCompleted:0,probesCompleted:0,probesPending:0,sweepTotal:0,sweepCompleted:0,sweepRunning:false,hosts:0,scope:[]})));
 render(<DiscoveryPanel/>);await settle();
 expect(screen.queryByRole("progressbar",{name:"Device identification checks"})).not.toBeInTheDocument();
 expect(screen.getByText("18 checks remaining, including scheduled rechecks.")).toBeInTheDocument();
 await act(async()=>{await vi.advanceTimersByTimeAsync(5000)});
 expect(screen.getByText("Starting fresh network scan")).toBeInTheDocument();
 expect(screen.queryByText("16 / 16 address checks")).not.toBeInTheDocument();
 expect(screen.queryByText("170 / 1022 local addresses checked")).not.toBeInTheDocument();
 expect(screen.queryByRole("progressbar")).not.toBeInTheDocument();
 expect(screen.getByText(/Previous discovery progress has been cleared/)).toBeInTheDocument();
});

it("reopens real identification progress after a completed subnet sweep when an address arrives",async()=>{
 vi.useFakeTimers();
 const known={...device("Advertised printer"),deviceId:"10.4.0.8",type:"Printer",identification:{category:"Printer",group:"Printers & scanners",confidence:"advertised",evidence:[]}};
 const arrival={...device("Identification pending: awaiting check"),deviceId:"10.4.0.9"};
 const idle={...base,stage:"ready",probesPending:0,activeTargets:[],sweepRunning:false,sweepTotal:1022,sweepCompleted:1022,sweepFinishedAt:"2026-11-11T00:00:00Z"};
 const fetch=vi.fn().mockResolvedValue(response(idle));vi.stubGlobal("fetch",fetch);
 const view=render(<DiscoveryPanel devices={[known]}/>);await settle();
 expect(screen.getByText("1 of 1 known addresses checked")).toBeInTheDocument();
 expect(screen.queryByRole("progressbar")).not.toBeInTheDocument();
 view.rerender(<DiscoveryPanel devices={[known,arrival]}/>);
 let bar=screen.getByRole("progressbar",{name:"Observed address identification"});
 expect(bar).toHaveAttribute("value","1");expect(bar).toHaveAttribute("max","2");
 fetch.mockResolvedValue(response({...idle,probesPending:1,activeTargets:[arrival.deviceId]}));
 await act(async()=>{await vi.advanceTimersByTimeAsync(1000)});
 expect(screen.getByText("Being checked").nextElementSibling).toHaveTextContent("1");
 bar=screen.getByRole("progressbar",{name:"Observed address identification"});
 expect(bar).toHaveAttribute("max","2");
 fetch.mockResolvedValue(response(idle));
 view.rerender(<DiscoveryPanel devices={[known,{...arrival,identification:{category:"Unknown device",group:"Unknown",confidence:"unknown",evidence:[],reason:"No supported identifying evidence"}}]}/>);
 await act(async()=>{await vi.advanceTimersByTimeAsync(1000)});
 expect(screen.getByText("2 of 2 known addresses checked")).toBeInTheDocument();
 expect(screen.queryByRole("progressbar")).not.toBeInTheDocument();
 expect(screen.getByText("Type still unknown").nextElementSibling).toHaveTextContent("1");
});

it("explains passive discovery without promising active identification",async()=>{
 vi.stubGlobal("fetch",vi.fn().mockResolvedValue(response({...base,stage:"passive",sweepRunning:false,probesPending:0})));
 render(<DiscoveryPanel/>);await settle();expect(screen.getByText("Passive discovery")).toBeInTheDocument();expect(screen.getByText(/Active network searches and service checks are off/)).toBeInTheDocument();expect(screen.queryByText("Waiting for identification")).not.toBeInTheDocument();
});

it("does not queue addresses outside a restricted discovery subnet",async()=>{
 vi.stubGlobal("fetch",vi.fn().mockResolvedValue(response({...base,restrictedScope:"10.4.0.0/25",probesPending:0,activeTargets:[]})));
 render(<DiscoveryPanel devices={[{...device("Identification pending: awaiting check"),deviceId:"10.4.0.200"}]}/>);await settle();expect(screen.getByText("Waiting for identification").nextElementSibling).toHaveTextContent("0");expect(screen.getByText(/Active checks are limited to/)).toHaveTextContent("10.4.0.0/25");
});

import {afterEach,expect,it,vi} from "vitest";
import {act,cleanup,render,screen,waitFor} from "@testing-library/react";
import App from "./App";
import {setViewNamespace} from "./viewState";
import {getDevices,getHealth,getRuntime} from "./api/client";
import type {ApiDevice,RuntimeConfig} from "./api/types";
vi.mock("./api/client",async importOriginal=>({...await importOriginal<typeof import("./api/client")>(),getHealth:vi.fn().mockResolvedValue({ready:true,environment:"development"}),getDevices:vi.fn().mockResolvedValue([]),getChangeSummaries:vi.fn().mockResolvedValue([]),getRuntime:vi.fn().mockResolvedValue({demoMode:false})}));
afterEach(()=>{cleanup();localStorage.clear();setViewNamespace();vi.clearAllMocks();vi.unstubAllGlobals();vi.useRealTimers()});
it("ignores the obsolete saved preview setting and loads the API",async()=>{
 setViewNamespace();localStorage.setItem("sentinel-view-v1:app.preview","true");localStorage.setItem("sentinel-view-v1:app.page",JSON.stringify("Devices"));
 vi.stubGlobal("scrollTo",vi.fn());
 render(<App/>);
 await waitFor(()=>expect(getDevices).toHaveBeenCalled());expect(getHealth).toHaveBeenCalled();
 expect(screen.queryByRole("button",{name:/design preview/i})).not.toBeInTheDocument();
 expect(screen.getByRole("heading",{name:"Discovered Devices"})).toBeInTheDocument();
});
it("keeps inventory live after identification finishes without losing the page",async()=>{
 vi.useFakeTimers();setViewNamespace();localStorage.setItem("sentinel-view-v1:app.page",JSON.stringify("Devices"));vi.stubGlobal("scrollTo",vi.fn());
 const device:ApiDevice={lastSeen:"2026-11-11T00:00:00Z",totalBytes:100,totalConnections:1,openChangeCount:0,id:"10.2.0.8",deviceId:"10.2.0.8",ipAddress:"10.2.0.8",name:"Test workstation",type:"Unknown device",status:"online",identification:{category:"Unknown device",group:"Unknown",confidence:"unknown",evidence:[],reason:"Identification pending: no active identification probe has completed for this address."}};
 vi.mocked(getDevices).mockResolvedValueOnce([device]).mockResolvedValue([{...device,type:"Laptop",identification:{category:"Laptop",group:"Computers",confidence:"local system",evidence:[]}}]);
 render(<App/>);
 await act(async()=>{await Promise.resolve();await Promise.resolve()});
 await act(async()=>{await vi.advanceTimersByTimeAsync(1000)});
 expect(getDevices).toHaveBeenCalledTimes(2);
 expect(screen.getByRole("heading",{name:"Discovered Devices"})).toBeInTheDocument();
 expect(screen.queryByRole("checkbox",{name:"Refresh every 30s"})).not.toBeInTheDocument();
 await act(async()=>{await vi.advanceTimersByTimeAsync(2000)});
 expect(getDevices).toHaveBeenCalledTimes(4);
});
it("reloads identities when discovery completes a later check",async()=>{
 setViewNamespace();vi.stubGlobal("scrollTo",vi.fn());vi.mocked(getDevices).mockResolvedValue([]);
 render(<App/>);await waitFor(()=>expect(getDevices).toHaveBeenCalledTimes(1));
 await act(async()=>{window.dispatchEvent(new Event("sentinel-identification-updated"));await Promise.resolve()});
 expect(getDevices).toHaveBeenCalledTimes(2);
 expect(screen.queryByRole("checkbox",{name:"Refresh every 30s"})).not.toBeInTheDocument();
});

it("uses identical Devices markup and filter state for live and simulated runtime",async()=>{
 vi.stubGlobal("scrollTo",vi.fn());vi.mocked(getDevices).mockResolvedValue([]);
 vi.stubGlobal("fetch",vi.fn().mockResolvedValue({ok:true,json:async()=>({available:true,engine:"native",stage:"fingerprinting",scope:["10.77.0.0/24"],hosts:9,batchTotal:9,batchCompleted:4,probesPending:5,sweepRunning:true,sweepCompleted:51,sweepTotal:254})}));
 const markup=async(demoMode:boolean)=>{
  setViewNamespace();localStorage.setItem("sentinel-view-v1:app.page",JSON.stringify("Devices"));
  localStorage.setItem("sentinel-view-v1:devices.false.showFilters","true");
  vi.mocked(getRuntime).mockResolvedValue({demoMode,networkCollectionAvailable:true} as RuntimeConfig);
  const result=render(<App/>);
  await screen.findByText("Current batch: 4 / 9 address checks.");
  const html=result.container.querySelector(".content")!.innerHTML;cleanup();return html;
 };
 expect(await markup(true)).toBe(await markup(false));
});

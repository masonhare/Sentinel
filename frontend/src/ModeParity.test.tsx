import {afterEach,expect,it,vi} from "vitest";
import {act,cleanup,render} from "@testing-library/react";
import LiveDashboard from "./LiveDashboard";
import ServiceSettings from "./ServiceSettings";
import {setViewNamespace} from "./viewState";
import type {RuntimeConfig} from "./api/types";

const fixed="2026-11-11T00:00:00Z";
const overview={start:fixed,end:fixed,observedDevices:0,knownDevices:0,openChanges:0,changesInWindow:0,devicesWithBaseline:0,totalBytes:0,totalConnections:0,activity:[]};
const discovery={available:true,engine:"native",stage:"fingerprinting",hosts:9,scope:["10.77.0.0/24"],batchTotal:9,batchCompleted:4,probesPending:5,sweepRunning:true,sweepCompleted:51,sweepTotal:254};
const learning={enabled:true,phase:"untrained",captureHealthy:true,coveredSeconds:0,profiles:[],versions:[],identities:{},aliases:{},dns:[]};
const diagnostics={startedAt:fixed,checkedAt:fixed,uptimeSeconds:0,collection:{available:true,running:true,unit:"records",ingested:0,bufferEntries:0,bufferCapacity:100,droppedRecords:0,capacityRejections:0,bufferUtilizationPercent:0},storage:{mode:"sqlite",databaseBytes:0,walBytes:0,rows:{},openConnections:0,inUseConnections:0},dispatcher:{alertsQueued:0,webhookAttempts:0,webhookDelivered:0,webhookFailed:0,lastAttemptLatencyMs:0},errors:[]};
afterEach(()=>{cleanup();localStorage.clear();setViewNamespace();vi.unstubAllGlobals();vi.useRealTimers()});
for(const page of ["Dashboard","Settings"]){
 it(`${page} renders identical feature markup for either mode with identical inputs`,async()=>{
  vi.useFakeTimers();vi.setSystemTime(new Date(fixed));
  vi.stubGlobal("fetch",vi.fn().mockImplementation(async(path:string)=>({ok:true,status:200,json:async()=>path.startsWith("/api/overview")?overview:path==="/api/discovery"?discovery:path==="/api/live/learning"?learning:diagnostics})));
  const runtime={networkCollectionAvailable:true,service:"sentinel",environment:"test",collector:"pcap",pcapStreaming:true,corsOrigins:[],analysisInterval:"1s",requestTimeout:"5s",port:8080,observationStorage:"sqlite",baselineStorage:"sqlite",findingStorage:"sqlite",scheduledAnalysis:true,fixtureScenario:""} satisfies RuntimeConfig;
  const draw=async(demoMode:boolean)=>{
   setViewNamespace();
   const r=render(page==="Dashboard"?<LiveDashboard runtime={{...runtime,demoMode}} devices={[]} changes={[]} apiError="" refresh={0} search="" onDevice={()=>{}} onAlerts={()=>{}} onSettings={()=>{}}/>:<ServiceSettings runtime={{...runtime,demoMode}} error=""/>);
   await act(async()=>{for(let i=0;i<15;i++)await Promise.resolve()});
   const html=r.container.innerHTML;cleanup();return html;
  };
  await draw(false);
  await act(async () => { await vi.dynamicImportSettled(); });
  expect(await draw(true)).toBe(await draw(false));
 });
}

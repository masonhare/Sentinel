import {afterEach,expect,it,vi} from "vitest";
import {cleanup,fireEvent,render,screen,waitFor} from "@testing-library/react";
import LearningPanel from "./LearningPanel";
import type {ApiDevice} from "./api/types";
afterEach(()=>{cleanup();vi.unstubAllGlobals();localStorage.clear()});
const devices:ApiDevice[]=[1,2,3].map(n=>({id:`10.8.0.${n}`,deviceId:`10.8.0.${n}`,ipAddress:`10.8.0.${n}`,name:`Device ${n}`,type:"Computer",status:"online",lastSeen:"2026-11-11T00:00:00Z",totalBytes:100,totalConnections:1,openChangeCount:0}));
const status={enabled:true,phase:"review",captureHealthy:true,coveredSeconds:60,versions:[],identities:{},aliases:{},dns:[],profiles:devices.map((d,i)=>({deviceId:d.deviceId,eligible:i<2,approved:false,reason:"Candidate",snapshot:{DeviceID:d.deviceId,Version:"candidate",NormalVolume:{Min:0,Max:1000},NormalProtocols:[],NormalDomains:[],NormalDestinations:[]}}))};
it("offers approval outside details and approves only selected eligible profiles",async()=>{
 const fetch=vi.fn().mockResolvedValue({ok:true,json:async()=>status});vi.stubGlobal("fetch",fetch);
 render(<LearningPanel devices={devices} onDevice={()=>{}}/>);
 const approve=await screen.findByRole("button",{name:"Approve baseline for 10.8.0.1"});expect(approve.closest("details")).toBeNull();
 expect(screen.getByRole("checkbox",{name:"Select baseline for 10.8.0.3"})).toBeDisabled();
 fireEvent.click(screen.getByRole("button",{name:"Select all ready profiles"}));
 fireEvent.click(screen.getByRole("button",{name:"Approve selected (2)"}));
 await screen.findByText("Approved 2 of 2 selected profiles.");
 const approvals=fetch.mock.calls.filter(c=>c[0]==="/api/live/learning/approve").map(c=>JSON.parse(c[1].body).deviceId);
 expect(approvals).toEqual(["10.8.0.1","10.8.0.2"]);
});
it("retains failed approvals for retry and reports partial success",async()=>{
 vi.stubGlobal("fetch",vi.fn().mockImplementation(async(path,init)=>({ok:!(path.endsWith("/approve") && JSON.parse(init.body).deviceId==="10.8.0.2"),json:async()=>status})));
 render(<LearningPanel devices={devices} onDevice={()=>{}}/>);await screen.findByRole("button",{name:"Select all ready profiles"});
 await waitFor(()=>expect(screen.getByRole("button",{name:"Select all ready profiles"})).toBeEnabled());
 fireEvent.click(screen.getByRole("button",{name:"Select all ready profiles"}));fireEvent.click(screen.getByRole("button",{name:"Approve selected (2)"}));
 await screen.findByText("Approved 1 of 2 selected profiles.");expect(screen.getByRole("alert")).toHaveTextContent("10.8.0.2");
 expect(screen.getByRole("checkbox",{name:"Select baseline for 10.8.0.2"})).toBeChecked();
 expect(screen.getByRole("checkbox",{name:"Select baseline for 10.8.0.1"})).not.toBeChecked();
});

it("keeps the visible selection list and card checkboxes synchronized",async()=>{
 vi.stubGlobal("fetch",vi.fn().mockResolvedValue({ok:true,json:async()=>status}));
 render(<LearningPanel devices={devices} onDevice={()=>{}}/>);
 const list=await screen.findByRole("group",{name:"Select individual ready baselines"});
 const checks=list.querySelectorAll('input[type="checkbox"]');
 expect(checks).toHaveLength(2);
 fireEvent.click(checks[0]);
 expect(screen.getByRole("checkbox",{name:"Select baseline for 10.8.0.1"})).toBeChecked();
 expect(screen.getByRole("button",{name:"Approve selected (1)"})).toBeEnabled();
 fireEvent.click(screen.getByRole("checkbox",{name:"Select baseline for 10.8.0.1"}));
 expect(checks[0]).not.toBeChecked();
 expect(screen.getByRole("button",{name:"Approve selected (0)"})).toBeDisabled();
});

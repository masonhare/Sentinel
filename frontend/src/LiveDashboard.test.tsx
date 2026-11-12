import {afterEach,expect,it,vi} from "vitest";
import {act,cleanup,render,screen} from "@testing-library/react";
import LiveDashboard from "./LiveDashboard";
import {getOverview} from "./api/client";
import type {ApiOverview} from "./api/types";
vi.mock("./api/client",()=>({getOverview:vi.fn()}));
vi.mock("./LearningPanel",()=>({default:()=>null}));
vi.mock("./AuditExport",()=>({default:()=>null}));
afterEach(()=>{cleanup();localStorage.clear();vi.useRealTimers();vi.clearAllMocks()});
it("updates dashboard totals without a refresh prop change or user action",async()=>{
 vi.useFakeTimers();
 const overview:ApiOverview={start:"2026-11-10T00:00:00Z",end:"2026-11-11T00:00:00Z",knownDevices:0,observedDevices:0,openChanges:0,changesInWindow:0,devicesWithBaseline:0,totalBytes:0,totalConnections:0,activity:[]};
 vi.mocked(getOverview).mockResolvedValueOnce(overview).mockResolvedValue({...overview,knownDevices:3,observedDevices:3,totalBytes:4096,totalConnections:5});
 render(<LiveDashboard devices={[]} changes={[]} apiError="" refresh={0} search="" onDevice={()=>{}} onAlerts={()=>{}} onSettings={()=>{}}/>);
 await act(async()=>{await Promise.resolve()});expect(screen.getAllByText("0 / 0").length).toBeGreaterThan(0);
 await act(async()=>{await vi.advanceTimersByTimeAsync(1000)});
 expect(screen.getByLabelText("0 / 3")).toBeInTheDocument();expect(getOverview).toHaveBeenCalledTimes(2);
 expect(screen.getByRole("combobox",{name:"Overview window"})).toHaveValue("now");
});

it("uses the full inventory as the main total and names the addresses without traffic",async()=>{
 vi.mocked(getOverview).mockResolvedValue({start:"2026-11-10T00:00:00Z",end:"2026-11-11T00:00:00Z",knownDevices:29,observedDevices:29,openChanges:0,changesInWindow:0,devicesWithBaseline:0,totalBytes:2900,totalConnections:29,activity:[]});
 const devices=Array.from({length:31},(_,i)=>({id:`host-${i}`,deviceId:`10.20.30.${i+1}`,ipAddress:`10.20.30.${i+1}`,name:`host-${i}`,type:"Unknown device",status:"unknown",lastSeen:"2026-11-11T00:00:00Z",totalBytes:i<29?100:0,totalConnections:i<29?1:0,openChangeCount:0}));
 const onDevice=vi.fn();
 render(<LiveDashboard devices={devices} changes={[]} apiError="" refresh={0} search="" onDevice={onDevice} onAlerts={()=>{}} onSettings={()=>{}}/>);
 await act(async()=>{await Promise.resolve()});
 expect(screen.getByText("All known addresses")).toBeInTheDocument();
 expect(screen.getByText("Capture history available").nextElementSibling).toHaveTextContent("29");
 expect(screen.getByText("No capture history",{selector:"dt"}).nextElementSibling).toHaveTextContent("2");
 expect(screen.getByText("Sentinel finds addresses through captured packets or network discovery, so some known addresses may have no saved capture history.")).toBeInTheDocument();
 const disclosure=screen.getByText("View 2 addresses with no capture history");
 await act(async()=>{disclosure.click()});
 expect(screen.getByText(/This does not mean the device is silent, offline or unidentified/)).toBeInTheDocument();
 const address=screen.getByRole("button",{name:"host-29 · 10.20.30.30"});
 await act(async()=>{address.click()});expect(onDevice).toHaveBeenCalledWith("10.20.30.30");
 expect(screen.getByRole("button",{name:"host-30 · 10.20.30.31"})).toBeInTheDocument();
});

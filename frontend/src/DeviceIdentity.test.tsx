import {afterEach,expect,it} from "vitest";
import {cleanup,render,screen} from "@testing-library/react";
import DeviceIdentity from "./DeviceIdentity";
import type {ApiDevice} from "./api/types";
afterEach(()=>{cleanup();localStorage.clear()});
const device:ApiDevice={id:"10.2.3.4",deviceId:"10.2.3.4",ipAddress:"10.2.3.4",name:"printer.local",nameSource:"multicast-dns",type:"Printer",status:"online",lastSeen:"2026-11-11T20:00:00Z",lastRespondedAt:"2026-11-11T20:00:00Z",identificationChecked:"2026-11-11T20:00:01Z",totalBytes:0,totalConnections:0,openChangeCount:0};
it("shows saved discovery evidence alongside absence of capture history",()=>{
 render(<DeviceIdentity device={device}/>);
 expect(screen.getByText("Response saved")).toBeInTheDocument();
 expect(screen.getByText(/Latest discovery response:/)).toBeInTheDocument();
 expect(screen.getByText(/Network name announcement/)).toBeInTheDocument();
 expect(screen.getByText(/Last name and type check:/)).toBeInTheDocument();
 expect(screen.getByText("Device found through discovery; no captured traffic is available for behavioral analysis.")).toBeInTheDocument();
 expect(screen.getByText(/not added as traffic samples for baseline training/)).toBeInTheDocument();
});
it("does not misrepresent OS confirmation as a network reply and updates capture history",()=>{
 const view=render(<DeviceIdentity device={{...device,currentLocalHost:true,nameSource:"local-host"}}/>);
 expect(screen.getByText("Local computer")).toBeInTheDocument();
 expect(screen.queryByText(/Latest discovery response:/)).not.toBeInTheDocument();
 view.rerender(<DeviceIdentity device={{...device,totalBytes:1234,totalConnections:3,lastTrafficAt:device.lastSeen}}/>);
 expect(screen.getByText("Available")).toBeInTheDocument();
 expect(screen.getByText(/3 collector-reported connections/)).toBeInTheDocument();
 expect(screen.getByText(/Last captured source packet:/)).toBeInTheDocument();
});

import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import DiscoverySettings from "./DiscoverySettings";
import {setPortalSession} from "./portalSession";
afterEach(()=>{cleanup();vi.unstubAllGlobals();setPortalSession(undefined);});
const options={cidr:"",sweepMinutes:10,recheckMinutes:5,passiveOnly:false};
it("saves operational settings with workspace authentication only on request",async()=>{
 setPortalSession({user:{id:"u",email:"owner@test.example",name:"Owner"},workspace:"clinic",role:"owner",csrf:"csrf"});
 const fetcher=vi.fn().mockResolvedValueOnce(new Response(JSON.stringify({discoverySettings:options,discoveryNetworks:["10.77.0.0/24"]}))).mockResolvedValueOnce(new Response('{"ok":true}'));
 vi.stubGlobal("fetch",fetcher);render(<DiscoverySettings connected />);
 const subnet=await screen.findByLabelText("Search subnet");
 expect(screen.getByRole("button",{name:"Save discovery settings"})).toBeDisabled();
 fireEvent.change(subnet,{target:{value:"10.77.0.0/25"}});
 fireEvent.change(screen.getByLabelText("Search for quiet devices"),{target:{value:"1"}});
 expect(fetcher).toHaveBeenCalledTimes(1);
 fireEvent.click(screen.getByRole("button",{name:"Save discovery settings"}));
 await screen.findByRole("status");
 const [url,init]=fetcher.mock.calls[1];expect(url).toBe("/api/live/learning/discovery-settings");
 expect(JSON.parse(init.body).discoverySettings).toEqual({...options,cidr:"10.77.0.0/25",sweepMinutes:1});
 expect(init.headers.get("X-Sentinel-Workspace")).toBe("clinic");expect(init.headers.get("X-Sentinel-CSRF")).toBe("csrf");
});
it("disables active scan options in passive mode and preserves them when cancelled",async()=>{
 vi.stubGlobal("fetch",vi.fn().mockResolvedValue(new Response(JSON.stringify({discoverySettings:options}))));
 render(<DiscoverySettings connected />);await screen.findByLabelText("Send discovery queries");
 fireEvent.click(screen.getByLabelText("Send discovery queries"));expect(screen.getByLabelText("Search subnet")).toBeDisabled();expect(screen.getByLabelText("Search for quiet devices")).toBeDisabled();
 fireEvent.click(screen.getByRole("button",{name:"Cancel"}));expect(screen.getByLabelText("Search subnet")).toBeEnabled();expect(screen.getByRole("button",{name:"Save discovery settings"})).toBeDisabled();
});
it("keeps offline settings read-only and displays collector validation failures",async()=>{
 const fetcher=vi.fn().mockImplementation((_url,init)=>Promise.resolve(new Response(JSON.stringify(init?.method==="POST"?{error:"choose a subnet within this collector's connected local network"}:{discoverySettings:options}),{status:init?.method==="POST"?400:200})));
 vi.stubGlobal("fetch",fetcher);const view=render(<DiscoverySettings connected={false}/>);await screen.findByLabelText("Search subnet");expect(screen.getByLabelText("Search subnet")).toBeDisabled();
 view.rerender(<DiscoverySettings connected/>);await waitFor(()=>expect(screen.getByLabelText("Search subnet")).toBeEnabled());
 fireEvent.change(screen.getByLabelText("Search subnet"),{target:{value:"10.99.0.0/24"}});fireEvent.click(screen.getByRole("button",{name:"Save discovery settings"}));expect(await screen.findByRole("alert")).toHaveTextContent("connected local network");expect(screen.queryByRole("status")).not.toBeInTheDocument();
});

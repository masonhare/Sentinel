import { act, fireEvent, render, screen, waitFor, cleanup } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import Portal from "./Portal";
import { portalSession, setPortalSession } from "./portalSession";
vi.mock("./App", () => ({ default: ({ account }: { account: { name: string } }) => <div>Network view for {account.name}</div> }));
afterEach(() => { cleanup(); setPortalSession(undefined); vi.unstubAllGlobals();vi.restoreAllMocks(); history.replaceState(null, "", "/"); });
it("shows a focused loading view until automatic workspace setup finishes",async()=>{
 let finish!:()=>void;const pending=new Promise<{running:boolean;workspace:string}>(resolve=>{finish=()=>resolve({running:true,workspace:'own'});});
 vi.stubGlobal('sentinelDesktop',{connect:vi.fn(()=>pending)});
 vi.stubGlobal('fetch',vi.fn(async(path:string)=>new Response(JSON.stringify(path.endsWith('/me')?{user:{id:'owner',name:'Owner',email:'owner@example.test'},csrf:'csrf'}:[{id:'own',name:'My network',role:'owner'}]))));
 render(<Portal/>);
 await screen.findByRole('heading',{name:'Opening your workspace'});
 expect(screen.getByRole('status')).toHaveTextContent('Preparing local monitoring');
 expect(screen.queryByLabelText('Account and workspace')).not.toBeInTheDocument();
 expect(screen.queryByText('Select a workspace you have access to.')).not.toBeInTheDocument();
 await act(async()=>finish());await screen.findByText('Network view for Owner');
 expect(screen.queryByLabelText('Loading Sentinel')).not.toBeInTheDocument();
});
it("connects the native app's own collector while leaving an invited workspace selected",async()=>{
 history.replaceState(null,"","/?workspace=invited");
 const connect=vi.fn().mockResolvedValue({workspace:"own",running:true});vi.stubGlobal("sentinelDesktop",{connect});
 vi.stubGlobal("fetch",vi.fn(async(path:string)=>new Response(JSON.stringify(path.endsWith("/me")?{user:{id:"owner",name:"Owner",email:"owner@example.test"},csrf:"csrf"}:[{id:"own",name:"My network",role:"owner"},{id:"invited",name:"Other clinic",role:"investigator"}]))));
 render(<Portal/>);await screen.findByText("Network view for Owner");expect(connect).toHaveBeenCalledTimes(1);expect(portalSession()?.workspace).toBe("invited");
});
it("keeps the shared interface usable when native capture cannot start",async()=>{
 vi.stubGlobal("sentinelDesktop",{connect:vi.fn().mockRejectedValue(new Error("Install Wireshark with Npcap."))});
 vi.stubGlobal("fetch",vi.fn(async(path:string)=>new Response(JSON.stringify(path.endsWith("/me")?{user:{id:"owner",name:"Owner",email:"owner@example.test"},csrf:"csrf"}:[{id:"own",name:"My network",role:"owner"}]))));
 render(<Portal/>);await screen.findByText("Network view for Owner");expect(screen.getByRole("status")).toHaveTextContent("Install Wireshark");
});
it("opens recovery from sign-in and keeps reset secrets out of the address bar",async()=>{
 const fetcher=vi.fn().mockResolvedValue(new Response('{"error":"Sign in"}',{status:401}));vi.stubGlobal("fetch",fetcher);
 const page=render(<Portal/>);
 fireEvent.click(await screen.findByRole("button",{name:"Forgot password?"}));
 expect(screen.getByRole("heading",{name:"Forgot password?"})).toBeInTheDocument();
 page.unmount();history.replaceState(null,"","/#reset=private-reset-token");render(<Portal/>);
 expect(await screen.findByRole("form",{name:"Reset password"})).toBeInTheDocument();
 expect(location.hash).toBe("");
 expect(fetcher.mock.calls.every(([path])=>!String(path).includes("private-reset-token"))).toBe(true);
});
it("automatically connects an owned desktop workspace without a setup menu", async () => {
  let connected=false;
  history.replaceState(null, "", "/?workspace=invited");
  const fetcher=vi.fn(async(path:string,init?:RequestInit)=>{
    if(path.endsWith('/me')) return new Response(JSON.stringify({user:{id:'owner',name:'Owner',email:'owner@example.test'},csrf:'csrf',desktopMode:'live'}));
    if(path.endsWith('/desktop-collector')) {
      expect(JSON.parse(init!.body as string)).toEqual({});
      expect(new Headers(init?.headers).get('X-Sentinel-Workspace')).toBe('demo');
      connected=true; return new Response(JSON.stringify({workspace:'live'}));
    }
    return new Response(JSON.stringify([{id:'invited',name:'Other clinic',role:'investigator',collectionStatus:'Connected'},{id:'demo',name:'Demo',role:'owner',collectionStatus:'Disconnected'},...(connected?[{id:'live',name:'My network (live)',role:'owner',collectionStatus:'Connecting'}]:[])]));
  });
  vi.stubGlobal('fetch',fetcher);render(<Portal/>);
  await waitFor(()=>expect(portalSession()?.workspace).toBe('live'));
  expect(screen.queryByRole('button',{name:'Connect this computer'})).not.toBeInTheDocument();
  expect(screen.queryByLabelText('Local operator setup key')).not.toBeInTheDocument();
  expect(fetcher.mock.calls.filter(([path])=>path.endsWith('/desktop-collector'))).toHaveLength(1);
});
it("uses the LAN invitation URL returned by the portal", async () => {
  vi.stubGlobal("fetch", vi.fn(async (path: string) => new Response(JSON.stringify(path.endsWith("/me") ? { user: {id:"owner",name:"Owner",email:"owner@example.test"},csrf:"csrf" } : path.endsWith("/invite") ? {token:"private-token",invitationURL:"https://192.168.4.30:8443/?invite=private-token"} : [{id:"clinic",name:"Clinic",role:"owner",collectionStatus:"No collector configured"}]))));
  render(<Portal/>);
  await screen.findByText("Network view for Owner");
  fireEvent.click(screen.getByRole("button",{name:"Workspace access"}));
  expect(screen.queryByLabelText("Recipient’s account email")).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole("button",{name:"Generate link"}));
  await waitFor(()=>expect(screen.getByLabelText("Private invitation link")).toHaveValue("https://192.168.4.30:8443/?invite=private-token"));
});
async function invitationForCopy() {
 vi.stubGlobal('fetch',vi.fn(async(path:string)=>new Response(JSON.stringify(path.endsWith('/me')?{user:{id:'owner',name:'Owner',email:'owner@example.test'},csrf:'csrf'}:path.endsWith('/invite')?{token:'copy-test-token',invitationURL:'https://portal.example.test/?invite=copy-test-token'}:[{id:'clinic',name:'Clinic',role:'owner'}]))));
 render(<Portal/>);await screen.findByText('Network view for Owner');
 fireEvent.click(screen.getByRole('button',{name:'Workspace access'}));
 fireEvent.click(screen.getByRole('button',{name:'Generate link'}));
 await waitFor(()=>expect(screen.getByLabelText('Private invitation link')).toHaveValue('https://portal.example.test/?invite=copy-test-token'));
 return screen.getByLabelText('Private invitation link') as HTMLTextAreaElement;
}
it('uses native desktop copying even when browser clipboard permission is denied',async()=>{
 const nativeCopy=vi.fn().mockResolvedValue({ok:true}),browserCopy=vi.fn().mockRejectedValue(new Error('Denied'));
 vi.stubGlobal('sentinelDesktop',{copyInvitation:nativeCopy,connect:vi.fn().mockResolvedValue({workspace:'clinic',running:true})});
 vi.stubGlobal('navigator',{clipboard:{writeText:browserCopy}});
 const field=await invitationForCopy();fireEvent.click(screen.getByRole('button',{name:'Copy link'}));
 await screen.findByRole('button',{name:'Copied'});
 expect(nativeCopy).toHaveBeenCalledWith(field.value);expect(browserCopy).not.toHaveBeenCalled();
 expect(screen.getByText(/Invitation link copied/)).toBeInTheDocument();
});
it('selects the link after browser copy failure and clears the error on a successful retry',async()=>{
 const copy=vi.fn().mockRejectedValueOnce(new Error('Denied')).mockResolvedValue(undefined);
 vi.stubGlobal('navigator',{clipboard:{writeText:copy}});
 const field=await invitationForCopy();fireEvent.click(screen.getByRole('button',{name:'Copy link'}));
 await screen.findByText(/Could not copy automatically/);
 expect(field).toHaveFocus();expect(field.selectionStart).toBe(0);expect(field.selectionEnd).toBe(field.value.length);
 fireEvent.click(screen.getByRole('button',{name:'Copy link'}));await screen.findByRole('button',{name:'Copied'});
 expect(screen.queryByText(/Could not copy automatically/)).not.toBeInTheDocument();
 expect(copy).toHaveBeenCalledTimes(2);
});
it('offers manual copying when the browser clipboard API is unavailable',async()=>{
 vi.stubGlobal('navigator',{});const field=await invitationForCopy();
 fireEvent.click(screen.getByRole('button',{name:'Copy link'}));
 await screen.findByText(/press Ctrl\+C/);expect(field.selectionEnd).toBe(field.value.length);
});
it("emails an invitation only when the owner explicitly chooses that action", async () => {
  const fetcher=vi.fn(async(path:string,init?:RequestInit)=>{
    if(path.endsWith("/me"))return new Response(JSON.stringify({user:{id:"owner",name:"Owner",email:"owner@example.test"},csrf:"csrf"}));
    if(path.endsWith("/invite")){expect(JSON.parse(init!.body as string)).toEqual({email:"tech@example.test",sendEmail:true});return new Response(JSON.stringify({token:"private-token",invitationURL:"https://portal.example.test/?invite=private-token",emailState:"queued"}));}
    return new Response(JSON.stringify([{id:"clinic",name:"Clinic",role:"owner",collectionStatus:"No collector configured"}]));
  });
  vi.stubGlobal("fetch",fetcher);render(<Portal/>);
  await screen.findByText("Network view for Owner");
  fireEvent.click(screen.getByRole("button",{name:"Workspace access"}));
  fireEvent.click(screen.getByRole("button",{name:"By email"}));
  fireEvent.change(screen.getByLabelText("Recipient’s account email"),{target:{value:"tech@example.test"}});
  expect(fetcher.mock.calls.some(([path])=>path.endsWith("/invite"))).toBe(false);
  fireEvent.click(screen.getByRole("button",{name:"Send invitation email"}));
  await screen.findByText(/Invitation created and email queued/);
  expect(screen.getByLabelText("Private invitation link")).toHaveValue("https://portal.example.test/?invite=private-token");
});
it("requires sign-in, retains My network, and adds an invited clinic without another server", async () => {
  let invited = false;
  const fetcher = vi.fn(async (url: string, init?: RequestInit) => {
    if (url === "/api/portal/me") return new Response(JSON.stringify({ error: "sign in" }), { status: 401 });
    if (url === "/api/portal/login") return new Response(JSON.stringify({ user: { id: "tech", name: "Technician", email: "tech@example.test" }, csrf: "csrf" }));
    if (url === "/api/portal/accept") { expect(new Headers(init?.headers).get("X-Sentinel-CSRF")).toBe("csrf"); invited = true; return new Response("{}"); }
    if (url === "/api/portal/workspaces") return new Response(JSON.stringify([{ id: "own", name: "My network", role: "owner", collectionStatus: "No collector configured" }, ...(invited ? [{ id: "clinic", name: "Clinic", role: "investigator", collectionStatus: "No collector configured" }] : [])]));
    if (url === "/api/portal/logout") return new Response("{}");
    throw new Error(`Unexpected fetch ${url}`);
  });
  vi.stubGlobal("fetch", fetcher);
  render(<Portal/>);
  await screen.findByRole("heading", { name: "Sign in" });
  expect(screen.queryByText(/Network view/)).not.toBeInTheDocument();
  fireEvent.change(screen.getByLabelText("Email"), { target: { value: "tech@example.test" } });
  fireEvent.change(screen.getByLabelText("Password"), { target: { value: "password-123456" } });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  await screen.findByText("Network view for Technician");
  expect(portalSession()?.workspace).toBe("own");
  fireEvent.click(screen.getByRole("button", { name: "Workspace access" }));
  fireEvent.change(screen.getByLabelText("Accept a workspace invitation"), { target: { value: "private-invite" } });
  fireEvent.click(screen.getByRole("button", { name: "Accept invitation" }));
  await screen.findByRole("option", { name: "Clinic — Investigator" });
  expect(screen.getByRole("option", { name: "My network — Owner" })).toBeInTheDocument();
  fireEvent.change(screen.getByLabelText("Workspace"), { target: { value: "clinic" } });
  expect(portalSession()?.workspace).toBe("clinic");
  expect(portalSession()?.role).toBe("investigator");
  expect(screen.queryByRole("button", { name: "Generate link" })).not.toBeInTheDocument();
  fireEvent.change(screen.getByLabelText("Workspace"), { target: { value: "own" } });
  expect(portalSession()?.workspace).toBe("own");
  fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
  await waitFor(() => expect(portalSession()).toBeUndefined());
  await screen.findByRole("heading", { name: "Sign in" });
  expect(fetcher.mock.calls.some(([url]) => /capture|collector|learning/.test(url))).toBe(false);
});
it("does not fall back to another network for an unauthorized workspace link", async () => {
  history.replaceState(null, "", "/?workspace=secret-clinic");
  vi.stubGlobal("fetch", vi.fn(async (url: string) => new Response(JSON.stringify(url.endsWith("/me") ? { user: { id: "u", name: "User", email: "u@example.test" }, csrf: "csrf" } : [{ id: "own", name: "My network", role: "owner" }]))));
  render(<Portal/>);
  await screen.findByText("You do not have access to the requested workspace.");
  expect(screen.queryByText(/Network view/)).not.toBeInTheDocument();
});

it("redirects a retired owner-workspace link to the consolidated collection", async () => {
 history.replaceState(null,"","/?workspace=retired-demo");
 vi.stubGlobal("fetch",vi.fn(async(path:string)=>new Response(JSON.stringify(path.endsWith("/me")?{user:{id:"owner",name:"Owner",email:"owner@example.test"},csrf:"csrf"}:[{id:"canonical",name:"My network",role:"owner",previousIDs:["retired-demo"],collectionStatus:"Connected"}]))));
 render(<Portal/>);
 await screen.findByText("Network view for Owner");
 expect(portalSession()?.workspace).toBe("canonical");
 expect(new URLSearchParams(location.search).get("workspace")).toBe("canonical");
 expect(screen.getAllByRole("option",{name:/Owner/})).toHaveLength(1);
});

it("identifies the isolated clinic demo and its pre-created sign-in accounts", async () => {
 vi.stubGlobal("fetch",vi.fn(async()=>new Response(JSON.stringify({error:"Sign in"}),{status:401})));
 render(<Portal demo/>);
 expect(await screen.findByText(/Clinic demo: sign in as john@clinic.com/)).toHaveTextContent("Bob IT");
 expect(screen.getByText(/Clinic demo: sign in/)).toHaveTextContent("separate from real capture");
});

it("shows people and pending links, and confirms removing investigator access", async()=>{
 const fetcher=vi.fn(async(path:string,init?:RequestInit)=>{
  if(path.endsWith("/me"))return new Response(JSON.stringify({user:{id:"owner",name:"Owner",email:"owner@example.test"},csrf:"csrf"}));
  if(path.endsWith("/access"))return new Response(JSON.stringify({members:[{id:"owner",name:"Owner",email:"owner@example.test",role:"owner"},{id:"tech",name:"Bob IT",email:"tech@clinic.test",role:"investigator"}],invitations:[{id:"link-hash",email:"",expires:1800000000}]}));
  if(path.endsWith("/revoke")||path.endsWith("/revoke-invite")){expect(init?.method).toBe("POST");return new Response("{}");}
  return new Response(JSON.stringify([{id:"clinic",name:"Clinic",role:"owner"}]));
 });
 vi.stubGlobal("fetch",fetcher);render(<Portal/>);await screen.findByText("Network view for Owner");
 fireEvent.click(screen.getByRole("button",{name:"Workspace access"}));
 await screen.findByText("Bob IT");expect(screen.getByText("First person to accept · one use",{exact:false})).toBeInTheDocument();
 fireEvent.click(screen.getByRole("button",{name:"Remove access"}));
 expect(fetcher.mock.calls.some(([path])=>path.endsWith("/revoke"))).toBe(false);
 fireEvent.click(screen.getByRole("button",{name:"Confirm removal"}));
 await waitFor(()=>expect(fetcher.mock.calls.some(([path,init])=>path.endsWith("/revoke")&&JSON.parse(init!.body as string).email==="tech@clinic.test")).toBe(true));
});

it("opens access over the current page and closes with Escape without changing workspaces", async()=>{
 vi.stubGlobal("fetch",vi.fn(async(path:string)=>new Response(JSON.stringify(path.endsWith("/me")?{user:{id:"owner",name:"Owner",email:"owner@example.test"},csrf:"csrf"}:path.endsWith("/access")?{members:[],invitations:[]}:[{id:"clinic",name:"Clinic",role:"owner"}]))));
 render(<Portal/>);await screen.findByText("Network view for Owner");
 const trigger=screen.getByRole("button",{name:"Workspace access"});trigger.focus();
 fireEvent.click(trigger);
 const dialog=await screen.findByRole("dialog",{name:"Workspace access"});
 expect(document.body.style.overflow).toBe("hidden");
 expect(dialog).toContainElement(screen.getByRole("button",{name:"Generate link"}));
 expect(document.querySelector(".portal-workspace")).not.toContainElement(dialog);
 fireEvent(dialog,new Event("cancel",{bubbles:true,cancelable:true}));
 await waitFor(()=>expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
 expect(document.body.style.overflow).toBe("");expect(trigger).toHaveFocus();
 expect(portalSession()?.workspace).toBe("clinic");expect(screen.getByText("Network view for Owner")).toBeInTheDocument();
});

it("creates an account using only name, email and password, without setup fields",async()=>{
 const fetcher=vi.fn(async(path:string,init?:RequestInit)=>{
  if(path.endsWith("/me"))return new Response('{}',{status:401});
  if(path.endsWith("/register")){expect(JSON.parse(init!.body as string)).toEqual({name:"New owner",email:"new@example.test",password:"password-long-enough"});return new Response(JSON.stringify({user:{id:"new",name:"New owner",email:"new@example.test"},csrf:"csrf"}));}
  return new Response(JSON.stringify([{id:"own",name:"My network",role:"owner",collectionStatus:"No collector configured"}]));
 });
 vi.stubGlobal("fetch",fetcher);render(<Portal/>);await screen.findByRole("heading",{name:"Sign in"});fireEvent.click(screen.getByRole("button",{name:"Create an account"}));
 expect(screen.queryByLabelText(/setup key/i)).not.toBeInTheDocument();expect(screen.queryByLabelText("Invitation link or token")).not.toBeInTheDocument();
 fireEvent.change(screen.getByLabelText("Your name"),{target:{value:"New owner"}});fireEvent.change(screen.getByLabelText("Email"),{target:{value:"new@example.test"}});fireEvent.change(screen.getByLabelText("Password"),{target:{value:"password-long-enough"}});fireEvent.click(screen.getByRole("button",{name:"Create account"}));
 await screen.findByText("Network view for New owner");expect(portalSession()?.workspace).toBe("own");
});
it("shows the server's duplicate-account guidance",async()=>{
 vi.stubGlobal("fetch",vi.fn(async(path:string)=>new Response(JSON.stringify({error:path.endsWith("/register")?"An account with this email already exists. Sign in instead.":"Sign in"}),{status:path.endsWith("/register")?409:401})));
 render(<Portal/>);await screen.findByRole("heading",{name:"Sign in"});fireEvent.click(screen.getByRole("button",{name:"Create an account"}));
 fireEvent.change(screen.getByLabelText("Your name"),{target:{value:"Owner"}});fireEvent.change(screen.getByLabelText("Email"),{target:{value:"existing@example.test"}});fireEvent.change(screen.getByLabelText("Password"),{target:{value:"password-long-enough"}});fireEvent.click(screen.getByRole("button",{name:"Create account"}));expect(await screen.findByRole("alert")).toHaveTextContent("Sign in instead");
});

it("returns to sign-in and clears workspace access after an account security action",async()=>{
 vi.stubGlobal("fetch",vi.fn(async(path:string)=>new Response(JSON.stringify(path.endsWith("/me")?{user:{id:"owner",name:"Owner",email:"owner@example.test"},csrf:"csrf"}:[{id:"clinic",name:"Clinic",role:"owner",collectionStatus:"Connected"}]))));
 render(<Portal/>);await screen.findByText("Network view for Owner");
 window.dispatchEvent(new CustomEvent("sentinel-account-ended",{detail:"Password changed. Sign in with your new password."}));
 await screen.findByRole("heading",{name:"Sign in"});expect(screen.getByRole("status")).toHaveTextContent("Password changed");expect(portalSession()).toBeUndefined();expect(screen.queryByText("Network view for Owner")).not.toBeInTheDocument();expect(new URLSearchParams(location.search).has("workspace")).toBe(false);
});
it("accepts browser-filled sign-in fields immediately after resetting a password",async()=>{
 history.replaceState(null,"","/#reset=reset-token-for-test");
 const fetcher=vi.fn(async(path:string)=>{
  if(path.endsWith("/reset-password"))return new Response('{"message":"Password changed. Sign in with your new password."}');
  return new Response('{"error":"Email or password is incorrect. Try again."}',{status:400});
 });
 vi.stubGlobal("fetch",fetcher);const user=userEvent.setup();render(<Portal/>);
 await user.type(screen.getByLabelText("New password"),"new-password-for-test");
 await user.type(screen.getByLabelText("Confirm new password"),"new-password-for-test");
 await user.click(screen.getByRole("button",{name:"Save new password"}));
 await screen.findByRole("heading",{name:"Sign in"});
 const email=screen.getByLabelText("Email") as HTMLInputElement;
 const password=screen.getByLabelText("Password") as HTMLInputElement;
 // A password manager may populate DOM values without firing React change events.
 const setValue=Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value")!.set!;
 setValue.call(email,"autofilled@example.test");setValue.call(password,"autofilled-password");
 await user.click(screen.getByRole("button",{name:"Sign in"}));
 await screen.findByRole("alert");
 const login=fetcher.mock.calls.find(([path])=>path.endsWith("/login"));
 expect(JSON.parse((login as unknown as [string,RequestInit])[1].body as string)).toEqual({email:"autofilled@example.test",password:"autofilled-password"});
 await user.click(email);expect(email).toHaveFocus();await user.clear(email);await user.type(email,"edited@example.test");
 await user.click(password);expect(password).toHaveFocus();await user.clear(password);await user.type(password,"edited-password-for-test");
 expect(email).toHaveValue("edited@example.test");expect(password).toHaveValue("edited-password-for-test");
});

it("keeps workspace renaming without exposing manual collector credentials",async()=>{
 vi.stubGlobal('fetch',vi.fn(async(path:string)=>new Response(JSON.stringify(path.endsWith('/me')?{user:{id:'owner',name:'Owner',email:'owner@example.test'},csrf:'csrf'}:path.endsWith('/access')?{members:[],invitations:[]}:[{id:'own',name:'My network',role:'owner'}]))));
 render(<Portal/>);await screen.findByText('Network view for Owner');
 fireEvent.click(screen.getByRole('button',{name:'Workspace access'}));
 expect(screen.getByLabelText('Workspace name')).toBeInTheDocument();
 expect(screen.queryByText('Collector connection')).not.toBeInTheDocument();
 expect(screen.queryByRole('button',{name:/collector credential|Revoke collector access/})).not.toBeInTheDocument();
 expect(screen.queryByRole('button',{name:'Leave workspace'})).not.toBeInTheDocument();
});
it("lets investigators confirm leaving and returns them to their own workspace",async()=>{
 history.replaceState(null,'','/?workspace=clinic');
 const fetcher=vi.fn(async(path:string,init?:RequestInit)=>{
  if(path.endsWith('/me'))return new Response(JSON.stringify({user:{id:'tech',name:'Technician',email:'tech@example.test'},csrf:'csrf'}));
  if(path.endsWith('/leave')){expect(new Headers(init?.headers).get('X-Sentinel-Workspace')).toBe('clinic');expect(new Headers(init?.headers).get('X-Sentinel-CSRF')).toBe('csrf');return new Response('{}');}
  return new Response(JSON.stringify([{id:'own',name:'My network',role:'owner'},{id:'clinic',name:'Clinic',role:'investigator'}]));
 });
 vi.stubGlobal('fetch',fetcher);render(<Portal/>);await screen.findByText('Network view for Technician');
 fireEvent.click(screen.getByRole('button',{name:'Workspace access'}));
 fireEvent.click(screen.getByRole('button',{name:'Leave workspace'}));
 expect(screen.getByRole('group',{name:'Confirm leaving workspace'})).toHaveTextContent('need an invitation');
 expect(fetcher.mock.calls.some(([p])=>p.endsWith('/leave'))).toBe(false);
 fireEvent.click(screen.getByRole('button',{name:'Cancel'}));
 expect(screen.queryByRole('button',{name:'Confirm leave'})).not.toBeInTheDocument();
 fireEvent.click(screen.getByRole('button',{name:'Leave workspace'}));
 fireEvent.click(screen.getByRole('button',{name:'Confirm leave'}));
 await screen.findByText('You left Clinic. Your own network is still available.');
 expect(portalSession()?.workspace).toBe('own');expect(location.search).toBe('?workspace=own');
 expect(screen.queryByRole('option',{name:'Clinic — Investigator'})).not.toBeInTheDocument();
 expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
});
it("retains shared access and explains a failed leave request",async()=>{
 history.replaceState(null,'','/?workspace=clinic');
 vi.stubGlobal('fetch',vi.fn(async(path:string)=>new Response(JSON.stringify(path.endsWith('/me')?{user:{id:'tech',name:'Technician',email:'tech@example.test'},csrf:'csrf'}:path.endsWith('/leave')?{error:'Could not leave workspace. Try again.'}:[{id:'own',name:'My network',role:'owner'},{id:'clinic',name:'Clinic',role:'investigator'}]),{status:path.endsWith('/leave')?503:200})));
 render(<Portal/>);await screen.findByText('Network view for Technician');
 fireEvent.click(screen.getByRole('button',{name:'Workspace access'}));fireEvent.click(screen.getByRole('button',{name:'Leave workspace'}));fireEvent.click(screen.getByRole('button',{name:'Confirm leave'}));
 expect(await screen.findByRole('alert')).toHaveTextContent('Could not leave workspace');
 expect(portalSession()?.workspace).toBe('clinic');expect(screen.getByRole('button',{name:'Confirm leave'})).toBeEnabled();
});

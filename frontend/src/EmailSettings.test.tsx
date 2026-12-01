import { StrictMode } from "react";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import EmailSettings from "./EmailSettings";
import { setPortalSession } from "./portalSession";

afterEach(() => { cleanup();vi.useRealTimers(); setPortalSession(undefined); vi.unstubAllGlobals(); });
const config = { host: "smtp.example.test", port: 587, transport: "starttls", username: "sender@example.test", from: "sender@example.test", senderName: "Sentinel", managerName: "Clinic Manager", replyTo: "manager@example.test", networkName: "Clinic", baseURL: "https://portal.example.test", alerts: ["manager@example.test"], digests: ["manager@example.test"], audits: ["it@example.test"], immediate: false, auditEnabled: true, minimum: "high", cooldownMinutes: 60, hourlyLimit: 10, digestSchedule: "off", auditSchedule: "off", hourUTC: 9, weekdayUTC: 1, auditHours: 24 };
function setup(rejectAudit = false, initial: Omit<typeof config, "alerts" | "digests" | "audits"> & { alerts: string[] | null; digests: string[] | null; audits: string[] | null } = config, passwordSet = true) {
  let saved = structuredClone(initial);
  setPortalSession({ user: { id: "manager", name: "John Manager", email: "john@clinic.com" }, workspace: "clinic", csrf: "csrf", role: "owner" });
  const fetcher = vi.fn(async (url: string, init?: RequestInit) => {
    if (url.endsWith("settings")) {
      if (init?.method === "POST") { const body = JSON.parse(init.body as string); saved = body.config; passwordSet = !!body.password || (passwordSet && !body.clearPassword); return new Response(JSON.stringify({ saved: true })); }
      return new Response(JSON.stringify({ config: saved, senderReady: passwordSet, nextAudit: 0, nextDigest: 0 }));
    }
    if (url.endsWith("history") || url.endsWith("outcomes")) return new Response("[]");
    if (url.endsWith("audit") && rejectAudit) return new Response(JSON.stringify({ error: "Audit could not be queued" }), { status: 503 });
    if (url.endsWith("settings/reset")) { saved = { ...saved, from: "", username: "", host: "", replyTo: "", alerts: [], digests: [], audits: [], auditEnabled: false, immediate: false }; passwordSet = false; }
    return new Response(JSON.stringify({ id: "queued-id", state: "queued" }), { status: 202 });
  });
  vi.stubGlobal("fetch", fetcher); return fetcher;
}
async function editSetup() { fireEvent.click(await screen.findByText("Edit email setup")); await screen.findByRole("button", { name: "Save email settings" }); }
it('keeps delivery progress on the send button and starts another report only on request',async()=>{
 const fetcher=setup(),original=fetcher.getMockImplementation()!;
 let release!:(value:Response)=>void;let deliveryState='queued';
 fetcher.mockImplementation(async(url:string,init?:RequestInit)=>{
  if(url.endsWith('audit'))return new Promise<Response>(resolve=>{release=resolve;});
  if(url.endsWith('history'))return new Response(JSON.stringify([{id:'queued-id',kind:'audit',state:deliveryState,recipients:['it@example.test'],subject:'Audit',created:1,attempts:0,error:''}]));
  return original(url,init);
 });
 vi.useFakeTimers();await act(async()=>{render(<EmailSettings/>);});fireEvent.click(screen.getByRole('button',{name:'Review report email'}));
 fireEvent.click(screen.getByRole('button',{name:'Send report to IT'}));
 expect(screen.getByRole('button',{name:'Sending report…'})).toBeDisabled();expect(screen.queryByRole('button',{name:'Keep editing'})).not.toBeInTheDocument();
 await act(async()=>release(new Response(JSON.stringify({id:'queued-id',state:'queued'}),{status:202})));
 expect(screen.getByRole('button',{name:'Queued for IT'})).toBeDisabled();
 expect(screen.queryByRole('button',{name:'Review report email'})).not.toBeInTheDocument();
 expect(screen.queryByText(/Report queued for IT/)).not.toBeInTheDocument();
 deliveryState='accepted';await act(async()=>{await vi.advanceTimersByTimeAsync(7000);});
 expect(screen.getByRole('button',{name:/Report sent/})).toBeDisabled();
 fireEvent.click(screen.getByRole('button',{name:'Write another report'}));expect(screen.getByRole('button',{name:'Review report email'})).toBeInTheDocument();
 expect(fetcher.mock.calls.filter(([url])=>url.endsWith('audit'))).toHaveLength(1);
});
it.each([['failed','Delivery failed'],['uncertain','Delivery unconfirmed']])('shows %s delivery on the report action without automatically resetting the form',async(state,label)=>{
 const fetcher=setup(),original=fetcher.getMockImplementation()!;
 fetcher.mockImplementation(async(url:string,init?:RequestInit)=>url.endsWith('history')?new Response(JSON.stringify([{id:'queued-id',kind:'audit',state,recipients:['it@example.test'],subject:'Audit',created:1,attempts:1,error:''}])):original(url,init));
 render(<EmailSettings/>);fireEvent.click(await screen.findByRole('button',{name:'Review report email'}));fireEvent.click(screen.getByRole('button',{name:'Send report to IT'}));
 expect(await screen.findByRole('button',{name:label})).toBeDisabled();expect(screen.queryByRole('button',{name:'Review report email'})).not.toBeInTheDocument();
});
const blank = { ...config, host: "", username: "", from: "", replyTo: "", managerName: "", networkName: "", alerts: [], digests: [], audits: [], auditEnabled: false };

it('shows demo delivery honestly and opens a text preview without rendering email HTML',async()=>{
 const fetcher=setup(),original=fetcher.getMockImplementation()!;
 fetcher.mockImplementation(async(url:string,init?:RequestInit)=>{
  if(url.endsWith('settings')&&!init?.method)return new Response(JSON.stringify({config,senderReady:true,demoMail:true}));
  if(url.endsWith('history'))return new Response(JSON.stringify([{id:'preview-id',state:'simulated',kind:'test',recipients:['manager@example.test'],subject:'Demo test',created:1,attempts:1,error:'No email was sent.'}]));
  if(url.includes('preview?id='))return new Response(JSON.stringify({subject:'Demo test',to:'manager@example.test',text:'<img src=x onerror=alert(1)>',attachments:['sentinel-audit.html']}));
  return original(url,init);
 });
 render(<EmailSettings/>);
 expect(await screen.findByText('Demo email previews')).toBeInTheDocument();
 expect(screen.getByRole('button',{name:'Create test preview'})).toBeInTheDocument();
 fireEvent.click(screen.getByText(/Demo outbox/));fireEvent.click(screen.getByRole('button',{name:'View preview'}));
 const preview=await screen.findByRole('region',{name:'Demo email preview'});
 expect(within(preview).getByText('<img src=x onerror=alert(1)>')).toBeInTheDocument();
 expect(preview.querySelector('img')).toBeNull();
});

it("requires reviewing report addresses before queuing with scoped credentials", async () => {
  const fetcher = setup(); render(<StrictMode><EmailSettings/></StrictMode>);
  await screen.findByRole("button", { name: "Review report email" });
  expect(screen.getByText("Edit email setup").closest("details")).not.toHaveAttribute("open");
  fireEvent.change(screen.getByLabelText("What would you like IT to check?"), { target: { value: "Please check this laptop's upload" } });
  expect(fetcher.mock.calls.some(([url]) => url.endsWith("audit"))).toBe(false);
  fireEvent.click(screen.getByRole("button", { name: "Review report email" }));
  expect(screen.getByRole("heading", { name: "Ready to send" })).toBeInTheDocument();
  expect(within(screen.getByRole("group", { name: "Report email review" })).getByText("it@example.test")).toBeInTheDocument();
  expect(within(screen.getByRole("group", { name: "Report email review" })).getByText("manager@example.test")).toBeInTheDocument();
  fireEvent.click(screen.getByRole("button", { name: "Send report to IT" }));
  await screen.findByRole("button", { name: "Queued for IT" });
  const [, init] = fetcher.mock.calls.find(([url]) => url.endsWith("audit"))!;
  const body = JSON.parse(init!.body as string);
  expect(body.recipient).toBe("it@example.test"); expect(body.message).toContain("Please check"); expect(body.key.length).toBeGreaterThan(16);
  expect(new Date(body.end).getTime() - new Date(body.start).getTime()).toBe(86400000);
  expect(Math.abs(Date.now() - new Date(body.end).getTime())).toBeLessThan(3000);
  expect(new Headers(init?.headers).get("X-Sentinel-Workspace")).toBe("clinic");
  expect(new Headers(init?.headers).get("X-Sentinel-CSRF")).toBe("csrf");
});
it("lets managers configure recipients without sender credentials or automatic sends", async () => {
  const fetcher = setup(false, blank, true); render(<EmailSettings networkName="Demo Clinic"/>);
  await screen.findByLabelText("Your work email");
  expect(screen.getByLabelText("Manager name")).toHaveValue("John Manager");
  expect(screen.getByLabelText("Clinic or business name")).toHaveValue("Demo Clinic");
  for (const label of ["Sending email address", "Gmail app password", "Email provider", "SMTP server"])
    expect(screen.queryByLabelText(label)).not.toBeInTheDocument();
  fireEvent.change(screen.getByLabelText("Your work email"), { target: { value: "manager@example.test" } });
  fireEvent.change(screen.getByLabelText("IT support email"), { target: { value: "helpdesk@example.test" } });
  fireEvent.click(screen.getByRole("checkbox", { name: "Email me important alerts" }));
  fireEvent.click(screen.getByRole("checkbox", { name: "Let me email reports to IT" }));
  fireEvent.click(screen.getByRole("button", { name: "Save email settings" }));
  await screen.findByText(/Email settings saved/);
  const [, init] = fetcher.mock.calls.find(([url, init]) => url.endsWith("settings") && init?.method === "POST")!;
  const body = JSON.parse(init!.body as string);
  expect(body.config).toMatchObject({replyTo:"manager@example.test",alerts:["manager@example.test"],audits:["helpdesk@example.test"]});
  for (const field of ["host","port","transport","username","from","senderName"]) expect(body.config).not.toHaveProperty(field);
  expect(body).not.toHaveProperty("password");
  expect(fetcher.mock.calls.some(([url]) => url.endsWith("audit") || url.endsWith("test"))).toBe(false);
});
it("retains custom recipients and connection settings while changing the manager inbox", async () => {
  const fetcher = setup(false, { ...config, alerts: ["security@example.test"], digests: ["team@example.test"] }); render(<EmailSettings/>);
  await editSetup(); fireEvent.change(screen.getByLabelText("Your work email"), { target: { value: "new-manager@example.test" } });
  fireEvent.click(screen.getByRole("button", { name: "Save email settings" })); await screen.findByText(/Email settings saved/);
  const [, init] = fetcher.mock.calls.find(([url, init]) => url.endsWith("settings") && init?.method === "POST")!;
  expect(JSON.parse(init!.body as string).config).toMatchObject({ alerts: ["security@example.test"], digests: ["team@example.test"] });
});
it("keeps sending disabled when the service sender is unavailable but permits saving preferences", async () => {
 setup(false, config, false); render(<EmailSettings/>); await editSetup();
 expect(screen.getByText(/Email delivery needs service operator setup/)).toBeInTheDocument();
 expect(screen.getByRole("button",{name:"Send test email"})).toBeDisabled();
 expect(screen.getByRole("button",{name:"Save email settings"})).toBeEnabled();
 expect(screen.queryByLabelText("Sending account password")).not.toBeInTheDocument();
});
it("offers preset report periods and rejects reversed custom dates", async () => {
  setup(); render(<EmailSettings/>); await screen.findByLabelText("Include activity from");
  expect(screen.queryByLabelText("Report start (your local time)")).not.toBeInTheDocument();
  fireEvent.change(screen.getByLabelText("Include activity from"), { target: { value: "custom" } });
  fireEvent.change(screen.getByLabelText("Report start (your local time)"), { target: { value: "2026-11-20T12:00" } });
  fireEvent.change(screen.getByLabelText("Report end (your local time)"), { target: { value: "2026-11-19T12:00" } });
  expect(screen.getByRole("button", { name: "Review report email" })).toBeDisabled();
});
it("turns off scheduled reports when report delivery is disabled", async () => {
  const fetcher = setup(false, { ...config, auditSchedule: "daily" }); render(<EmailSettings/>); await editSetup();
  fireEvent.click(screen.getByRole("checkbox", { name: "Let me email reports to IT" }));
  fireEvent.click(screen.getByRole("button", { name: "Save email settings" })); await screen.findByText(/Email settings saved/);
  const [, init] = fetcher.mock.calls.find(([url, init]) => url.endsWith("settings") && init?.method === "POST")!;
  expect(JSON.parse(init!.body as string).config).toMatchObject({ auditEnabled: false, auditSchedule: "off" });
});
it("reports a queue failure without claiming the report was sent", async () => {
  const fetcher=setup(true); render(<EmailSettings/>); await screen.findByRole("button", { name: "Review report email" });
  fireEvent.click(screen.getByRole("button", { name: "Review report email" }));
  fireEvent.click(screen.getByRole("button", { name: "Send report to IT" }));
  await screen.findByRole("alert"); expect(screen.getByRole("alert")).toHaveTextContent("Audit could not be queued");
  expect(screen.queryByRole("status")).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole('button',{name:'Try sending again'}));
  await screen.findByRole('button',{name:'Try sending again'});
  const attempts=fetcher.mock.calls.filter(([url])=>url.endsWith('audit'));expect(attempts).toHaveLength(2);
  expect(JSON.parse(attempts[0][1]!.body as string).key).toBe(JSON.parse(attempts[1][1]!.body as string).key);
});
it("requires confirmation before clearing workspace email settings", async () => {
 const fetcher = setup(); render(<EmailSettings/>);
 fireEvent.click(await screen.findByText("Clear email setup"));
 fireEvent.click(await screen.findByRole("button", { name: "Reset email settings..." }));
 expect(fetcher.mock.calls.some(([url]) => url.endsWith("settings/reset"))).toBe(false);
 fireEvent.click(screen.getByRole("button", { name: "Confirm reset email settings" }));
 await screen.findByText(/Email settings cleared for this workspace/);
 const [, init] = fetcher.mock.calls.find(([url]) => url.endsWith("settings/reset"))!;
 expect(JSON.parse(init!.body as string).confirmation).toBe("RESET EMAIL SETTINGS");
 expect(new Headers(init?.headers).get("X-Sentinel-Workspace")).toBe("clinic");
});

it("loads fresh and saved workspaces when the API returns null recipient lists", async () => {
  const fetcher = setup(false, { ...blank, alerts: null, digests: null, audits: null }, false);
  const view = render(<EmailSettings networkName="Clinic"/>);
  await screen.findByLabelText("Your work email");
  expect(screen.getByLabelText("IT support email")).toHaveValue("");
  expect(screen.queryByText(/Cannot read properties/)).not.toBeInTheDocument();
  view.unmount();
  fetcher.mockRestore();
  setup(false, { ...config, alerts: null, digests: null, audits: null });
  render(<EmailSettings/>);
  await screen.findByText("Edit email setup");
  expect(screen.queryByRole("button", { name: "Review report email" })).not.toBeInTheDocument();
  await editSetup();
  fireEvent.click(screen.getByRole("checkbox", { name: "Let me email reports to IT" }));
  fireEvent.click(screen.getByRole("button", { name: "Save email settings" }));
  await screen.findByText(/Email settings saved/);
});

it("creates an invitation with the report without pasting a link or duplicating the editor", async () => {
 const fetcher=setup(); render(<EmailSettings/>);
 await screen.findByRole("button",{name:"Review report email"});
 fireEvent.click(screen.getByRole("checkbox",{name:"Include a workspace invitation"}));
 expect(screen.queryByLabelText("Private invitation link")).not.toBeInTheDocument();
 expect(fetcher.mock.calls.some(([url])=>url.endsWith("invite")||url.endsWith("audit"))).toBe(false);
 fireEvent.click(screen.getByRole("button",{name:"Review report email"}));
 expect(screen.getByRole("heading",{name:"Ready to send"})).toBeInTheDocument();
 expect(screen.getByText("Included · Investigator access · Single use · Expires in 48 hours")).toBeInTheDocument();
 expect(screen.queryByRole("checkbox",{name:"Include a workspace invitation"})).not.toBeInTheDocument();
 fireEvent.click(screen.getByRole("button",{name:"Keep editing"}));
 expect(screen.getByRole("checkbox",{name:"Include a workspace invitation"})).toBeChecked();
 fireEvent.click(screen.getByRole("button",{name:"Review report email"}));
 fireEvent.click(screen.getByRole("button",{name:"Send report to IT"}));
 await screen.findByRole("button", { name: "Queued for IT" });
 const [,init]=fetcher.mock.calls.find(([url])=>url.endsWith("audit"))!;
 const body=JSON.parse(init!.body as string);
 expect(body.includeInvitation).toBe(true);expect(body).not.toHaveProperty("invitation");
});

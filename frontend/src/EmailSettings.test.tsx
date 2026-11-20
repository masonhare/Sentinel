import { StrictMode } from "react";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import EmailSettings from "./EmailSettings";
import { setPortalSession } from "./portalSession";

afterEach(() => { cleanup(); setPortalSession(undefined); vi.unstubAllGlobals(); });
const config = { host: "smtp.example.test", port: 587, transport: "starttls", username: "sender@example.test", from: "sender@example.test", senderName: "Sentinel", managerName: "Clinic Manager", replyTo: "manager@example.test", networkName: "Clinic", baseURL: "https://portal.example.test", alerts: ["manager@example.test"], digests: ["manager@example.test"], audits: ["it@example.test"], immediate: false, auditEnabled: true, minimum: "high", cooldownMinutes: 60, hourlyLimit: 10, digestSchedule: "off", auditSchedule: "off", hourUTC: 9, weekdayUTC: 1, auditHours: 24 };
function setup(rejectAudit = false) {
  setPortalSession({ user: { id: "manager", name: "Manager", email: "manager@example.test" }, workspace: "clinic", csrf: "csrf", role: "owner" });
  const fetcher = vi.fn(async (url: string, init?: RequestInit) => {
    if (url.endsWith("settings")) return new Response(JSON.stringify(init?.method === "POST" ? { saved: true } : { config, passwordSet: true, nextAudit: 0, nextDigest: 0 }));
    if (url.endsWith("history") || url.endsWith("outcomes")) return new Response("[]");
    if (url.endsWith("audit") && rejectAudit) return new Response(JSON.stringify({ error: "Audit could not be queued" }), { status: 503 });
    return new Response(JSON.stringify({ id: "queued-id", state: "queued" }), { status: 202 });
  });
  vi.stubGlobal("fetch", fetcher); return fetcher;
}
it("loads in StrictMode and requires reviewing audit addresses before queuing with scoped credentials", async () => {
  const fetcher = setup(); render(<StrictMode><EmailSettings/></StrictMode>);
  await screen.findByRole("button", { name: "Review audit email" });
  expect(screen.getByLabelText("SMTP password / app password")).toHaveValue("");
  fireEvent.change(screen.getByLabelText("Question or handoff message for IT"), { target: { value: "Please check this laptop's upload" } });
  expect(fetcher.mock.calls.some(([url]) => url.endsWith("audit"))).toBe(false);
  fireEvent.click(screen.getByRole("button", { name: "Review audit email" }));
  expect(screen.getByText(/^From: sender@example.test/)).toHaveTextContent("To: it@example.test");
  expect(screen.getByText(/^From: sender@example.test/)).toHaveTextContent("Reply-To: manager@example.test");
  fireEvent.click(screen.getByRole("button", { name: "Confirm and queue audit email" }));
  await screen.findByText(/Email queued \(queued-id\)/);
  const [, init] = fetcher.mock.calls.find(([url]) => url.endsWith("audit"))!;
  const body = JSON.parse(init!.body as string);
  expect(body.recipient).toBe("it@example.test"); expect(body.message).toContain("Please check"); expect(body.key.length).toBeGreaterThan(16);
  expect(new Headers(init?.headers).get("X-Sentinel-Workspace")).toBe("clinic");
  expect(new Headers(init?.headers).get("X-Sentinel-CSRF")).toBe("csrf");
});
it("saves a privately entered app password without displaying it back", async () => {
  const fetcher = setup(); render(<EmailSettings/>);
  const password = await screen.findByLabelText("SMTP password / app password");
  fireEvent.change(password, { target: { value: "test-app-password" } });
  fireEvent.click(screen.getByRole("button", { name: "Save email settings" }));
  await waitFor(() => expect(screen.getByRole("status")).toHaveTextContent("Email settings saved"));
  expect(password).toHaveValue("");
  const [, init] = fetcher.mock.calls.find(([url, init]) => url.endsWith("settings") && init?.method === "POST")!;
  expect(JSON.parse(init!.body as string).password).toBe("test-app-password");
  expect(screen.queryByText("test-app-password")).not.toBeInTheDocument();
});
it("reports a queue failure without claiming the audit was sent", async () => {
  setup(true); render(<EmailSettings/>); await screen.findByRole("button", { name: "Review audit email" });
  fireEvent.click(screen.getByRole("button", { name: "Review audit email" }));
  fireEvent.click(screen.getByRole("button", { name: "Confirm and queue audit email" }));
  await screen.findByRole("alert"); expect(screen.getByRole("alert")).toHaveTextContent("Audit could not be queued");
  expect(screen.queryByRole("status")).not.toBeInTheDocument();
});

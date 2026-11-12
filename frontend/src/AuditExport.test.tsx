import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import AuditExport from "./AuditExport";
vi.mock("./api", () => ({ applyAuth: (init: RequestInit) => init }));
afterEach(() => vi.unstubAllGlobals());
describe("audit exports", () => {
 it("requests HTML for exactly the selected period", async () => {
  const fetcher = vi.fn().mockResolvedValue({ ok: false }); vi.stubGlobal("fetch", fetcher);
  render(<AuditExport start="2026-11-01T00:00:00Z" end="2026-11-02T00:00:00Z" />);
  fireEvent.click(screen.getByRole("button", { name: "Export audit HTML" }));
  await screen.findByRole("alert");
  const path = fetcher.mock.calls[0][0] as string;
  const query = new URL(path, "http://localhost").searchParams;
  expect(query.get("findings")).toBe("all");expect(query.get("format")).toBe("html");expect(query.get("start")).toBe("2026-11-01T00:00:00Z");expect(query.get("end")).toBe("2026-11-02T00:00:00Z");
 });
 it("disables export until its period loads and shows the disabled digest status", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, json: async () => ({ enabled: false }) }));
  render(<AuditExport />);expect(screen.getByRole("button", { name: "Export audit HTML" })).toBeDisabled();
  fireEvent.click(screen.getByRole("button", { name: "Check digest schedule" }));
  await waitFor(() => expect(screen.getByRole("status")).toHaveTextContent("Scheduled digest is disabled"));
 });
});

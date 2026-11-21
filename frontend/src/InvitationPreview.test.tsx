import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import InvitationPreview from "./InvitationPreview";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });
it("shows the intended account, workspace and expiry without accepting the invitation", async () => {
  const fetcher = vi.fn(async () => new Response(JSON.stringify({ workspaceName: "Clinic", email: "technician@example.test", role: "investigator", expires: "2026-11-21T20:00:00Z" })));
  vi.stubGlobal("fetch", fetcher);
  render(<InvitationPreview value="https://portal.example.test/?invite=private-invitation-token"/>);
  await screen.findByText("Clinic");
  expect(screen.getByText(/For: technician@example.test/)).toHaveTextContent("Access: Investigator");
  expect(fetcher).toHaveBeenCalledTimes(1);
  const [path, init] = fetcher.mock.calls[0] as unknown as [string, RequestInit];
  expect(path).toBe("/api/portal/invitation-details");
  expect(JSON.parse(init.body as string)).toEqual({ token: "private-invitation-token" });
});
it("clears the previous invitation preview immediately when its input changes", async () => {
  vi.stubGlobal("fetch", vi.fn(async (_path: string, init: RequestInit) => {
    const token = JSON.parse(init.body as string).token;
    return new Response(JSON.stringify({ workspaceName: token === "first-private-token" ? "First Clinic" : "Second Clinic", email: "tech@example.test", role: "investigator", expires: "2026-11-21T20:00:00Z" }));
  }));
  const view = render(<InvitationPreview value="first-private-token"/>);
  await screen.findByText("First Clinic");
  view.rerender(<InvitationPreview value="second-private-token"/>);
  expect(screen.queryByText("First Clinic")).not.toBeInTheDocument();
  await screen.findByText("Second Clinic");
});
it("explains an invalid invitation without showing workspace data", async () => {
  vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ error: "Invitation expired, used, revoked, or unavailable" }), { status: 400 })));
  render(<InvitationPreview value="expired-private-token"/>);
  await waitFor(() => expect(screen.getByLabelText("Invitation details")).toHaveTextContent("Invitation expired, used, revoked, or unavailable"));
  expect(screen.queryByText(/Access: Investigator/)).not.toBeInTheDocument();
});

import {cleanup,fireEvent,render,screen} from "@testing-library/react";
import {afterEach,expect,it,vi} from "vitest";
import AccountSettings from "./AccountSettings";
import {setPortalSession} from "./portalSession";
afterEach(()=>{cleanup();vi.unstubAllGlobals();setPortalSession(undefined);});
it("requires matching new passwords and sends an authenticated password change",async()=>{
 setPortalSession({user:{id:"u",email:"owner@example.test",name:"Owner"},workspace:"clinic",role:"investigator",csrf:"csrf"});
 const fetcher=vi.fn().mockResolvedValue(new Response('{"ok":true}'));vi.stubGlobal("fetch",fetcher);const ended=vi.fn();window.addEventListener("sentinel-account-ended",ended);
 render(<AccountSettings/>);fireEvent.click(screen.getByRole("button",{name:"Change password"}));fireEvent.change(screen.getByLabelText("Current password"),{target:{value:"current-password"}});fireEvent.change(screen.getByLabelText("New password"),{target:{value:"new-password-for-test"}});fireEvent.change(screen.getByLabelText("Confirm new password"),{target:{value:"different-password"}});fireEvent.submit(screen.getByRole("form",{name:"Change your password"}));expect(await screen.findByRole("alert")).toHaveTextContent("do not match");expect(fetcher).not.toHaveBeenCalled();
 fireEvent.change(screen.getByLabelText("Confirm new password"),{target:{value:"new-password-for-test"}});fireEvent.click(screen.getByRole("button",{name:"Save new password"}));await vi.waitFor(()=>expect(ended).toHaveBeenCalledTimes(1));const [url,init]=fetcher.mock.calls[0];expect(url).toBe("/api/portal/account/password");expect(new Headers(init.headers).get("X-Sentinel-CSRF")).toBe("csrf");expect(JSON.parse(init.body)).toEqual({currentPassword:"current-password",newPassword:"new-password-for-test"});window.removeEventListener("sentinel-account-ended",ended);
});
it("opens each account form directly below its own action",()=>{
 render(<AccountSettings/>);
 fireEvent.click(screen.getByRole("button",{name:"Change password"}));
 const passwordForm=screen.getByRole("form",{name:"Change your password"});
 const deleteRow=screen.getByRole("button",{name:"Delete account…"}).closest(".settings-row")!;
 expect(passwordForm.nextElementSibling).toBe(deleteRow);
 expect(passwordForm.previousElementSibling).toContainElement(screen.getByRole("button",{name:"Change password"}));
 fireEvent.click(screen.getByRole("button",{name:"Delete account…"}));
 expect(screen.queryByRole("form",{name:"Change your password"})).not.toBeInTheDocument();
 expect(deleteRow.nextElementSibling).toBe(screen.getByRole("form",{name:"Confirm account deletion"}));
});
it("requests a reset link from the password form without requiring the current password",async()=>{
 setPortalSession({user:{id:"u",email:"owner@example.test",name:"Owner"},workspace:"clinic",role:"owner",csrf:"csrf"});
 const fetcher=vi.fn().mockResolvedValue(new Response('{"message":"If an account matches, a reset link will be sent."}'));vi.stubGlobal("fetch",fetcher);
 render(<AccountSettings/>);fireEvent.click(screen.getByRole("button",{name:"Change password"}));
 expect(screen.getByLabelText("Current password")).toHaveValue("");
 fireEvent.click(screen.getByRole("button",{name:"Email me a reset link"}));
 expect(await screen.findByRole("status")).toHaveTextContent("Reset link requested for owner@example.test");
 expect(fetcher.mock.calls[0][0]).toBe("/api/portal/forgot-password");
 expect(JSON.parse(fetcher.mock.calls[0][1].body)).toEqual({email:"owner@example.test"});
 expect(screen.getByRole("form",{name:"Change your password"})).toBeInTheDocument();
});
it("requires typed confirmation and current password before deleting and can cancel safely",()=>{
 const fetcher=vi.fn();vi.stubGlobal("fetch",fetcher);render(<AccountSettings/>);fireEvent.click(screen.getByRole("button",{name:"Delete account…"}));expect(screen.getByText(/Saved network databases/)).toBeInTheDocument();const submit=screen.getByRole("button",{name:"Permanently delete account"});expect(submit).toBeDisabled();fireEvent.change(screen.getByLabelText("Current password"),{target:{value:"current-password"}});expect(submit).toBeDisabled();fireEvent.change(screen.getByLabelText("Type DELETE MY ACCOUNT"),{target:{value:"DELETE MY ACCOUNT"}});expect(submit).toBeEnabled();fireEvent.click(screen.getByRole("button",{name:"Cancel"}));expect(screen.queryByLabelText("Current password")).not.toBeInTheDocument();expect(fetcher).not.toHaveBeenCalled();
});
it("keeps deletion open when verification fails and submits only after confirmation",async()=>{
 const fetcher=vi.fn().mockResolvedValue(new Response('{"error":"Current password is incorrect."}',{status:403}));vi.stubGlobal("fetch",fetcher);render(<AccountSettings/>);fireEvent.click(screen.getByRole("button",{name:"Delete account…"}));fireEvent.change(screen.getByLabelText("Current password"),{target:{value:"wrong-password"}});fireEvent.change(screen.getByLabelText("Type DELETE MY ACCOUNT"),{target:{value:"DELETE MY ACCOUNT"}});fireEvent.click(screen.getByRole("button",{name:"Permanently delete account"}));expect(await screen.findByRole("alert")).toHaveTextContent("incorrect");expect(fetcher.mock.calls[0][0]).toBe("/api/portal/account/delete");expect(JSON.parse(fetcher.mock.calls[0][1].body)).toEqual({currentPassword:"wrong-password",confirmation:"DELETE MY ACCOUNT"});expect(screen.getByRole("form",{name:"Confirm account deletion"})).toBeInTheDocument();
});

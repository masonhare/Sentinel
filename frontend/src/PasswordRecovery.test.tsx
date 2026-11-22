import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import PasswordRecovery from "./PasswordRecovery";
afterEach(()=>{cleanup();vi.unstubAllGlobals();});

it("requests a link for the sign-in email and shows the generic inbox confirmation",async()=>{
 const fetcher=vi.fn().mockResolvedValue(new Response(JSON.stringify({message:"If an account matches that email, a password reset link will be sent."})));
 vi.stubGlobal("fetch",fetcher);
 render(<PasswordRecovery initialEmail="owner@example.test" onBack={vi.fn()}/>);
 fireEvent.click(screen.getByRole("button",{name:"Email reset link"}));
 expect(await screen.findByRole("status")).toHaveTextContent("If an account matches");
 expect(fetcher.mock.calls[0][0]).toBe("/api/portal/forgot-password");
 expect(JSON.parse(fetcher.mock.calls[0][1].body)).toEqual({email:"owner@example.test"});
 expect(screen.queryByRole("button",{name:"Email reset link"})).not.toBeInTheDocument();
});
it("requires matching passwords and returns to sign-in after a successful reset",async()=>{
 const done=vi.fn();const fetcher=vi.fn().mockResolvedValue(new Response(JSON.stringify({message:"Password changed. Sign in with your new password."})));
 vi.stubGlobal("fetch",fetcher);render(<PasswordRecovery token="private-reset-token" onBack={done}/>);
 fireEvent.change(screen.getByLabelText("New password"),{target:{value:"new-password-for-test"}});
 fireEvent.change(screen.getByLabelText("Confirm new password"),{target:{value:"different-password"}});
 fireEvent.submit(screen.getByRole("form",{name:"Reset password"}));
 expect(await screen.findByRole("alert")).toHaveTextContent("do not match");expect(fetcher).not.toHaveBeenCalled();
 fireEvent.change(screen.getByLabelText("Confirm new password"),{target:{value:"new-password-for-test"}});
 fireEvent.click(screen.getByRole("button",{name:"Save new password"}));
 await waitFor(()=>expect(done).toHaveBeenCalledWith("Password changed. Sign in with your new password."));
 expect(fetcher.mock.calls[0][0]).toBe("/api/portal/reset-password");
 expect(JSON.parse(fetcher.mock.calls[0][1].body)).toEqual({token:"private-reset-token",newPassword:"new-password-for-test"});
});
it("shows an expired-link error without claiming the password changed",async()=>{
 const done=vi.fn();vi.stubGlobal("fetch",vi.fn().mockResolvedValue(new Response(JSON.stringify({error:"This reset link is invalid or expired. Request a new one."}),{status:400})));
 render(<PasswordRecovery token="expired-token" onBack={done}/>);
 for(const name of ["New password","Confirm new password"])fireEvent.change(screen.getByLabelText(name),{target:{value:"new-password-for-test"}});
 fireEvent.click(screen.getByRole("button",{name:"Save new password"}));
 expect(await screen.findByRole("alert")).toHaveTextContent("invalid or expired");expect(done).not.toHaveBeenCalled();
});

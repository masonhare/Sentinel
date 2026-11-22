import { useState } from "react";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import WorkspaceAccessDialog from "./WorkspaceAccessDialog";
afterEach(()=>{cleanup();vi.useRealTimers();vi.restoreAllMocks();});
function Harness({closed}:{closed:()=>void}) {
 const [open,setOpen]=useState(false);
 return <><button onClick={()=>setOpen(true)}>Open access</button>{open && <WorkspaceAccessDialog onClose={()=>{closed();setOpen(false);}}>{close=><><h2 id="workspace-access-title">Workspace access</h2><button onClick={close}>Close panel</button><span>Panel contents</span></>}</WorkspaceAccessDialog>}</>;
}
it("keeps the modal and scroll lock until the panel exit finishes, then restores focus",()=>{
 const closed=vi.fn();render(<Harness closed={closed}/>);const trigger=screen.getByRole("button",{name:"Open access"});trigger.focus();fireEvent.click(trigger);
 const panel=screen.getByRole("dialog");fireEvent.click(screen.getByRole("button",{name:"Close panel"}));expect(panel).toHaveAttribute("data-closing","true");expect(document.body.style.overflow).toBe("hidden");expect(closed).not.toHaveBeenCalled();
 const backdropEnd=new Event("animationend",{bubbles:true});Object.defineProperty(backdropEnd,"animationName",{value:"workspace-backdrop-exit"});fireEvent(panel,backdropEnd);expect(closed).not.toHaveBeenCalled();
 const panelEnd=new Event("animationend",{bubbles:true});Object.defineProperty(panelEnd,"animationName",{value:"workspace-exit"});fireEvent(panel,panelEnd);expect(closed).toHaveBeenCalledTimes(1);expect(screen.queryByRole("dialog")).not.toBeInTheDocument();expect(document.body.style.overflow).toBe("");expect(trigger).toHaveFocus();
});
it("finishes interrupted exits once and cancels timers when unmounted",()=>{
 vi.useFakeTimers();const closed=vi.fn();const view=render(<Harness closed={closed}/>);fireEvent.click(screen.getByRole("button",{name:"Open access"}));const panel=screen.getByRole("dialog");fireEvent(panel,new Event("cancel",{cancelable:true}));fireEvent(panel,new Event("cancel",{cancelable:true}));act(()=>vi.advanceTimersByTime(240));expect(closed).toHaveBeenCalledTimes(1);
 fireEvent.click(screen.getByRole("button",{name:"Open access"}));fireEvent.click(screen.getByRole("button",{name:"Close panel"}));view.unmount();act(()=>vi.runAllTimers());expect(closed).toHaveBeenCalledTimes(1);expect(document.body.style.overflow).toBe("");
});
it("honors the existing operating-system motion setting without an app preference",()=>{
 const original=window.matchMedia("(prefers-reduced-motion: reduce)");vi.spyOn(window,"matchMedia").mockReturnValue({...original,matches:true});const closed=vi.fn();render(<Harness closed={closed}/>);fireEvent.click(screen.getByRole("button",{name:"Open access"}));fireEvent.click(screen.getByRole("button",{name:"Close panel"}));expect(closed).toHaveBeenCalledTimes(1);expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
});

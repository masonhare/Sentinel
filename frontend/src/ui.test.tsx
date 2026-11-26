import { useState } from "react";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { Badge, Icon, ReviewDialog } from "./ui";
import { SeverityBadge } from "./components/Tooltip";

afterEach(() => { cleanup(); vi.restoreAllMocks(); vi.useRealTimers(); });

it("opens through the native modal API, focuses the close button, and restores focus after exit", () => {
  vi.useFakeTimers();
  // Unlike jsdom's generic stub, Chromium rejects showModal on an already-open
  // non-modal dialog. Model that restriction so this regression cannot hide.
  vi.spyOn(HTMLDialogElement.prototype, "showModal").mockImplementation(function (this: HTMLDialogElement) {
    if (this.open) throw new DOMException("Already open non-modally", "InvalidStateError");
    this.setAttribute("open", "");
    this.dataset.nativeModal = "true";
  });
  const closed = vi.fn();
  function Harness() {
    const [open, setOpen] = useState(false);
    return <><button onClick={() => setOpen(true)}>Inspect</button>{open && <ReviewDialog onClose={() => { closed(); setOpen(false); }}><button>Save review</button><button disabled>Unavailable action</button></ReviewDialog>}</>;
  }
  render(<Harness />);
  const trigger = screen.getByRole("button", { name: "Inspect" });
  trigger.focus(); fireEvent.click(trigger);
  const dialog = screen.getByRole("dialog");
  expect(dialog).toHaveAttribute("data-native-modal", "true");
  const close = screen.getByRole("button", { name: "Close review" });
  expect(close).toHaveFocus();
  const save = screen.getByRole("button", { name: "Save review" });
  fireEvent.click(save);
  expect(dialog).not.toHaveAttribute("data-closing");
  save.focus(); fireEvent.keyDown(dialog, { key: "Tab" });
  expect(close).toHaveFocus();
  fireEvent.keyDown(dialog, { key: "Tab", shiftKey: true });
  expect(save).toHaveFocus();
  fireEvent.keyDown(dialog, { key: "Escape" });
  expect(dialog).toHaveAttribute("inert");
  act(() => vi.advanceTimersByTime(240));
  expect(closed).toHaveBeenCalledTimes(1);
  expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  expect(trigger).toHaveFocus();
});

it("keeps a saving review open on Escape and native cancellation", () => {
  const close = vi.fn();
  render(<ReviewDialog saving onClose={close}><p>Saving review</p></ReviewDialog>);
  const dialog = screen.getByRole("dialog");
  fireEvent.keyDown(dialog, { key: "Escape" });
  fireEvent(dialog, new Event("cancel", { cancelable: true }));
  expect(dialog).toHaveAttribute("open");
  expect(close).not.toHaveBeenCalled();
});

it.each([["globe", "circle"], ["activity", "polyline"], ["database", "ellipse"], ["eye", "circle"]])("renders the existing %s icon", (name, shape) => {
  const { container } = render(<Icon name={name} />);
  expect(container.querySelector(`svg ${shape}`)).not.toBeNull();
});

it("uses the same evidence-based critical risk explanation in both badge styles", () => {
  render(<><Badge>critical</Badge><SeverityBadge risk="critical" /></>);
  const badges = screen.getAllByTitle(/Critical risk:/);
  expect(badges).toHaveLength(2);
  expect(badges[0].title).toBe(badges[1].title);
  expect(badges[0].title).toContain("not proof of compromise");
  expect(badges[0].title).not.toContain("probability of compromise");
});

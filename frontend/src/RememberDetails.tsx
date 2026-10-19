import type { ComponentProps } from "react";
import { useViewState } from "./viewState";

export function RememberDetails({ stateKey, open = false, ...props }: ComponentProps<"details"> & { stateKey: string }) {
  const [expanded, setExpanded] = useViewState(stateKey, open);
  return <details {...props} open={expanded} onToggle={event => { const next = event.currentTarget.open; if (next !== expanded) setExpanded(next); }} />;
}

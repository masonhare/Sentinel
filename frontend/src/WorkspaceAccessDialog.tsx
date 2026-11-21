import { useEffect, useRef, type ReactNode } from "react";

import { useDialogExit } from "./useDialogExit";

export default function WorkspaceAccessDialog({ children, onClose }: { children: (requestClose: () => void) => ReactNode; onClose: () => void }) {
  const { closing, requestClose, onAnimationEnd } = useDialogExit(onClose);
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current;
    const previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : undefined;
    const overflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    if (dialog?.showModal) dialog.showModal();
    else dialog?.setAttribute("open", "");
    return () => {
      if (dialog?.open && dialog.close) dialog.close();
      document.body.style.overflow = overflow;
      previousFocus?.focus({ preventScroll: true });
    };
  }, []);
  return <dialog ref={ref} className="workspace-access-dialog" data-closing={closing || undefined} inert={closing || undefined} onAnimationEnd={onAnimationEnd} aria-labelledby="workspace-access-title" onCancel={e => { e.preventDefault(); requestClose(); }}>{children(requestClose)}</dialog>;
}

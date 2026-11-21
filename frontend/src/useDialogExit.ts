import { useCallback, useEffect, useRef, useState, type AnimationEvent } from "react";

// Keep the native modal (and its focus trap/backdrop) alive until its exit ends.
// The fallback also handles interrupted animations and browsers without events.
export function useDialogExit(onClose: () => void) {
  const [closing, setClosing] = useState(false);
  const requested = useRef(false);
  const completed = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const callback = useRef(onClose);
  useEffect(() => { callback.current = onClose; }, [onClose]);
  useEffect(() => () => clearTimeout(timer.current), []);
  const finish = useCallback(() => {
    if (!requested.current || completed.current) return;
    completed.current = true;
    clearTimeout(timer.current);
    callback.current();
  }, []);
  const requestClose = useCallback(() => {
    if (requested.current) return;
    requested.current = true;
    if (window.matchMedia?.("(prefers-reduced-motion: reduce)").matches) { finish(); return; }
    setClosing(true);
    timer.current = setTimeout(finish, 240);
  }, [finish]);
  const onAnimationEnd = useCallback((event: AnimationEvent<HTMLElement>) => {
    if (event.target === event.currentTarget && (event.animationName === "workspace-exit" || event.animationName === "dialog-exit")) finish();
  }, [finish]);
  return { closing, requestClose, onAnimationEnd };
}

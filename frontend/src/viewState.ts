import { useCallback, useEffect, useMemo, useSyncExternalStore } from "react";
import type { Dispatch, SetStateAction } from "react";

let prefix = "sentinel-view-v1:";
// Demo sessions get their own preferences; live preferences are never erased.
export function setViewNamespace(session?: string) {
  prefix=session ? `sentinel-demo-${session}:` : "sentinel-view-v1:";
  memory.clear();
}
const listeners = new Set<() => void>();
const memory = new Map<string, string>();

// A network reset keeps display preferences, but drops saved device selections
// and drafts that refer to the erased network. The caller reloads afterward.
export function clearNetworkViewState() {
  const networkKeys = ["identity.", "learning.", "analysis.", "explanation.", "observations.", "review.", "app.device", "app.search.", "alerts.false.selected", "alerts.false.device", "alerts.false.paging", "map.destinations.", "map.coverage."];
  try {
    for (const key of Object.keys(localStorage)) {
      if (key.startsWith(prefix) && networkKeys.some(part => key.slice(prefix.length).startsWith(part))) localStorage.removeItem(key);
    }
    localStorage.setItem(prefix + "app.page", JSON.stringify("Dashboard"));
    localStorage.setItem(prefix + "dashboard.anchor", JSON.stringify("now"));
    for (const key of Object.keys(sessionStorage)) if (key.startsWith(prefix + "scroll.")) sessionStorage.removeItem(key);
  } catch { /* Reload still discards in-memory network responses. */ }
  memory.clear();
}
function subscribe(listener: () => void) {
  listeners.add(listener);
  window.addEventListener("storage", listener);
  return () => { listeners.delete(listener); window.removeEventListener("storage", listener); };
}
function read(key: string) { if (memory.has(key)) return memory.get(key)!; try { return localStorage.getItem(prefix + key); } catch { return null; } }
function compatible(value: unknown, fallback: unknown): boolean {
  if (fallback === null) return true;
  if (Array.isArray(fallback)) return Array.isArray(value);
  if (typeof fallback === "object") return value !== null && typeof value === "object" && Object.entries(fallback).every(([k, v]) => compatible((value as Record<string, unknown>)[k], v));
  return typeof value === typeof fallback;
}
function decode<T>(raw: string | null, fallback: T): T {
  try { const value: unknown = JSON.parse(raw || "null"); return compatible(value, fallback) ? value as T : fallback; } catch { return fallback; }
}

export function readViewSetting<T>(key: string, fallback: T): T { return decode(read(key), fallback); }

// Persist choices, not loading/error flags. Storage failure leaves a working UI.
export function useViewState<T>(key: string, fallback: T): [T, Dispatch<SetStateAction<T>>] {
  const raw = useSyncExternalStore(subscribe, () => read(key), () => null);
  const fallbackRaw = JSON.stringify(fallback);
  const value = useMemo(() => decode<T>(raw, JSON.parse(fallbackRaw)), [raw, fallbackRaw]);
  const setValue = useCallback<Dispatch<SetStateAction<T>>>(next => {
    const current = decode<T>(read(key), JSON.parse(fallbackRaw));
    const value = typeof next === "function" ? (next as (previous: T) => T)(current) : next;
    try { localStorage.setItem(prefix + key, JSON.stringify(value)); memory.delete(key); } catch { memory.set(key, JSON.stringify(value)); }
    listeners.forEach(listener => listener());
  }, [key, fallbackRaw]);
  return [value, setValue];
}

// Restore scroll after asynchronous panels mount. Deliberate input ends restoration.
export function useViewRestoration(view: string) {
  useEffect(() => {
    const key = prefix + "scroll." + view;
    let stored: { window?: number; regions?: Record<string, { top: number; left: number }> } = {};
    try { stored = JSON.parse(sessionStorage.getItem(key) || "{}"); } catch { /* Fresh view */ }
    let restoring = true;
    const save = () => {
      if (restoring) return;
      const regions: Record<string, { top: number; left: number }> = {};
      document.querySelectorAll<HTMLElement>("[data-view-scroll], .table-wrap, dialog:not(.workspace-access-dialog)").forEach((element, index) => { regions[element.dataset.viewScroll || `region-${index}`] = { top: element.scrollTop, left: element.scrollLeft }; });
      try { sessionStorage.setItem(key, JSON.stringify({ window: window.scrollY, regions })); } catch { /* Storage disabled */ }
    };
    const restore = () => {
      if (!restoring) return;
      window.scrollTo(0, Number.isFinite(stored.window) ? stored.window! : 0);
      document.querySelectorAll<HTMLElement>("[data-view-scroll], .table-wrap, dialog:not(.workspace-access-dialog)").forEach((element, index) => { const position = stored.regions?.[element.dataset.viewScroll || `region-${index}`]; element.scrollTop = position?.top || 0; element.scrollLeft = position?.left || 0; });
    };
    const finish = () => { restoring = false; observer.disconnect(); save(); };
    const observer = new MutationObserver(restore);
    observer.observe(document.body, { childList: true, subtree: true });
    const frame = requestAnimationFrame(restore);
    const timer = window.setTimeout(finish, 2500);
    document.addEventListener("scroll", save, true);
    window.addEventListener("pagehide", save);
    window.addEventListener("wheel", finish, { once: true, passive: true });
    window.addEventListener("pointerdown", finish, { once: true, passive: true });
    window.addEventListener("keydown", finish, { once: true });
    return () => {
      observer.disconnect(); cancelAnimationFrame(frame); window.clearTimeout(timer);
      document.removeEventListener("scroll", save, true); window.removeEventListener("pagehide", save);
      window.removeEventListener("wheel", finish); window.removeEventListener("pointerdown", finish);
      window.removeEventListener("keydown", finish);
    };
  }, [view]);
}

// One clock for mounted live views. Each request group runs serially, so a slow
// response is allowed to finish rather than being aborted by the next tick.
const subscribers = new Set<(force?: boolean) => void>();
let timer: number | undefined;
function tick(force = false) {
  if (document.visibilityState === "hidden") return;
  subscribers.forEach(run => run(force));
}
const refreshNow = () => tick(true);
export function notifyLiveUpdate() { window.dispatchEvent(new Event("sentinel-live-update")); }
export function startLiveUpdates(load: () => Promise<unknown>, signal: AbortSignal) {
  if (signal.aborted) return () => {};
  let running = false;
  let stopped = false;
  let queued = false;
  const run = async (force = false) => {
    if (stopped || signal.aborted) return;
    if (running) { if (force) queued = true; return; }
    running = true;
    try { await load(); } catch { /* Each view owns its error presentation. */ }
    finally { running = false; if (queued) { queued = false; void run(true); } }
  };
  if (!subscribers.size) {
    timer = window.setInterval(() => tick(), 1000);
    document.addEventListener("visibilitychange", refreshNow);
    window.addEventListener("focus", refreshNow);
    window.addEventListener("sentinel-live-update", refreshNow);
  }
  subscribers.add(run);
  void run();
  const stop = () => {
    stopped = true; subscribers.delete(run);
    signal.removeEventListener("abort", stop);
    if (!subscribers.size) {
      window.clearInterval(timer); timer = undefined;
      document.removeEventListener("visibilitychange", refreshNow);
      window.removeEventListener("focus", refreshNow);
      window.removeEventListener("sentinel-live-update", refreshNow);
    }
  };
  signal.addEventListener("abort", stop, { once: true });
  return stop;
}

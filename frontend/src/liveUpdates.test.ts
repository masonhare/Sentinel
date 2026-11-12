import {afterEach,expect,it,vi} from "vitest";
import {notifyLiveUpdate,startLiveUpdates} from "./liveUpdates";
const controllers:AbortController[]=[];
const controller=()=>{const value=new AbortController();controllers.push(value);return value;};
afterEach(()=>{controllers.splice(0).forEach(c=>c.abort());vi.useRealTimers();vi.restoreAllMocks();});

it("updates all mounted views automatically using one clock and stops after unmount",async()=>{
 vi.useFakeTimers();const a=controller(),b=controller();const loadA=vi.fn().mockResolvedValue(null),loadB=vi.fn().mockResolvedValue(null);
 startLiveUpdates(loadA,a.signal);startLiveUpdates(loadB,b.signal);
 await vi.advanceTimersByTimeAsync(1000);expect(loadA).toHaveBeenCalledTimes(2);expect(loadB).toHaveBeenCalledTimes(2);expect(vi.getTimerCount()).toBe(1);
 a.abort();await vi.advanceTimersByTimeAsync(1000);expect(loadA).toHaveBeenCalledTimes(2);expect(loadB).toHaveBeenCalledTimes(3);
 b.abort();expect(vi.getTimerCount()).toBe(0);
});
it("lets slow requests finish without overlaps or cancellation",async()=>{
 vi.useFakeTimers();let finish!:()=>void;const c=controller();const load=vi.fn().mockImplementationOnce(()=>new Promise<void>(resolve=>{finish=resolve})).mockResolvedValue(null);
 startLiveUpdates(load,c.signal);await vi.advanceTimersByTimeAsync(5000);expect(load).toHaveBeenCalledTimes(1);expect(c.signal.aborted).toBe(false);
 finish();await vi.advanceTimersByTimeAsync(1000);expect(load).toHaveBeenCalledTimes(2);
});
it("queues a mutation update behind an in-flight read without waiting for another tick",async()=>{
 vi.useFakeTimers();let finish!:()=>void;const c=controller();const load=vi.fn().mockImplementationOnce(()=>new Promise<void>(resolve=>{finish=resolve})).mockResolvedValue(null);
 startLiveUpdates(load,c.signal);notifyLiveUpdate();expect(load).toHaveBeenCalledTimes(1);
 finish();await Promise.resolve();await Promise.resolve();expect(load).toHaveBeenCalledTimes(2);
});
it("updates immediately after a mutation and reconnects when the tab becomes visible",async()=>{
 vi.useFakeTimers();const c=controller();const load=vi.fn().mockResolvedValue(null);startLiveUpdates(load,c.signal);await Promise.resolve();
 notifyLiveUpdate();await Promise.resolve();expect(load).toHaveBeenCalledTimes(2);
 vi.spyOn(document,"visibilityState","get").mockReturnValue("hidden");await vi.advanceTimersByTimeAsync(3000);expect(load).toHaveBeenCalledTimes(2);
 vi.spyOn(document,"visibilityState","get").mockReturnValue("visible");document.dispatchEvent(new Event("visibilitychange"));await Promise.resolve();expect(load).toHaveBeenCalledTimes(3);
});

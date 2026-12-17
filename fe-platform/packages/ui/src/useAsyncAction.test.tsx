import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { useAsyncAction } from "./useAsyncAction";

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

describe("useAsyncAction", () => {
  it("starts idle", () => {
    const { result } = renderHook(() => useAsyncAction());
    expect(result.current).toMatchObject({
      status: "idle",
      isRunning: false,
      error: null,
    });
  });

  it("is running during the task and returns its value", async () => {
    const gate = deferred<number>();
    const { result } = renderHook(() => useAsyncAction());
    let pending!: Promise<unknown>;
    act(() => {
      pending = result.current.run(() => gate.promise);
    });
    expect(result.current.status).toBe("running");
    expect(result.current.isRunning).toBe(true);
    await act(async () => {
      gate.resolve(7);
      expect(await pending).toEqual({ ok: true, value: 7 });
    });
    expect(result.current.status).toBe("idle");
  });

  it("runs the task once when called twice (INV-3)", async () => {
    const gate = deferred<void>();
    const task = vi.fn(() => gate.promise);
    const { result } = renderHook(() => useAsyncAction());
    let first!: Promise<unknown>;
    let second!: Promise<unknown>;
    act(() => {
      first = result.current.run(task);
      second = result.current.run(task);
    });
    await act(async () => {
      expect(await second).toEqual({ ok: false });
      gate.resolve();
      expect(await first).toEqual({ ok: true, value: undefined });
    });
    expect(task).toHaveBeenCalledTimes(1);
  });

  it("reports a thrown task as status error with a fixed code, then recovers", async () => {
    const { result } = renderHook(() => useAsyncAction());
    await act(async () => {
      expect(
        await result.current.run(async () => {
          throw new Error("backend said: secret detail");
        }),
      ).toEqual({ ok: false });
    });
    expect(result.current).toMatchObject({
      status: "error",
      error: "unexpected",
    });
    act(() => result.current.reset());
    expect(result.current).toMatchObject({ status: "idle", error: null });
    await act(async () => {
      expect(await result.current.run(async () => "ok")).toEqual({
        ok: true,
        value: "ok",
      });
    });
    expect(result.current.status).toBe("idle");
  });

  it("does not reset while a task is running", () => {
    const gate = deferred<void>();
    const { result } = renderHook(() => useAsyncAction());
    act(() => {
      void result.current.run(() => gate.promise);
    });
    act(() => result.current.reset());
    expect(result.current.status).toBe("running");
  });

  it("returns the result without a state update after unmount", async () => {
    const gate = deferred<string>();
    const { result, unmount } = renderHook(() => useAsyncAction());
    let pending!: Promise<unknown>;
    act(() => {
      pending = result.current.run(() => gate.promise);
    });
    unmount();
    gate.resolve("late");
    expect(await pending).toEqual({ ok: true, value: "late" });
  });
});

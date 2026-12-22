import { act, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AsyncActionProvider } from "./AsyncActionProvider";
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

const logged = vi.spyOn(console, "error");

beforeEach(() => {
  logged.mockReset();
  logged.mockImplementation(() => {});
});
afterEach(() => logged.mockReset());

function under(onError: (error: unknown) => void) {
  return ({ children }: { children: ReactNode }) => (
    <AsyncActionProvider onError={onError}>{children}</AsyncActionProvider>
  );
}

function throwing(error: unknown) {
  return async () => {
    throw error;
  };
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

  it("logs a thrown task and calls the provider's onError once, keeping the result", async () => {
    const onError = vi.fn();
    const failure = new Error("fetch failed");
    const { result } = renderHook(() => useAsyncAction(), {
      wrapper: under(onError),
    });
    await act(async () => {
      expect(await result.current.run(throwing(failure))).toEqual({
        ok: false,
      });
    });
    expect(onError).toHaveBeenCalledTimes(1);
    expect(onError).toHaveBeenCalledWith(failure);
    expect(logged).toHaveBeenCalledTimes(1);
    expect(logged).toHaveBeenCalledWith("useAsyncAction: task threw", failure);
  });

  it("logs a thrown task without a provider", async () => {
    const failure = new Error("fetch failed");
    const { result } = renderHook(() => useAsyncAction());
    await act(async () => {
      await result.current.run(throwing(failure));
    });
    expect(logged).toHaveBeenCalledWith("useAsyncAction: task threw", failure);
  });

  it.each(["NEXT_REDIRECT;push;/login;307;", "NEXT_HTTP_ERROR_FALLBACK;404"])(
    "does not report the Next.js control-flow error %s",
    async (digest) => {
      const onError = vi.fn();
      const { result } = renderHook(() => useAsyncAction(), {
        wrapper: under(onError),
      });
      await act(async () => {
        expect(
          await result.current.run(
            throwing(Object.assign(new Error("next"), { digest })),
          ),
        ).toEqual({ ok: false });
      });
      expect(onError).not.toHaveBeenCalled();
      expect(logged).not.toHaveBeenCalled();
    },
  );

  it("does not call onError for a success or an ignored second run", async () => {
    const onError = vi.fn();
    const gate = deferred<void>();
    const { result } = renderHook(() => useAsyncAction(), {
      wrapper: under(onError),
    });
    await act(async () => {
      const first = result.current.run(() => gate.promise);
      await result.current.run(() => gate.promise);
      gate.resolve();
      await first;
    });
    expect(onError).not.toHaveBeenCalled();
  });
});

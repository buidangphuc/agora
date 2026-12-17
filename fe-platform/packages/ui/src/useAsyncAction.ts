"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";

export type ActionStatus = "idle" | "running" | "error";

export type ActionResult<T> = { ok: true; value: T } | { ok: false };

export type AsyncAction = {
  status: ActionStatus;
  isRunning: boolean;
  error: string | null;
  run: <T>(task: () => Promise<T>) => Promise<ActionResult<T>>;
  reset: () => void;
};

/** Tracks one async action (a server action call) as a single status: idle, running or error. A second run while one is in flight is ignored, so a double click cannot submit twice. */
export function useAsyncAction(): AsyncAction {
  const [state, setState] = useState<{
    status: ActionStatus;
    error: string | null;
  }>({ status: "idle", error: null });
  const locked = useRef(false);
  const mounted = useRef(true);

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  const run = useCallback(
    async <T>(task: () => Promise<T>): Promise<ActionResult<T>> => {
      if (locked.current) return { ok: false };
      locked.current = true;
      setState({ status: "running", error: null });
      try {
        const value = await task();
        if (mounted.current) setState({ status: "idle", error: null });
        return { ok: true, value };
      } catch {
        if (mounted.current) setState({ status: "error", error: "unexpected" });
        return { ok: false };
      } finally {
        locked.current = false;
      }
    },
    [],
  );

  const reset = useCallback(() => {
    if (!locked.current) setState({ status: "idle", error: null });
  }, []);

  return useMemo(
    () => ({ ...state, isRunning: state.status === "running", run, reset }),
    [state, run, reset],
  );
}

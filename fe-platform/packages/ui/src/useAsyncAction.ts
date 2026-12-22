"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useAsyncActionErrorHandler } from "./AsyncActionProvider";

export type ActionStatus = "idle" | "running" | "error";

export type ActionResult<T> = { ok: true; value: T } | { ok: false };

export type AsyncAction = {
  status: ActionStatus;
  isRunning: boolean;
  error: string | null;
  run: <T>(task: () => Promise<T>) => Promise<ActionResult<T>>;
  reset: () => void;
};

function isNextControlFlow(error: unknown): boolean {
  return (
    typeof error === "object" &&
    error !== null &&
    "digest" in error &&
    typeof error.digest === "string" &&
    /^NEXT_(?:REDIRECT|HTTP_ERROR_FALLBACK);/.test(error.digest)
  );
}

/** Tracks one async action (a server action call) as a single status: idle, running or error. A second run while one is in flight is ignored, so a double click cannot submit twice. A thrown task is logged and passed to the `onError` of `AsyncActionProvider`, except for a Next.js redirect or not-found. */
export function useAsyncAction(): AsyncAction {
  const [state, setState] = useState<{
    status: ActionStatus;
    error: string | null;
  }>({ status: "idle", error: null });
  const locked = useRef(false);
  const mounted = useRef(true);
  const onError = useAsyncActionErrorHandler();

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
      } catch (error) {
        if (mounted.current) setState({ status: "error", error: "unexpected" });
        if (!isNextControlFlow(error)) {
          console.error("useAsyncAction: task threw", error);
          onError?.(error);
        }
        return { ok: false };
      } finally {
        locked.current = false;
      }
    },
    [onError],
  );

  const reset = useCallback(() => {
    if (!locked.current) setState({ status: "idle", error: null });
  }, []);

  return useMemo(
    () => ({ ...state, isRunning: state.status === "running", run, reset }),
    [state, run, reset],
  );
}

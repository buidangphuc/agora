"use client";

import { unstable_rethrow } from "next/navigation";

import { useCallback, useEffect, useState } from "react";

import { type HeldDisputeResult, findDisputeOfHoldAction } from "./actions";

export function useHeldDispute(
  orderId: string,
  returnId: string,
  open: boolean,
) {
  const [attempt, setAttempt] = useState(0);
  const [result, setResult] = useState<HeldDisputeResult | null>(null);

  useEffect(() => {
    setResult(null);
    if (!open) return;
    let dropped = false;
    async function read(_attempt: number) {
      const answer = await findDisputeOfHoldAction(orderId, returnId).catch(
        (thrown): HeldDisputeResult => {
          unstable_rethrow(thrown);
          return { status: "unknown" };
        },
      );
      if (!dropped) setResult(answer);
    }
    read(attempt);
    return () => {
      dropped = true;
    };
  }, [orderId, returnId, open, attempt]);

  const again = useCallback(() => setAttempt((n) => n + 1), []);

  return { result, again };
}

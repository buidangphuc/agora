"use client";

import { unstable_rethrow } from "next/navigation";

import { useCallback, useEffect, useRef, useState } from "react";

import { type QuoteResult, quoteUndoAction } from "./actions";

export const QUOTE_DELAY_MS = 400;

export function useQuote(
  orderId: string,
  ask: { returnId: string } | { goods: number; shipping: number } | null,
) {
  const [attempt, setAttempt] = useState(0);
  const [answer, setAnswer] = useState<{
    key: string;
    result: QuoteResult;
  } | null>(null);
  const asked = useRef(false);
  const what = ask === null ? null : JSON.stringify(ask);
  const key = what === null ? null : `${attempt}:${orderId}:${what}`;

  useEffect(() => {
    if (key === null || what === null) {
      asked.current = false;
      return;
    }
    let dropped = false;
    const timer = setTimeout(
      async () => {
        asked.current = true;
        const result = await quoteUndoAction({
          orderId,
          ...JSON.parse(what),
        }).catch((thrown): QuoteResult => {
          unstable_rethrow(thrown);
          return { status: "unavailable" };
        });
        if (!dropped) setAnswer({ key, result });
      },
      asked.current ? QUOTE_DELAY_MS : 0,
    );
    return () => {
      dropped = true;
      clearTimeout(timer);
    };
  }, [key, what, orderId]);

  const again = useCallback(() => {
    asked.current = false;
    setAttempt((n) => n + 1);
  }, []);

  return {
    result: answer !== null && answer.key === key ? answer.result : null,
    again,
  };
}

"use client";

import { unstable_rethrow } from "next/navigation";

import { useEffect, useState } from "react";

import type { QuoteAsk, QuoteResult } from "@/lib/gateway/undos";

import { quoteUndoAction } from "./undoActions";

const UNAVAILABLE: QuoteResult = { status: "unavailable" };

export function useQuote(ask: QuoteAsk | null, delay: number) {
  const [round, setRound] = useState(0);
  const key = ask ? JSON.stringify([round, ask]) : "";
  const [answer, setAnswer] = useState<{
    key: string;
    result: QuoteResult;
  } | null>(null);

  useEffect(() => {
    if (!key) {
      setAnswer(null);
      return;
    }
    let live = true;
    const [, asked] = JSON.parse(key) as [number, QuoteAsk];
    const timer = setTimeout(() => {
      quoteUndoAction(asked)
        .catch((thrown) => {
          unstable_rethrow(thrown);
          return UNAVAILABLE;
        })
        .then((result) => {
          if (live) setAnswer({ key, result });
        });
    }, delay);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [key, delay]);

  return {
    result: answer && answer.key === key ? answer.result : null,
    askAgain: () => setRound((r) => r + 1),
  };
}

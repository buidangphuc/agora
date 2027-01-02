"use client";

import { unstable_rethrow } from "next/navigation";

import type { QuoteResult } from "@/lib/gateway/undos";
import { useAsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import {
  ConfirmDialog,
  type ConfirmResult,
} from "@fe-platform/ui/adapters/ConfirmDialog";
import { RefundQuote } from "@fe-platform/ui/adapters/RefundQuote";
import React, { useCallback, useEffect, useState } from "react";

import { quoteUndoAction } from "./actions";

export function RefundConfirmDialog({
  orderId,
  returnId,
  title,
  consequence,
  confirmText,
  onClose,
  onConfirm,
}: {
  orderId: string;
  returnId: string;
  title: string;
  consequence: string;
  confirmText: string;
  onClose: () => void;
  onConfirm: () => Promise<ConfirmResult>;
}) {
  const [result, setResult] = useState<QuoteResult | null>(null);
  const { run } = useAsyncAction();

  const ask = useCallback(() => {
    setResult(null);
    void run(() =>
      quoteUndoAction({ orderId, returnId }).catch((thrown): QuoteResult => {
        unstable_rethrow(thrown);
        return {
          status: "unavailable",
        };
      }),
    ).then((ran) => {
      if (ran.ok) setResult(ran.value);
    });
  }, [orderId, returnId, run]);

  useEffect(() => {
    ask();
  }, [ask]);

  return (
    <ConfirmDialog
      isOpen
      onClose={onClose}
      title={title}
      consequence={consequence}
      confirmText={confirmText}
      disabled={result?.status !== "ok"}
      onConfirm={onConfirm}
    >
      <div className="space-y-2 text-sm text-text-secondary" aria-live="polite">
        {result === null && <p>Đang tính số tiền hoàn…</p>}
        {result?.status === "ok" && (
          <RefundQuote reader="seller" quote={result.quote} />
        )}
        {result?.status === "refused" && <p>{result.error}</p>}
        {result?.status === "unavailable" && (
          <>
            <p>Chưa tính được số tiền hoàn.</p>
            <Button variant="outline" size="sm" onClick={ask}>
              Thử lại
            </Button>
          </>
        )}
      </div>
    </ConfirmDialog>
  );
}

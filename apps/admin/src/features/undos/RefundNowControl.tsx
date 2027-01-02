"use client";

import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { RefundQuote } from "@fe-platform/ui/adapters/RefundQuote";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState } from "react";

import { decideReturnAction } from "@/features/orders/actions";

import { QuoteNotice } from "./QuoteNotice";
import { useQuote } from "./useQuote";

export function RefundNowControl({
  orderId,
  returnId,
  label,
}: {
  orderId: string;
  returnId: string;
  label: string;
}) {
  const [open, setOpen] = useState(false);
  const toast = useToast();
  const { result, again } = useQuote(orderId, open ? { returnId } : null);
  const quote = result?.status === "ok" ? result.quote : null;

  return (
    <>
      <Button
        type="button"
        variant="secondary"
        onClick={() => {
          again();
          setOpen(true);
        }}
        data-testid="undo-action-refund-now"
      >
        {label}
      </Button>
      <ConfirmDialog
        isOpen={open}
        onClose={() => setOpen(false)}
        title={label}
        consequence="Chấp nhận hoàn cho yêu cầu này. Không thể hoàn tác."
        confirmText="Xác nhận hoàn tiền"
        disabled={quote === null}
        onConfirm={async () => {
          const res = await decideReturnAction(returnId, "refund");
          if (!res.ok) {
            toast.error(res.error);
            again();
          }
          return res;
        }}
      >
        {quote ? (
          <RefundQuote quote={quote} />
        ) : (
          <QuoteNotice result={result} onRetry={again} />
        )}
      </ConfirmDialog>
    </>
  );
}

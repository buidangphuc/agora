"use client";

import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { RefundQuote } from "@fe-platform/ui/adapters/RefundQuote";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState } from "react";

import { decideReturnAction } from "@/features/orders/actions";

import { QuoteNotice } from "./QuoteNotice";
import { useQuote } from "./useQuote";

export function ApproveControl({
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

  return (
    <>
      <Button
        type="button"
        variant="secondary"
        onClick={() => {
          again();
          setOpen(true);
        }}
        data-testid="undo-action-approve"
      >
        {label}
      </Button>
      <ConfirmDialog
        isOpen={open}
        onClose={() => setOpen(false)}
        title={label}
        consequence="Người mua được hoàn theo yêu cầu này."
        confirmText="Xác nhận duyệt"
        disabled={result?.status !== "ok"}
        onConfirm={async () => {
          const res = await decideReturnAction(returnId, "approve");
          if (!res.ok) {
            toast.error(res.error);
            again();
          }
          return res;
        }}
      >
        {result?.status === "ok" ? (
          <RefundQuote quote={result.quote} />
        ) : (
          <QuoteNotice result={result} onRetry={again} />
        )}
      </ConfirmDialog>
    </>
  );
}

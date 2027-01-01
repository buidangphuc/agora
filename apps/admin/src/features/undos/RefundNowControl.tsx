"use client";

import { formatMoney, formatParts } from "@fe-platform/contract/views/money";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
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
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();
  const { result, again } = useQuote(orderId, open ? { returnId } : null);
  const quote = result?.status === "ok" ? result.quote : null;

  function show() {
    setError("");
    again();
    setOpen(true);
  }

  function close() {
    if (!pending) setOpen(false);
  }

  async function confirm() {
    if (pending || quote === null) return;
    setError("");
    const ran = await run(() => decideReturnAction(returnId, "refund"));
    if (!ran.ok) return;
    if (!ran.value.ok) {
      setError(ran.value.error);
      toast.error(ran.value.error);
      again();
      return;
    }
    setOpen(false);
  }

  return (
    <>
      <Button
        type="button"
        variant="secondary"
        onClick={show}
        data-testid="undo-action-refund-now"
      >
        {label}
      </Button>
      {open ? (
        <Modal
          isOpen
          onClose={close}
          title={label}
          description="Chấp nhận hoàn cho yêu cầu này. Không thể hoàn tác."
          footer={
            <>
              <Button variant="outline" onClick={close} disabled={pending}>
                Quay lại
              </Button>
              <Button
                onClick={confirm}
                isLoading={pending}
                disabled={pending || quote === null}
              >
                Xác nhận hoàn tiền
              </Button>
            </>
          }
        >
          <div className="space-y-3">
            {quote ? (
              <p>
                {quote.cash
                  ? `Người bán sẽ trả ${formatMoney(quote.money)} tiền mặt cho người mua. Agora không chuyển khoản tiền này.`
                  : `Hoàn ${formatParts(quote.money, quote.xu)} cho người mua. Ví của người bán bị trừ khi khoản hoàn được ghi sổ.`}
              </p>
            ) : (
              <QuoteNotice result={result} onRetry={again} />
            )}
            {quote?.cash && quote.xu > 0 ? (
              <p>Người mua nhận lại {formatParts(0, quote.xu)}.</p>
            ) : null}
            {error ? <Alert type="error" description={error} /> : null}
          </div>
        </Modal>
      ) : null}
    </>
  );
}

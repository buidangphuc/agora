"use client";

import { UndoChannel } from "@fe-platform/contract/platform/order/v1/order_pb";
import type { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { fill } from "@fe-platform/contract/views/fill";
import { labelOf } from "@fe-platform/contract/views/labels";
import { formatParts, formatXu } from "@fe-platform/contract/views/money";
import { chargeText } from "@fe-platform/contract/views/undos";
import type { AsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { Select } from "@fe-platform/ui/adapters/Select";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import React, { useState } from "react";

import type { ViewQuote } from "@/lib/gateway/undos";

import { QuoteFailure } from "./QuoteFailure";
import { cancelOrderAction } from "./actions";
import { CANCEL_REASONS } from "./domain/cancelReasons";
import { useQuote } from "./useQuote";

function comingBack(quote: ViewQuote, method: PaymentMethod): string {
  if (quote.channel === UndoChannel.NONE) {
    const charge = chargeText(quote.channel, method);
    if (quote.xu === 0) return charge;
    const xu = fill(labelOf("undoFact", "XU_COMING"), {
      xu: formatXu(quote.xu),
    }).text;
    return `${charge} ${xu}`;
  }
  return quote.money > 0 || quote.xu > 0
    ? `Bạn nhận lại ${formatParts(quote.money, quote.xu)}.`
    : "";
}

export function CancelDialog({
  isOpen,
  onClose,
  orderId,
  method,
  action,
}: {
  isOpen: boolean;
  onClose: () => void;
  orderId: string;
  method: PaymentMethod;
  action: AsyncAction;
}) {
  const toast = useToast();
  const [reason, setReason] = useState(CANCEL_REASONS[0].value);
  const [failure, setFailure] = useState("");
  const [wasOpen, setWasOpen] = useState(isOpen);
  const { result, askAgain } = useQuote(
    isOpen ? { orderId, ask: "cancel" } : null,
    0,
  );
  const quote = result?.status === "ok" ? result.quote : null;
  const back = quote ? comingBack(quote, method) : "";
  const pending = action.isRunning;
  const repeated = result?.status === "refused" && result.error === failure;

  if (wasOpen !== isOpen) {
    setWasOpen(isOpen);
    if (isOpen) {
      setReason(CANCEL_REASONS[0].value);
      setFailure("");
    }
  }

  function close() {
    if (!pending) onClose();
  }

  function confirm() {
    if (pending || !quote) return;
    setFailure("");
    void action.run(async () => {
      const res = await cancelOrderAction(orderId, reason);
      if (res.ok) {
        toast.success("Đã hủy đơn hàng thành công.");
        onClose();
      } else {
        setFailure(res.error);
        toast.error(res.error);
        askAgain();
      }
    });
  }

  return (
    <Modal
      isOpen={isOpen}
      onClose={close}
      size="sm"
      title="Hủy đơn hàng"
      description="Vui lòng chọn lý do hủy."
      footer={
        <>
          <Button variant="outline" disabled={pending} onClick={close}>
            Không hủy
          </Button>
          <Button
            variant="danger"
            data-testid="cancel-confirm"
            isLoading={pending}
            disabled={!quote}
            onClick={confirm}
          >
            Xác nhận hủy đơn
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div aria-live="polite" className="text-sm text-text-primary">
          {isOpen && !result && <p>Đang tính số tiền hoàn…</p>}
          {back && <p>{back}</p>}
        </div>
        {result?.status === "refused" && (
          <p role="alert" className="text-sm text-text-primary">
            {result.error}
          </p>
        )}
        {result?.status === "unavailable" && (
          <QuoteFailure onRetry={askAgain} />
        )}
        {failure && !repeated && (
          <p role="alert" className="text-sm text-text-primary">
            {failure}
          </p>
        )}
        <Select
          label="Lý do hủy đơn"
          value={reason}
          disabled={pending}
          options={CANCEL_REASONS.map(({ value, label }) => ({ value, label }))}
          onChange={(e) => setReason(e.target.value)}
        />
      </div>
    </Modal>
  );
}

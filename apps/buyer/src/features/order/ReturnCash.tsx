"use client";

import { useAsyncAction } from "@fe-platform/ui";
import React, { useState } from "react";

import type { ViewOrderReturn } from "@/lib/gateway/orders";
import { UndoMoneyState } from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  BUYER_CASH_TEXT,
  getCashText,
} from "@fe-platform/contract/views/orders";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { confirmCashReceivedAction } from "./actions";

const OPEN_CASH: readonly UndoMoneyState[] = [
  UndoMoneyState.SELLER_OWES,
  UndoMoneyState.SELLER_SAYS_PAID,
  UndoMoneyState.SELLER_OWES_RULED,
];

export function ReturnCash({
  ret,
  onConfirmed,
}: {
  ret: ViewOrderReturn;
  onConfirmed: (ret: ViewOrderReturn) => void;
}) {
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const { isRunning: pending, run } = useAsyncAction();
  const text = getCashText(BUYER_CASH_TEXT, ret.moneyState, ret.cashPart);
  if (text === "") return null;

  async function confirm() {
    if (pending) return;
    const ran = await run(() => confirmCashReceivedAction(ret.orderId, ret.id));
    if (!ran.ok) return;
    const res = ran.value;
    setOpen(false);
    if (!res.ok) {
      toast.error(res.error);
      return;
    }
    toast.success("Đã xác nhận bạn đã nhận tiền.");
    if (res.data) onConfirmed(res.data);
  }

  return (
    <>
      <p
        data-testid="return-cash-state"
        className="text-sm text-text-secondary"
      >
        {text}
      </p>
      {OPEN_CASH.includes(ret.moneyState) && (
        <Button
          data-testid="return-cash-received"
          fullWidth="mobile"
          onClick={() => setOpen(true)}
        >
          Đã nhận tiền
        </Button>
      )}
      <Modal
        isOpen={open}
        onClose={() => !pending && setOpen(false)}
        size="sm"
        title="Xác nhận đã nhận tiền?"
        description={`Chỉ xác nhận khi bạn đã nhận đủ ${ret.cashPart.toLocaleString("vi-VN")}₫.`}
        footer={
          <>
            <Button
              variant="outline"
              disabled={pending}
              onClick={() => setOpen(false)}
            >
              Huỷ
            </Button>
            <Button
              data-testid="return-cash-received-confirm"
              isLoading={pending}
              onClick={confirm}
            >
              Xác nhận đã nhận
            </Button>
          </>
        }
      >
        <p className="text-sm text-text-secondary">
          Thao tác này không thể hoàn tác.
        </p>
      </Modal>
    </>
  );
}

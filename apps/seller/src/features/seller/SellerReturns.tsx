"use client";

import type { ActionResult } from "@/lib/action-result";
import type { UndoList } from "@/lib/gateway/undos";
import {
  UndoAction,
  UndoStage,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import type { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { formatMoney } from "@fe-platform/contract/views/money";
import { isKnownStage } from "@fe-platform/contract/views/undos";
import type { ViewUndo } from "@fe-platform/contract/views/undos";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { UndoCard } from "@fe-platform/ui/adapters/UndoCard";
import React, { useState } from "react";

import { GoodsBackDialog } from "./GoodsBackDialog";
import { RefundConfirmDialog } from "./RefundConfirmDialog";
import { RejectReturnDialog } from "./RejectReturnDialog";
import {
  approveReturnAction,
  recordGoodsBackAction,
  refundReturnAction,
  rejectReturnAction,
  reportCashPaidAction,
} from "./actions";

const ACTS = [
  {
    action: UndoAction.APPROVE,
    testId: "undo-action-approve",
    label: "APPROVE",
  },
  { action: UndoAction.REJECT, testId: "undo-action-reject", label: "REJECT" },
  {
    action: UndoAction.REFUND_NOW,
    testId: "undo-action-refund",
    label: "REFUND_NOW",
  },
  {
    action: UndoAction.REPORT_CASH_PAID,
    testId: "undo-action-cash-paid",
    label: "REPORT_CASH_PAID",
  },
  {
    action: UndoAction.RECORD_GOODS_BACK,
    testId: "undo-action-goods-back",
    label: "RECORD_GOODS_BACK",
  },
] as const;

type Asking = { action: UndoAction; undo: ViewUndo };

export function SellerReturns({
  orderId,
  method,
  list,
}: {
  orderId: string;
  method: PaymentMethod;
  list: UndoList;
}) {
  const toast = useToast();
  const { isRunning: pending, run } = useAsyncAction();
  const [busyKey, setBusyKey] = useState("");
  const [asking, setAsking] = useState<Asking | null>(null);
  const [goodsBackError, setGoodsBackError] = useState("");

  async function act(
    key: string,
    success: string,
    call: () => Promise<ActionResult<unknown>>,
  ) {
    if (pending) return;
    setBusyKey(key);
    const ran = await run(call);
    if (!ran.ok) return;
    setBusyKey("");
    setAsking(null);
    if (ran.value.ok) toast.success(success);
    else toast.error(ran.value.error);
  }

  function press(action: UndoAction, undo: ViewUndo) {
    if (action === UndoAction.APPROVE) {
      void act(undo.key, "Đã duyệt yêu cầu.", () =>
        approveReturnAction(undo.returnId, orderId),
      );
    } else {
      setGoodsBackError("");
      setAsking({ action, undo });
    }
  }

  async function sayGoodsBack(
    undo: ViewUndo,
    lines: { orderItemId: string; quantity: number }[],
  ) {
    if (pending) return;
    setBusyKey(undo.key);
    setGoodsBackError("");
    const ran = await run(() =>
      recordGoodsBackAction(undo.returnId, orderId, lines).catch(() => ({
        ok: false as const,
        error: "Chưa nhận được kết quả. Vui lòng thử lại.",
      })),
    );
    if (!ran.ok) return;
    setBusyKey("");
    if (ran.value.ok) {
      setAsking(null);
      toast.success("Đã ghi nhận số lượng bán lại.");
    } else {
      setGoodsBackError(ran.value.error);
      toast.error(ran.value.error);
    }
  }

  const close = () => {
    if (!pending) setAsking(null);
  };

  if (list.status === "unavailable") {
    return (
      <div data-testid="seller-returns">
        <Alert
          type="warning"
          description="Chưa tải được phần hoàn và trả."
          action={<a href={`/seller/orders/${orderId}?tab=returns`}>Thử lại</a>}
        />
      </div>
    );
  }

  return (
    <div data-testid="seller-returns" className="space-y-4">
      {list.undos.length === 0 ? (
        <Empty description="Chưa có yêu cầu trả hàng hay hoàn tiền" />
      ) : (
        list.undos.map((undo) => {
          const acts = isKnownStage(undo.stage)
            ? ACTS.filter((a) => undo.actions.includes(a.action))
            : [];
          return (
            <div
              key={undo.key}
              data-testid="seller-return"
              data-return-id={undo.returnId}
              className="rounded-xl border border-border-subtle bg-surface-card p-4"
            >
              <UndoCard undo={undo} reader="seller" method={method}>
                {acts.length > 0
                  ? acts.map((a) => (
                      <Button
                        key={a.action}
                        data-testid={a.testId}
                        variant={
                          a.action === UndoAction.REJECT ? "outline" : "primary"
                        }
                        isLoading={pending && busyKey === undo.key}
                        disabled={pending}
                        onClick={() => press(a.action, undo)}
                      >
                        {labelOf("undoAction", a.label)}
                      </Button>
                    ))
                  : null}
              </UndoCard>
            </div>
          );
        })
      )}

      {asking?.action === UndoAction.REJECT && (
        <RejectReturnDialog
          isRunning={pending}
          onClose={close}
          onConfirm={(reason) =>
            act(asking.undo.key, "Đã từ chối yêu cầu.", () =>
              rejectReturnAction(asking.undo.returnId, orderId, reason),
            )
          }
        />
      )}
      {asking?.action === UndoAction.REFUND_NOW && (
        <RefundConfirmDialog
          key={asking.undo.key}
          orderId={orderId}
          returnId={asking.undo.returnId}
          isRunning={pending}
          onClose={close}
          onConfirm={() =>
            act(asking.undo.key, "Đã gửi yêu cầu hoàn tiền.", () =>
              refundReturnAction(asking.undo.returnId, orderId),
            )
          }
        />
      )}
      {asking?.action === UndoAction.RECORD_GOODS_BACK && (
        <GoodsBackDialog
          key={asking.undo.key}
          lines={asking.undo.lines}
          isRunning={pending}
          error={goodsBackError}
          onClose={close}
          onConfirm={(lines) => sayGoodsBack(asking.undo, lines)}
        />
      )}
      {asking?.action === UndoAction.REPORT_CASH_PAID && (
        <Modal
          isOpen
          onClose={close}
          size="sm"
          title="Báo đã trả tiền mặt?"
          description={`Chỉ xác nhận khi bạn đã trả ${formatMoney(asking.undo.money)} cho người mua.`}
          footer={
            <>
              <Button variant="outline" disabled={pending} onClick={close}>
                Huỷ
              </Button>
              <Button
                data-testid="return-cash-paid-confirm"
                isLoading={pending}
                onClick={() =>
                  act(asking.undo.key, "Đã ghi nhận bạn đã trả tiền mặt.", () =>
                    reportCashPaidAction(asking.undo.returnId, orderId),
                  )
                }
              >
                Xác nhận đã trả
              </Button>
            </>
          }
        >
          <p className="text-sm text-text-secondary">
            Thao tác này không thể hoàn tác.
          </p>
        </Modal>
      )}
    </div>
  );
}

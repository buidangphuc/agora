"use client";

import { type ActionResult, NO_ANSWER } from "@/lib/action-result";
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
  const [failed, setFailed] = useState({ key: "", error: "" });

  async function act(
    key: string,
    success: string,
    call: () => Promise<ActionResult<unknown>>,
  ) {
    if (pending) return;
    setBusyKey(key);
    setFailed({ key: "", error: "" });
    const ran = await run(() =>
      call().catch(() => ({ ok: false as const, error: NO_ANSWER })),
    );
    if (!ran.ok) return;
    setBusyKey("");
    if (ran.value.ok) {
      setAsking(null);
      toast.success(success);
    } else {
      setFailed({ key, error: ran.value.error });
    }
  }

  function press(action: UndoAction, undo: ViewUndo) {
    if (action === UndoAction.APPROVE) {
      void act(undo.key, "Đã duyệt yêu cầu.", () =>
        approveReturnAction(undo.returnId, orderId),
      );
    } else {
      setFailed({ key: "", error: "" });
      setAsking({ action, undo });
    }
  }

  const close = () => {
    if (pending) return;
    setAsking(null);
    setFailed({ key: "", error: "" });
  };

  return (
    <div data-testid="seller-returns" className="space-y-4">
      {list.status === "unavailable" ? (
        <Alert
          type="warning"
          description="Chưa tải được phần hoàn và trả."
          action={<a href={`/seller/orders/${orderId}?tab=returns`}>Thử lại</a>}
        />
      ) : list.undos.length === 0 ? (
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
              {!asking && failed.key === undo.key && (
                <p role="alert" className="mt-3 text-sm text-danger">
                  {failed.error}
                </p>
              )}
            </div>
          );
        })
      )}

      {asking?.action === UndoAction.REJECT && (
        <RejectReturnDialog
          isRunning={pending}
          error={failed.error}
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
          error={failed.error}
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
          error={failed.error}
          onClose={close}
          onConfirm={(lines) =>
            act(asking.undo.key, "Đã ghi nhận số lượng bán lại.", () =>
              recordGoodsBackAction(asking.undo.returnId, orderId, lines),
            )
          }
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
          {failed.error && (
            <p role="alert" className="mt-2 text-sm text-danger">
              {failed.error}
            </p>
          )}
        </Modal>
      )}
    </div>
  );
}

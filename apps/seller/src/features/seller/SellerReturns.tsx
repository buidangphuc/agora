"use client";

import { unstable_rethrow } from "next/navigation";

import { type ActionResult, NO_ANSWER } from "@/lib/action-result";
import type { SellerDisputeRead } from "@/lib/gateway/disputes";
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
import {
  ConfirmDialog,
  type ConfirmResult,
} from "@fe-platform/ui/adapters/ConfirmDialog";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { UndoCard } from "@fe-platform/ui/adapters/UndoCard";
import React, { useState } from "react";

import { GoodsBackDialog } from "./GoodsBackDialog";
import { RefundConfirmDialog } from "./RefundConfirmDialog";
import { RejectReturnDialog } from "./RejectReturnDialog";
import { DisputeRecord, SellerDisputes } from "./SellerDisputes";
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
  disputes = { status: "ok", disputes: [] },
}: {
  orderId: string;
  method: PaymentMethod;
  list: UndoList;
  disputes?: SellerDisputeRead;
}) {
  const toast = useToast();
  const { isRunning: pending, run } = useAsyncAction();
  const [asking, setAsking] = useState<Asking | null>(null);
  const [failed, setFailed] = useState("");

  async function act(
    success: string,
    call: () => Promise<ActionResult<unknown>>,
  ): Promise<ConfirmResult> {
    const res = await call().catch((thrown) => {
      unstable_rethrow(thrown);
      return {
        ok: false as const,
        error: NO_ANSWER,
      };
    });
    if (!res.ok) return { ok: false, error: res.error };
    toast.success(success);
    return { ok: true };
  }

  async function recordGoodsBack(
    undo: ViewUndo,
    lines: { orderItemId: string; quantity: number }[],
  ) {
    setFailed("");
    const ran = await run(() =>
      act("Đã ghi nhận số lượng bán lại.", () =>
        recordGoodsBackAction(undo.returnId, orderId, lines),
      ),
    );
    if (!ran.ok) return;
    if (ran.value.ok) setAsking(null);
    else setFailed(ran.value.error);
  }

  function press(action: UndoAction, undo: ViewUndo) {
    setFailed("");
    setAsking({ action, undo });
  }

  const close = () => {
    if (pending) return;
    setAsking(null);
  };

  const records = disputes.status === "ok" ? disputes.disputes : [];
  const returnIds = new Set(
    list.status === "ok" ? list.undos.map((u) => u.returnId) : [],
  );
  returnIds.delete("");
  const unmatched: SellerDisputeRead =
    disputes.status === "ok"
      ? {
          status: "ok",
          disputes: records.filter((d) => !returnIds.has(d.returnId)),
        }
      : disputes;

  return (
    <div data-testid="seller-returns" className="space-y-4">
      <SellerDisputes
        read={unmatched}
        retryHref={`/seller/orders/${orderId}?tab=returns`}
      />
      {list.status === "unavailable" ? (
        <Alert
          type="error"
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
              data-testid="seller-return-entry"
              className="space-y-2"
            >
              <div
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
                            a.action === UndoAction.REJECT
                              ? "danger"
                              : "primary"
                          }
                          onClick={() => press(a.action, undo)}
                        >
                          {labelOf("undoAction", a.label)}
                        </Button>
                      ))
                    : null}
                </UndoCard>
              </div>
              {records
                .filter((d) => undo.returnId && d.returnId === undo.returnId)
                .map((d) => (
                  <DisputeRecord key={d.id} dispute={d} />
                ))}
            </div>
          );
        })
      )}

      {asking?.action === UndoAction.APPROVE && (
        <RefundConfirmDialog
          key={asking.undo.key}
          orderId={orderId}
          returnId={asking.undo.returnId}
          title="Duyệt yêu cầu này?"
          consequence="Khoản hoàn cho người mua được tính như dưới đây."
          confirmText="Xác nhận duyệt"
          onClose={close}
          onConfirm={() =>
            act("Đã duyệt yêu cầu.", () =>
              approveReturnAction(asking.undo.returnId, orderId),
            )
          }
        />
      )}
      {asking?.action === UndoAction.REJECT && (
        <RejectReturnDialog
          onClose={close}
          onConfirm={(reason) =>
            act("Đã từ chối yêu cầu.", () =>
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
          title="Hoàn tiền cho yêu cầu này?"
          consequence="Thao tác này không thể hoàn tác."
          confirmText="Xác nhận hoàn tiền"
          onClose={close}
          onConfirm={() =>
            act("Đã gửi yêu cầu hoàn tiền.", () =>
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
          error={failed}
          onClose={close}
          onConfirm={(lines) => recordGoodsBack(asking.undo, lines)}
        />
      )}
      {asking?.action === UndoAction.REPORT_CASH_PAID && (
        <ConfirmDialog
          isOpen
          onClose={close}
          title="Báo đã trả tiền mặt?"
          consequence={`Chỉ xác nhận khi bạn đã trả ${formatMoney(asking.undo.money)} cho người mua. Thao tác này không thể hoàn tác.`}
          confirmText="Xác nhận đã trả"
          onConfirm={() =>
            act("Đã ghi nhận bạn đã trả tiền mặt.", () =>
              reportCashPaidAction(asking.undo.returnId, orderId),
            )
          }
        />
      )}
    </div>
  );
}

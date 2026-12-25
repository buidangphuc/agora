"use client";

import { formatDateTime } from "@/domain/dateTime";
import { OrderStatusBadge } from "@/features/order/OrderStatusBadge";
import type { ActionResult } from "@/lib/action-result";
import type { ViewOrderReturn } from "@/lib/gateway/orders";
import type { ViewPaymentTransaction } from "@/lib/gateway/payment";
import { ReturnStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import React, { useState } from "react";
import {
  approveReturnAction,
  refundReturnAction,
  rejectReturnAction,
  settleReturnOutsideAction,
} from "./actions";
import {
  type ReturnAction,
  formatVnd,
  refundParts,
  refundState,
  refundStateText,
  returnActions,
} from "./domain/returnRefund";

const SUCCESS_TEXT: Record<ReturnAction, string> = {
  approve: "Đã duyệt yêu cầu trả hàng.",
  reject: "Đã từ chối yêu cầu trả hàng.",
  refund: "Đã gửi yêu cầu hoàn tiền.",
  settle: "Đã ghi nhận hoàn tiền ngoài hệ thống.",
};

const CONFIRM = {
  refund: {
    title: "Hoàn tiền cho yêu cầu này?",
    describe: (amount: string) =>
      `Hoàn ${amount} cho người mua. Số tiền thực tế được hoàn phụ thuộc vào khoản thanh toán còn lại.`,
    submit: "Xác nhận hoàn tiền",
  },
  settle: {
    title: "Ghi nhận đã hoàn tiền ngoài hệ thống?",
    describe: (amount: string) =>
      `Chỉ xác nhận khi bạn đã trả ${amount} cho người mua. Hệ thống không chuyển tiền cho đơn COD.`,
    submit: "Xác nhận đã hoàn tiền",
  },
};

/**
 * The seller's returns tab: each return with its status, the actions its status
 * allows, and what the payment actually applied. Every action goes through
 * `UpdateReturnStatus` only; the page is re-rendered from server data (the
 * actions revalidate it), so there is no local copy of a return to go stale.
 */
function amountToPay(ret: ViewOrderReturn): number {
  return ret.cashPart > 0 ? ret.cashPart : ret.refundAmount;
}

export function SellerReturns({
  orderId,
  paidOnline,
  returns,
  payment,
}: {
  orderId: string;
  /** False when the order has no `paid_at` (e.g. cash on delivery). */
  paidOnline: boolean;
  returns: ViewOrderReturn[];
  /** Null when the payment could not be read. */
  payment: ViewPaymentTransaction | null;
}) {
  const toast = useToast();
  const { isRunning: pending, run } = useAsyncAction();
  const [busyId, setBusyId] = useState("");
  const [confirmId, setConfirmId] = useState("");
  const [confirmAction, setConfirmAction] =
    useState<keyof typeof CONFIRM>("refund");

  function askConfirm(action: keyof typeof CONFIRM, id: string) {
    setConfirmAction(action);
    setConfirmId(id);
  }

  async function act(action: ReturnAction, ret: ViewOrderReturn) {
    if (pending) return;
    setBusyId(ret.id);
    const call: Record<
      ReturnAction,
      (id: string, order: string) => Promise<ActionResult<ViewOrderReturn>>
    > = {
      approve: approveReturnAction,
      reject: rejectReturnAction,
      refund: refundReturnAction,
      settle: settleReturnOutsideAction,
    };
    const ran = await run(() => call[action](ret.id, orderId));
    if (!ran.ok) return;
    const res = ran.value;
    setBusyId("");
    setConfirmId("");
    if (res.ok) {
      toast.success(SUCCESS_TEXT[action]);
    } else {
      toast.error(res.error);
    }
  }

  const confirming = returns.find((r) => r.id === confirmId);
  const confirm = CONFIRM[confirmAction];

  return (
    <div data-testid="seller-returns" className="space-y-4">
      {payment ? (
        <div data-testid="payment-summary">
          <Descriptions
            title="Thanh toán"
            column={2}
            items={[
              {
                key: "status",
                label: "Trạng thái",
                children: payment.statusText,
              },
              {
                key: "refunded",
                label: "Đã hoàn",
                children: `${refundParts(payment.refundedAmount, payment.refundedXu)} / ${refundParts(payment.amount, payment.xuAmount)}`,
              },
            ]}
          />
        </div>
      ) : (
        <div data-testid="payment-unavailable">
          <Alert
            type="warning"
            description="Không tải được thông tin thanh toán của đơn hàng này."
          />
        </div>
      )}

      {returns.length === 0 ? (
        <Empty description="Chưa có yêu cầu trả hàng" />
      ) : (
        returns.map((ret) => {
          const actions = returnActions(
            ret.status,
            paidOnline,
            ret.valuedAt !== "",
          );
          const platformShare =
            paidOnline || ret.status === ReturnStatus.REJECTED
              ? 0
              : ret.xuPart + ret.voucherPart;
          const state = refundState(ret, payment);
          const busy = busyId === ret.id && pending;
          return (
            <div
              key={ret.id}
              data-testid="seller-return"
              data-return-id={ret.id}
              className="space-y-3 rounded-xl border border-border-subtle bg-surface-card p-4"
            >
              <Descriptions
                title="Yêu cầu trả hàng"
                extra={
                  <OrderStatusBadge
                    kind="return"
                    status={ret.status}
                    label={ret.statusText}
                    data-testid="return-status"
                  />
                }
                column={1}
                items={[
                  { key: "reason", label: "Lý do", children: ret.reason },
                  {
                    key: "amount",
                    label: "Số tiền hoàn",
                    children: formatVnd(ret.refundAmount),
                  },
                  ...(platformShare > 0
                    ? [
                        {
                          key: "cash",
                          label: "Tiền mặt bạn trả lại",
                          children: formatVnd(ret.cashPart),
                        },
                      ]
                    : []),
                  ...(platformShare > 0 && ret.xuPart > 0
                    ? [
                        {
                          key: "xu",
                          label: "Agora trả lại bằng xu",
                          children: refundParts(0, ret.xuPart),
                        },
                      ]
                    : []),
                ]}
              />
              {platformShare > 0 && (
                <p className="text-sm text-text-secondary">
                  Agora thu lại {formatVnd(platformShare)} phần đã hoặc sẽ trả
                  cho bạn khi đơn hoàn tất.
                </p>
              )}
              {state.kind !== "none" && (
                <p
                  data-testid="return-refund-state"
                  className="text-sm text-text-secondary"
                >
                  {refundStateText(state)}
                </p>
              )}
              {ret.status === ReturnStatus.APPROVED &&
                ret.autoRefundAt !== "" && (
                  <p
                    data-testid="return-auto-refund"
                    className="text-sm text-text-secondary"
                  >
                    Nếu bạn không xử lý, hệ thống sẽ tự động hoàn tiền cho người
                    mua vào {formatDateTime(ret.autoRefundAt)}.
                  </p>
                )}
              {actions.length > 0 && (
                <div className="flex flex-wrap gap-2">
                  {actions.includes("approve") && (
                    <Button
                      data-testid="return-approve"
                      isLoading={busy}
                      disabled={pending}
                      onClick={() => act("approve", ret)}
                    >
                      Duyệt
                    </Button>
                  )}
                  {actions.includes("refund") && (
                    <Button
                      data-testid="return-refund"
                      disabled={pending}
                      onClick={() => askConfirm("refund", ret.id)}
                    >
                      Hoàn tiền
                    </Button>
                  )}
                  {actions.includes("settle") && (
                    <Button
                      data-testid="return-settle"
                      disabled={pending}
                      onClick={() => askConfirm("settle", ret.id)}
                    >
                      Đã hoàn tiền ngoài hệ thống
                    </Button>
                  )}
                  {actions.includes("reject") && (
                    <Button
                      data-testid="return-reject"
                      variant="outline"
                      isLoading={busy}
                      disabled={pending}
                      onClick={() => act("reject", ret)}
                    >
                      Từ chối
                    </Button>
                  )}
                </div>
              )}
            </div>
          );
        })
      )}

      <Modal
        isOpen={!!confirming}
        onClose={() => !pending && setConfirmId("")}
        size="sm"
        title={confirm.title}
        description={
          confirming
            ? confirm.describe(formatVnd(amountToPay(confirming)))
            : undefined
        }
        footer={
          <>
            <Button
              variant="outline"
              disabled={pending}
              onClick={() => setConfirmId("")}
            >
              Huỷ
            </Button>
            <Button
              data-testid={`return-${confirmAction}-confirm`}
              isLoading={pending}
              onClick={() => confirming && act(confirmAction, confirming)}
            >
              {confirm.submit}
            </Button>
          </>
        }
      >
        <p className="text-sm text-text-secondary">
          Thao tác này không thể hoàn tác.
        </p>
      </Modal>
    </div>
  );
}

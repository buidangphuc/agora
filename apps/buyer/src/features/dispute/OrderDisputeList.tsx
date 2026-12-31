import { labelOf } from "@fe-platform/contract/views/labels";
import React from "react";

import type { ViewDispute } from "@/lib/gateway/disputes";
import type { ViewOrderReturn } from "@/lib/gateway/orders";
import { ReturnStatus } from "@fe-platform/contract/platform/order/v1/order_pb";

type ClaimedReturn = Pick<ViewOrderReturn, "id" | "status" | "autoRefundAt"> &
  Partial<Pick<ViewOrderReturn, "xuPart" | "valuedAt">>;

function isCashReturn(ret: ClaimedReturn): boolean {
  return (
    ret.status === ReturnStatus.SETTLED_OUTSIDE ||
    (ret.status === ReturnStatus.APPROVED && ret.autoRefundAt === "")
  );
}

export function OrderDisputeList({
  disputes,
  returns = [],
  failed = false,
}: {
  disputes: ViewDispute[];
  returns?: ClaimedReturn[];
  failed?: boolean;
}) {
  return (
    <section aria-label="Khiếu nại" className="space-y-3">
      <h3 className="text-sm font-bold text-text-primary">Khiếu nại</h3>
      {failed ? (
        <p className="text-sm text-text-secondary">
          Không tải được danh sách khiếu nại.
        </p>
      ) : disputes.length === 0 ? (
        <p className="text-sm text-text-secondary">Chưa có khiếu nại</p>
      ) : (
        <ul className="space-y-3">
          {disputes.map((d) => (
            <li
              key={d.id}
              data-testid="dispute-item"
              className="space-y-1 rounded-lg border border-border-subtle bg-surface-card p-3 text-sm"
            >
              <p className="font-medium text-text-primary">
                {labelOf("disputeStatus", d.status)}
              </p>
              {d.ruling !== "" && (
                <p className="text-text-primary">
                  {labelOf("disputeRuling", d.ruling)}
                </p>
              )}
              {d.ruling === "BUYER_FAVOUR" &&
                returns.some(
                  (r) => r.id === d.returnId && r.valuedAt && r.xuPart,
                ) && (
                  <p className="text-text-secondary">
                    Phần trả bằng xu đã được trả về tài khoản xu của bạn
                  </p>
                )}
              {d.ruling === "BUYER_FAVOUR" &&
                returns.some((r) => r.id === d.returnId && isCashReturn(r)) && (
                  <p className="text-text-secondary">
                    Agora không giữ tiền của đơn COD nên không thể hoàn thay
                    người bán
                  </p>
                )}
              {d.resolution !== "" && (
                <p className="text-text-secondary">{d.resolution}</p>
              )}
              <p className="text-text-secondary">{d.reason}</p>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

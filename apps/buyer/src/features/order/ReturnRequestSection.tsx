"use client";

import React, { useState } from "react";

import { formatXu } from "@/components/ui/format";
import { formatDateTime } from "@/domain/dateTime";
import { EscalateDisputeModal } from "@/features/dispute/EscalateDisputeModal";
import { OrderDisputeList } from "@/features/dispute/OrderDisputeList";
import { isOpenDispute } from "@/features/dispute/domain/allowedActions";
import type { ViewDispute } from "@/lib/gateway/disputes";
import type { ViewOrderReturn } from "@/lib/gateway/orders";
import { ReturnStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { getReturnReasonText } from "@fe-platform/contract/views/orders";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { OrderStatusBadge } from "./OrderStatusBadge";
import { ReturnCash } from "./ReturnCash";
import { ReturnRequestModal } from "./ReturnRequestModal";
import { useReturnState } from "./ReturnState";
import { returnLimit } from "./domain/returnLimit";

const MISSING_MONEY = {
  title: "Chưa nhận được tiền",
  description:
    "Báo cho Agora rằng người bán chưa trả tiền cho yêu cầu trả hàng này.",
};
const REFUSED_RETURN = {
  title: "Khiếu nại lên Agora",
  description: "Mô tả vì sao bạn không đồng ý với quyết định của người bán.",
};

function claimOf(ret: ViewOrderReturn) {
  return ret.status === ReturnStatus.REJECTED ? REFUSED_RETURN : MISSING_MONEY;
}

/**
 * The returns tab body: each of the order's returns as Descriptions plus its
 * status, or Empty. There is no refund control here: the seller refunds, and
 * the buyer only follows the status. The request form lives in
 * `ReturnRequestModal`, opened from the order header (or from the Empty
 * action when `canRequest`).
 */
export function ReturnRequestSection({
  orderId,
  orderTotal,
  directRefunded,
  money = orderTotal,
  xu = 0,
  initialReturns,
  canRequest = false,
  sellerId = "",
  disputes: initialDisputes = [],
  disputesFailed = false,
}: {
  orderId: string;
  orderTotal: number;
  directRefunded?: number;
  money?: number;
  xu?: number;
  initialReturns?: ViewOrderReturn[];
  /** Offer the request action inside the empty state. */
  canRequest?: boolean;
  sellerId?: string;
  disputes?: ViewDispute[];
  disputesFailed?: boolean;
}) {
  const [returns, addReturn] = useReturnState(initialReturns);
  const [open, setOpen] = useState(false);
  const [disputes, setDisputes] = useState<ViewDispute[]>(initialDisputes);
  const [escalating, setEscalating] = useState<ViewOrderReturn | null>(null);

  const limit = returnLimit(orderTotal, returns, directRefunded);

  const canEscalateReturn = (ret: ViewOrderReturn) =>
    ret.canEscalate &&
    !disputes.some((d) => d.returnId === ret.id && isOpenDispute(d));

  return (
    <div data-testid="return-section" className="flex flex-col gap-4">
      {returns.length > 0 ? (
        returns.map((ret) => (
          <React.Fragment key={ret.id}>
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
                {
                  key: "reason",
                  label: "Lý do",
                  children: getReturnReasonText(ret),
                },
                {
                  key: "amount",
                  label: "Số tiền hoàn",
                  children: `${ret.refundAmount.toLocaleString("vi-VN")}₫`,
                },
                ...(ret.xuPart > 0
                  ? [
                      {
                        key: "parts",
                        label: "Gồm",
                        children: `${ret.cashPart.toLocaleString("vi-VN")}₫ tiền mặt và ${formatXu(ret.xuPart)}`,
                      },
                    ]
                  : []),
              ]}
            />
            {ret.xuPart > 0 && ret.valuedAt !== "" && (
              <p className="text-sm text-text-secondary">
                {formatXu(ret.xuPart)} đã được trả về tài khoản xu của bạn.
              </p>
            )}
            <ReturnCash ret={ret} onConfirmed={addReturn} />
            {ret.status === ReturnStatus.APPROVED &&
              ret.autoRefundAt !== "" && (
                <p
                  data-testid="return-auto-refund"
                  className="text-sm text-text-secondary"
                >
                  {ret.cashPart > 0 || ret.xuPart > 0
                    ? "Được chấp nhận hoàn chậm nhất vào"
                    : "Hoàn tiền chậm nhất vào"}{" "}
                  {formatDateTime(ret.autoRefundAt)}
                </p>
              )}
            {canEscalateReturn(ret) && (
              <Button
                variant="outline"
                fullWidth="mobile"
                onClick={() => setEscalating(ret)}
              >
                {claimOf(ret).title}
              </Button>
            )}
          </React.Fragment>
        ))
      ) : (
        <Empty
          description="Chưa có yêu cầu trả hàng"
          action={
            canRequest && limit > 0 ? (
              <Button variant="outline" onClick={() => setOpen(true)}>
                Yêu cầu trả hàng
              </Button>
            ) : undefined
          }
        />
      )}

      {canRequest && returns.length > 0 && limit > 0 && (
        <Button
          variant="outline"
          fullWidth="mobile"
          onClick={() => setOpen(true)}
        >
          Yêu cầu trả hàng
        </Button>
      )}

      <ReturnRequestModal
        isOpen={open}
        onClose={() => setOpen(false)}
        orderId={orderId}
        orderTotal={orderTotal}
        limit={limit}
        money={money}
        xu={xu}
        onCreated={addReturn}
      />

      <OrderDisputeList
        disputes={disputes}
        returns={returns}
        failed={disputesFailed}
      />

      {escalating !== null && (
        <EscalateDisputeModal
          isOpen
          onClose={() => setEscalating(null)}
          orderId={orderId}
          sellerId={sellerId}
          returnId={escalating.id}
          {...claimOf(escalating)}
          onCreated={(d) => setDisputes((cur) => [d, ...cur])}
        />
      )}
    </div>
  );
}

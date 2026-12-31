import type { ViewOrderReturn } from "@/lib/gateway/orders";
import type { ViewPaymentTransaction } from "@/lib/gateway/payment";
import {
  ReturnStatus,
  UndoMoneyState,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentRefundSource } from "@fe-platform/contract/platform/payment/v1/payment_pb";

export function formatVnd(n: number): string {
  return `${n.toLocaleString("vi-VN")}₫`;
}

export function refundParts(money: number, xu: number): string {
  const xuText = `${xu.toLocaleString("vi-VN")} xu`;
  if (!xu) return formatVnd(money);
  return money ? `${formatVnd(money)} và ${xuText}` : xuText;
}

export type ReturnAction = "approve" | "reject" | "refund" | "paid";

export function returnActions(
  status: ReturnStatus,
  moneyState: UndoMoneyState,
): ReturnAction[] {
  switch (status) {
    case ReturnStatus.PENDING:
      return ["approve", "reject"];
    case ReturnStatus.APPROVED:
      return ["refund", "reject"];
    case ReturnStatus.REFUND_DECIDED:
      return moneyState === UndoMoneyState.SELLER_OWES ? ["paid"] : [];
    default:
      return [];
  }
}

export type RefundState =
  | { kind: "none" }
  | { kind: "processing" }
  | { kind: "refunded"; amount: number; xu: number }
  | { kind: "partial"; amount: number; xu: number };

/**
 * What the payment did with a decided return paid online: it is processing until the
 * payment lists a RETURN refund with `sourceId = return.id`; then it shows the
 * applied amount, flagged partial when it is below the requested amount. An
 * unreadable payment reads as processing.
 */
export function refundState(
  ret: ViewOrderReturn,
  payment: ViewPaymentTransaction | null,
  paidOnline: boolean,
): RefundState {
  if (!paidOnline || ret.status !== ReturnStatus.REFUND_DECIDED) {
    return { kind: "none" };
  }
  const refund = payment?.refunds.find(
    (r) => r.source === PaymentRefundSource.RETURN && r.sourceId === ret.id,
  );
  if (!refund) return { kind: "processing" };
  const { amount, xuAmount: xu } = refund;
  return amount + xu < refund.requestedAmount
    ? { kind: "partial", amount, xu }
    : { kind: "refunded", amount, xu };
}

export function refundStateText(state: RefundState): string {
  switch (state.kind) {
    case "processing":
      return "Đang xử lý hoàn tiền";
    case "refunded":
      return `Đã hoàn ${refundParts(state.amount, state.xu)}`;
    case "partial":
      return `Chỉ hoàn được ${refundParts(state.amount, state.xu)}`;
    default:
      return "";
  }
}

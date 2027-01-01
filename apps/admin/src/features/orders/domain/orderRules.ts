import {
  OrderStatus,
  ReturnRejectReason,
  ReturnStatus,
  UndoMoneyState,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import {
  STAFF_CASH_TEXT,
  type ViewOrder,
  getCashText,
} from "@fe-platform/contract/views/orders";

export type ReturnDecision = "approve" | "reject" | "refund";

export {
  getReturnReasonText,
  getReturnStatusText,
  orderStateText,
} from "@fe-platform/contract/views/orders";

export function staffCashText(state: UndoMoneyState, cash: number) {
  return getCashText(STAFF_CASH_TEXT, state, cash);
}

export const HANGS_AFTER_DAYS = 14;

const HANGS_AFTER_MS = HANGS_AFTER_DAYS * 24 * 60 * 60 * 1000;

export function orderMoves(
  order: Pick<
    ViewOrder,
    "status" | "paymentMethod" | "shippedAt" | "deliveredAt"
  >,
  now = Date.now(),
) {
  const { status } = order;
  return {
    ship:
      status === OrderStatus.PAID ||
      (status === OrderStatus.PENDING &&
        order.paymentMethod === PaymentMethod.COD),
    cancel:
      status === OrderStatus.PENDING ||
      status === OrderStatus.PAID ||
      (status === OrderStatus.SHIPPED &&
        !order.deliveredAt &&
        now - Date.parse(order.shippedAt) > HANGS_AFTER_MS),
  };
}

export function takesGoodwillRefund(
  order: Pick<ViewOrder, "status" | "paidAt" | "deliveredAt">,
) {
  const onTheRoad =
    order.status === OrderStatus.SHIPPED ||
    order.status === OrderStatus.COMPLETED;
  if (order.paidAt) return onTheRoad || order.status === OrderStatus.PAID;
  return onTheRoad && Boolean(order.deliveredAt);
}

export function isShipped(status: OrderStatus) {
  return status === OrderStatus.SHIPPED;
}

export function isCancelled(status: OrderStatus) {
  return status === OrderStatus.CANCELLED;
}

export function returnDecisions(status: ReturnStatus): ReturnDecision[] {
  switch (status) {
    case ReturnStatus.PENDING:
      return ["approve", "reject"];
    case ReturnStatus.APPROVED:
      return ["reject", "refund"];
    default:
      return [];
  }
}

export const REJECT_REASONS = [
  ReturnRejectReason.NOT_AS_CLAIMED,
  ReturnRejectReason.GOODS_USED,
  ReturnRejectReason.NOT_ENOUGH_PROOF,
  ReturnRejectReason.SETTLED_WITH_BUYER,
  ReturnRejectReason.OTHER,
];

export const CASH_NOTE_MAX = 500;

export function cashNoteError(note: string): string | undefined {
  const length = note.trim().length;
  if (length === 0) return "Vui lòng nhập ghi chú.";
  return length > CASH_NOTE_MAX
    ? `Ghi chú tối đa ${CASH_NOTE_MAX} ký tự.`
    : undefined;
}

export function canCloseCash(state: UndoMoneyState) {
  return (
    state === UndoMoneyState.SELLER_OWES ||
    state === UndoMoneyState.SELLER_OWES_RULED
  );
}

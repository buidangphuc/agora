import {
  OrderStatus,
  ReturnStatus,
  UndoMoneyState,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import {
  STAFF_CASH_TEXT,
  getCashText,
} from "@fe-platform/contract/views/orders";

export type ReturnDecision = "approve" | "reject" | "refund";

export {
  getReturnReasonText,
  getReturnStatusText,
} from "@fe-platform/contract/views/orders";

export function staffCashText(state: UndoMoneyState, cash: number) {
  return getCashText(STAFF_CASH_TEXT, state, cash);
}

export function orderMoves(status: OrderStatus, method: PaymentMethod) {
  return {
    ship:
      status === OrderStatus.PAID ||
      (status === OrderStatus.PENDING && method === PaymentMethod.COD),
    complete: status === OrderStatus.SHIPPED,
    cancel: status === OrderStatus.PENDING || status === OrderStatus.PAID,
  };
}

export function takesGoodwillRefund(status: OrderStatus, paidAt: string) {
  return (
    status === OrderStatus.COMPLETED ||
    (paidAt !== "" &&
      (status === OrderStatus.PAID || status === OrderStatus.SHIPPED))
  );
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

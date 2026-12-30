import {
  OrderStatus,
  ReturnStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";

export type ReturnDecision = "approve" | "reject" | "refunded" | "settled";

export { getReturnStatusText } from "@fe-platform/contract/views/orders";

export function orderMoves(status: OrderStatus, method: PaymentMethod) {
  return {
    ship:
      status === OrderStatus.PAID ||
      (status === OrderStatus.PENDING && method === PaymentMethod.COD),
    complete: status === OrderStatus.SHIPPED,
    cancel: status === OrderStatus.PENDING || status === OrderStatus.PAID,
  };
}

export function isCancelled(status: OrderStatus) {
  return status === OrderStatus.CANCELLED;
}

export function returnDecisions(
  status: ReturnStatus,
  paidOnline: boolean,
  valued: boolean,
): ReturnDecision[] {
  switch (status) {
    case ReturnStatus.PENDING:
      return ["approve", "reject"];
    case ReturnStatus.APPROVED: {
      const ending = paidOnline ? "refunded" : "settled";
      return valued ? [ending] : ["reject", ending];
    }
    default:
      return [];
  }
}

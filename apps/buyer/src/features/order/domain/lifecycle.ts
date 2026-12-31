import type { ViewOrder } from "@/lib/gateway/orders";
import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";

/** Empty or unparsable ISO string -> null (unset). */
function instant(iso: string): number | null {
  if (!iso) return null;
  const ms = Date.parse(iso);
  return Number.isNaN(ms) ? null : ms;
}

const PAID_LATER_OR_NEVER: readonly PaymentMethod[] = [
  PaymentMethod.UNSPECIFIED,
  PaymentMethod.COD,
  PaymentMethod.NOT_NEEDED,
];

/** A pending order that waits for an online payment. */
export function awaitsPayment(
  order: Pick<ViewOrder, "status" | "paymentMethod">,
): boolean {
  return (
    order.status === OrderStatus.PENDING &&
    !PAID_LATER_OR_NEVER.includes(order.paymentMethod)
  );
}

/** Pay action: pending online-paid order whose deadline (if any) has not passed. */
export function canPayAgain(order: ViewOrder, now: Date): boolean {
  if (order.status !== OrderStatus.PENDING) return false;
  if (
    order.paymentMethod === PaymentMethod.COD ||
    order.paymentMethod === PaymentMethod.NOT_NEEDED
  )
    return false;
  const due = instant(order.paymentDueAt);
  return due === null || now.getTime() < due;
}

export function canConfirmReceipt(
  order: Pick<ViewOrder, "status" | "deliveredAt">,
): boolean {
  return order.status === OrderStatus.SHIPPED && Boolean(order.deliveredAt);
}

export function returnWindowClosed(order: ViewOrder, now: Date): boolean {
  const end = instant(order.returnWindowEndsAt);
  return end !== null && now.getTime() >= end;
}

/** Return action: delivered and shipped, or completed inside the window (no window = server decides). */
export function canReturn(order: ViewOrder, now: Date): boolean {
  if (!order.deliveredAt) return false;
  if (order.status === OrderStatus.SHIPPED) return true;
  if (order.status !== OrderStatus.COMPLETED) return false;
  return !returnWindowClosed(order, now);
}

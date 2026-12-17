import { OrderStatus } from "@/generated/platform/order/v1/order_pb.js";
import { PaymentMethod } from "@/generated/platform/payment/v1/payment_pb.js";

/** An order the seller can still hand over to the carrier. */
export function isShippable(status: OrderStatus): boolean {
  return status === OrderStatus.PENDING || status === OrderStatus.PAID;
}

/** Counts toward the seller's to-ship queue: paid, or COD awaiting handover. */
export function isToShip(o: {
  status: OrderStatus;
  paymentMethod: PaymentMethod;
}): boolean {
  return (
    o.status === OrderStatus.PAID ||
    (o.status === OrderStatus.PENDING && o.paymentMethod === PaymentMethod.COD)
  );
}

export function isCancelled(status: OrderStatus): boolean {
  return status === OrderStatus.CANCELLED;
}

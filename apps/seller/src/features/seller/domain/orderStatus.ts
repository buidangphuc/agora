import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";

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

export function awaitsShipment(o: {
  status: OrderStatus;
  paymentMethod: PaymentMethod;
}): boolean {
  return o.status === OrderStatus.PENDING || isToShip(o);
}

export function isCancelled(status: OrderStatus): boolean {
  return status === OrderStatus.CANCELLED;
}

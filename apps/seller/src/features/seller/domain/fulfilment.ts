import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { ORDER_STATUS_TEXT } from "@fe-platform/contract/views/orders";
import type { StepItem } from "@fe-platform/ui/adapters/Stepper";

const FLOW = [
  OrderStatus.PENDING,
  OrderStatus.PAID,
  OrderStatus.SHIPPED,
  OrderStatus.COMPLETED,
];

/** Fulfilment steps for the Stepper; `aria-current="step"` marks the current one. */
export function fulfilmentSteps(status: OrderStatus): StepItem[] {
  const at = FLOW.indexOf(status);
  return FLOW.map((s, i) => ({
    id: s,
    title: ORDER_STATUS_TEXT[s],
    status:
      status === OrderStatus.COMPLETED || i < at
        ? "complete"
        : i === at
          ? "current"
          : "upcoming",
  }));
}

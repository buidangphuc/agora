import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import type { StepItem } from "@fe-platform/ui/adapters/Stepper";

const FLOW: { status: OrderStatus; title: string }[] = [
  { status: OrderStatus.PENDING, title: "Chờ xử lý" },
  { status: OrderStatus.PAID, title: "Đã thanh toán" },
  { status: OrderStatus.SHIPPED, title: "Đang giao" },
  { status: OrderStatus.COMPLETED, title: "Hoàn thành" },
];

/** Fulfilment steps for the Stepper; `aria-current="step"` marks the current one. */
export function fulfilmentSteps(status: OrderStatus): StepItem[] {
  const at = FLOW.findIndex((s) => s.status === status);
  return FLOW.map((s, i) => ({
    id: s.status,
    title: s.title,
    status:
      status === OrderStatus.COMPLETED || i < at
        ? "complete"
        : i === at
          ? "current"
          : "upcoming",
  }));
}

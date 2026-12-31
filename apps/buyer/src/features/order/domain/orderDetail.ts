import type { ViewOrder } from "@/lib/gateway/orders";
import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { buyerCancelNote } from "@fe-platform/contract/views/cancelReasons";
import { orderStateText } from "@fe-platform/contract/views/orders";
import type { StepItem } from "@fe-platform/ui/adapters/Stepper";
import {
  awaitsPayment,
  canConfirmReceipt,
  canPayAgain,
  canReturn,
  returnWindowClosed,
} from "./lifecycle";

/** Cancel on the detail is offered while the order is pending or paid. */
export function canCancelFromDetail(status: OrderStatus): boolean {
  return status === OrderStatus.PENDING || status === OrderStatus.PAID;
}

const PAID_LAST: readonly PaymentMethod[] = [
  PaymentMethod.UNSPECIFIED,
  PaymentMethod.COD,
];

export function orderSteps(order: ViewOrder): StepItem[] {
  const paidLast = PAID_LAST.includes(order.paymentMethod);
  const delivered =
    Boolean(order.deliveredAt) || order.status === OrderStatus.COMPLETED;
  const packed =
    order.status === OrderStatus.SHIPPED ||
    order.status === OrderStatus.COMPLETED;
  const paid = {
    title: "Đã thanh toán",
    done: paidLast ? delivered : order.paidAt !== "",
  };
  const journey = [
    { title: "Đóng gói", done: packed },
    { title: "Đang vận chuyển", done: delivered },
    { title: "Đã giao", done: delivered },
  ];
  const steps = [
    { title: "Đã đặt hàng", done: true },
    ...(paidLast ? [...journey, paid] : [paid, ...journey]),
  ];
  const current = steps.findIndex((s) => !s.done);
  return steps.map((s, i) => ({
    id: i + 1,
    title: s.title,
    status: s.done ? "complete" : i === current ? "current" : "upcoming",
  }));
}

export interface OrderDetailState {
  cancelled: boolean;
  shipped: boolean;
  completed: boolean;
  cancellable: boolean;
  returnable: boolean;
  receivable: boolean;
  returnClosed: boolean;
  stateText: string;
  isOnlinePending: boolean;
  payable: boolean;
  /** A free order that payment has not confirmed yet. */
  confirming: boolean;
  cancelNote: string;
  steps: StepItem[];
}

export function orderDetailState(
  order: ViewOrder,
  now: Date,
): OrderDetailState {
  const cancelled = order.status === OrderStatus.CANCELLED;
  const isOnlinePending = awaitsPayment(order);
  return {
    cancelled,
    shipped: order.status === OrderStatus.SHIPPED,
    completed: order.status === OrderStatus.COMPLETED,
    cancellable: canCancelFromDetail(order.status),
    returnable: canReturn(order, now),
    receivable: canConfirmReceipt(order),
    returnClosed: returnWindowClosed(order, now),
    stateText: orderStateText(order),
    isOnlinePending,
    payable: isOnlinePending && canPayAgain(order, now),
    confirming:
      order.status === OrderStatus.PENDING &&
      order.paymentMethod === PaymentMethod.NOT_NEEDED,
    cancelNote: cancelled ? buyerCancelNote(order) : "",
    steps: orderSteps(order),
  };
}

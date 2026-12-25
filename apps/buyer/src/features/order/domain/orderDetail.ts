import type { ViewOrder } from "@/lib/gateway/orders";
import {
  CancelReason,
  OrderStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import type { StepItem } from "@fe-platform/ui/adapters/Stepper";
import { awaitsPayment, canPayAgain, canReturn } from "./lifecycle";

/** Cancel on the detail is offered while the order is pending or paid. */
export function canCancelFromDetail(status: OrderStatus): boolean {
  return status === OrderStatus.PENDING || status === OrderStatus.PAID;
}

const STEP_TITLES = [
  "Đã đặt hàng",
  "Đã thanh toán",
  "Đóng gói",
  "Đang vận chuyển",
  "Đã nhận hàng",
];

/** The step the order is on (1-based); a completed order has finished all five. */
function currentStep(status: OrderStatus): number {
  switch (status) {
    case OrderStatus.COMPLETED:
      return 6;
    case OrderStatus.SHIPPED:
      return 4;
    case OrderStatus.PAID:
      return 3;
    case OrderStatus.PENDING:
      return 2;
    default:
      return 1;
  }
}

export function orderSteps(status: OrderStatus): StepItem[] {
  const current = currentStep(status);
  return STEP_TITLES.map((title, i) => {
    const n = i + 1;
    return {
      id: n,
      title,
      status: n < current ? "complete" : n === current ? "current" : "upcoming",
    };
  });
}

export interface OrderDetailState {
  cancelled: boolean;
  shipped: boolean;
  completed: boolean;
  cancellable: boolean;
  returnable: boolean;
  isOnlinePending: boolean;
  payable: boolean;
  /** A free order that payment has not confirmed yet. */
  confirming: boolean;
  cancelNote: string;
  steps: StepItem[];
}

function cancelNote(order: ViewOrder): string {
  switch (order.cancelReason) {
    case CancelReason.PAYMENT_EXPIRED:
      return "Đơn hàng đã hết hạn thanh toán và được hệ thống hủy tự động.";
    case CancelReason.SELLER_UNAVAILABLE: {
      const note =
        "Người bán không thể giao đơn hàng này nên hệ thống đã hủy đơn.";
      const back = [
        order.paidAt && order.totalAmount > 0 ? "số tiền đã thanh toán" : "",
        order.xuAmount > 0 ? "số xu đã dùng" : "",
      ]
        .filter(Boolean)
        .join(" và ");
      return back
        ? `${note} ${back.charAt(0).toUpperCase()}${back.slice(1)} sẽ được hoàn lại.`
        : note;
    }
    default:
      return "Tồn kho sản phẩm đã được hoàn lại cho người bán.";
  }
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
    isOnlinePending,
    payable: isOnlinePending && canPayAgain(order, now),
    confirming:
      order.status === OrderStatus.PENDING &&
      order.paymentMethod === PaymentMethod.NOT_NEEDED,
    cancelNote: cancelled ? cancelNote(order) : "",
    steps: orderSteps(order.status),
  };
}

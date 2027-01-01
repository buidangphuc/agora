import { formatDateTime } from "@/domain/dateTime";
import type { ViewOrder } from "@/lib/gateway/orders";
import { ParcelReason } from "@fe-platform/contract/platform/logistics/v1/logistics_pb";
import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { sellerCancelNote } from "@fe-platform/contract/views/cancelReasons";
import { labelOf } from "@fe-platform/contract/views/labels";
import {
  orderStateText,
  orderStatusText,
} from "@fe-platform/contract/views/orders";
import {
  SHIPPING_BRAND,
  type ViewTracking,
  parcelReasonText,
  parcelStateText,
} from "@fe-platform/contract/views/parcels";
import type { StepItem } from "@fe-platform/ui/adapters/Stepper";

export { getPaymentMethodText } from "@fe-platform/contract/views/payment";

/** Fulfilment steps for the Stepper; `aria-current="step"` marks the current one. */
export function fulfilmentSteps(order: ViewOrder): StepItem[] {
  const cash =
    order.paymentMethod === PaymentMethod.COD ||
    order.paymentMethod === PaymentMethod.UNSPECIFIED;
  const completed = order.status === OrderStatus.COMPLETED;
  const delivered = completed || Boolean(order.deliveredAt);
  const paid = {
    title: orderStatusText(OrderStatus.PAID),
    reached: Boolean(order.paidAt) || (cash && delivered),
  };
  const road = [
    {
      title: orderStatusText(OrderStatus.SHIPPED),
      reached: completed || order.status === OrderStatus.SHIPPED,
    },
    { title: labelOf("phrase", "ORDER_DELIVERED"), reached: delivered },
  ];
  const steps = [
    { title: orderStatusText(OrderStatus.PENDING), reached: true },
    ...(cash ? [...road, paid] : [paid, ...road]),
    { title: orderStatusText(OrderStatus.COMPLETED), reached: completed },
  ];
  const last = steps.map((s) => s.reached).lastIndexOf(true);
  return steps.map((s, i) => ({
    id: i + 1,
    title: s.title,
    status:
      completed || (s.reached && i < last)
        ? "complete"
        : i === last
          ? "current"
          : "upcoming",
  }));
}

export function orderTexts(order: ViewOrder) {
  return {
    state: orderStateText(order),
    cancelNote: sellerCancelNote(order),
    awaitsParcel: order.status === OrderStatus.SHIPPED && !order.deliveredAt,
  };
}

export function parcelTexts(parcel: ViewTracking) {
  return {
    carrier: SHIPPING_BRAND.vi,
    code: parcel.code,
    state: parcelStateText(parcel.state, "vi"),
    steps: parcel.steps.map((s) => ({
      title: parcelStateText(s.state, "vi"),
      description:
        s.reason === ParcelReason.UNSPECIFIED
          ? undefined
          : parcelReasonText(s.reason, "vi"),
      time: s.occurredAt ? formatDateTime(s.occurredAt) : "",
    })),
  };
}

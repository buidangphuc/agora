import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { labelOf } from "@fe-platform/contract/views/labels";

export function orderStatusLabel(status: OrderStatus): string {
  return labelOf("orderStatus", OrderStatus[status], "en");
}

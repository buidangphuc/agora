import type { ViewOrderReturn } from "@/lib/gateway/orders";
import { ReturnKind } from "@fe-platform/contract/platform/order/v1/order_pb";

export function returnLimit(
  orderTotal: number,
  returns: ViewOrderReturn[],
  directRefunded = 0,
) {
  if (returns.some((r) => r.kind !== ReturnKind.REFUND_ONLY)) return 0;
  return Math.max(orderTotal - directRefunded, 0);
}

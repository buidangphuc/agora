import type { ViewOrderReturn } from "@/lib/gateway/orders";
import { ReturnKind } from "@fe-platform/contract/platform/order/v1/order_pb";

export function returnLimit(orderTotal: number, returns: ViewOrderReturn[]) {
  if (returns.some((r) => r.kind !== ReturnKind.REFUND_ONLY)) return 0;
  const given = returns.reduce((sum, r) => sum + r.refundAmount, 0);
  return Math.max(orderTotal - given, 0);
}

import "server-only";

import {
  type ViewOrderReturn,
  mapReturn,
} from "@fe-platform/contract/views/orders";
export {
  type ViewOrderReturn,
  getReturnStatusText,
} from "@fe-platform/contract/views/orders";

import { gateway } from "./orders-shared.js";

// ---------------------------------------------------------------------------
// Post-purchase: returns / refunds
// ---------------------------------------------------------------------------

export async function createReturnRequest(
  orderId: string,
  reason: string,
  refundAmount: number,
): Promise<ViewOrderReturn> {
  const res = await gateway().order.createReturnRequest({
    orderId,
    reason,
    refundAmount: BigInt(refundAmount),
  });
  if (!res.returnRequest) throw new Error("create return request failed");
  return mapReturn(res.returnRequest);
}

/** The order's returns, newest first (buyer, seller or admin of the order). */
export async function listOrderReturns(
  orderId: string,
): Promise<ViewOrderReturn[]> {
  try {
    const res = await gateway().order.listOrderReturns({ orderId });
    return res.returns.map(mapReturn);
  } catch {
    return [];
  }
}

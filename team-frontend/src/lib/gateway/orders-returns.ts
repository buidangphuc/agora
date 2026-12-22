import "server-only";

import {
  type OrderReturn,
  ReturnStatus,
} from "@/generated/platform/order/v1/order_pb.js";
import { gateway } from "./orders-shared.js";

// ---------------------------------------------------------------------------
// Post-purchase: returns / refunds
// ---------------------------------------------------------------------------

export interface ViewOrderReturn {
  id: string;
  orderId: string;
  reason: string;
  refundAmount: number;
  status: ReturnStatus;
  statusText: string;
  canEscalate: boolean;
}

export function getReturnStatusText(s: ReturnStatus): string {
  switch (s) {
    case ReturnStatus.PENDING:
      return "Chờ duyệt";
    case ReturnStatus.APPROVED:
      return "Đã duyệt";
    case ReturnStatus.REJECTED:
      return "Đã từ chối";
    case ReturnStatus.REFUNDED:
      return "Đã hoàn tiền";
    default:
      return "Chưa xác định";
  }
}

function mapReturn(r: OrderReturn): ViewOrderReturn {
  return {
    id: r.id,
    orderId: r.orderId,
    reason: r.reason,
    refundAmount: Number(r.refundAmount),
    status: r.status,
    statusText: getReturnStatusText(r.status),
    canEscalate: r.canEscalate,
  };
}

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

export async function getReturnRequest(
  id: string,
): Promise<ViewOrderReturn | null> {
  try {
    const res = await gateway().order.getReturnRequest({ id });
    return res.returnRequest ? mapReturn(res.returnRequest) : null;
  } catch {
    return null;
  }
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

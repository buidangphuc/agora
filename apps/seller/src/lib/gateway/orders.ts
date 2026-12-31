import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";

import {
  type ViewOrder,
  type ViewOrderReturn,
  mapOrder,
  mapReturn,
} from "@fe-platform/contract/views/orders";
import {
  type ViewTracking,
  mapTracking,
} from "@fe-platform/contract/views/parcels";
export {
  type ViewOrder,
  type ViewOrderItem,
  type ViewOrderReturn,
  getReturnStatusText,
} from "@fe-platform/contract/views/orders";

import { ParcelDirection } from "@fe-platform/contract/platform/logistics/v1/logistics_pb";
import {
  OrderStatus,
  type ReturnDecision,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { makeClients } from "./client.js";
import { getToken } from "./session.js";

function gateway() {
  return makeClients(getToken());
}

export async function getOrder(id: string): Promise<ViewOrder | null> {
  try {
    const res = await gateway().order.getOrder({ id });
    return res.order ? mapOrder(res.order) : null;
  } catch {
    return null;
  }
}

/**
 * The seller's orders. A failed call yields [] unless `throwOnError` is set
 * (callers that must tell "no orders" from "could not load").
 */
export async function listSellerOrders(
  statusFilter: OrderStatus = OrderStatus.UNSPECIFIED,
  opts: { throwOnError?: boolean } = {},
): Promise<ViewOrder[]> {
  try {
    const res = await gateway().order.listSellerOrders({ statusFilter });
    return res.orders.map(mapOrder);
  } catch (err) {
    if (opts.throwOnError) throw err;
    return [];
  }
}

export interface SellerOrdersPage {
  orders: ViewOrder[];
  nextCursor: string;
  total: number;
  statusCounts: Partial<Record<OrderStatus, number>>;
}

/** One page of the seller's orders; errors are thrown to the caller. */
export async function listSellerOrdersPage(
  args: {
    statuses?: OrderStatus[];
    query?: string;
    cursor?: string;
    pageSize?: number;
  } = {},
): Promise<SellerOrdersPage> {
  const res = await gateway().order.listSellerOrders({
    statuses: args.statuses ?? [],
    query: args.query ?? "",
    page: { cursor: args.cursor ?? "", pageSize: args.pageSize ?? 20 },
  });
  const statusCounts: Partial<Record<OrderStatus, number>> = {};
  for (const c of res.statusCounts ?? []) {
    statusCounts[c.status] = Number(c.count);
  }
  return {
    orders: res.orders.map(mapOrder),
    nextCursor: res.page?.nextCursor ?? "",
    total: Number(res.page?.total ?? 0),
    statusCounts,
  };
}

export async function shipOrder(id: string): Promise<ViewOrder> {
  const res = await gateway().order.updateOrderStatus({
    id,
    status: OrderStatus.SHIPPED,
  });
  if (!res.order) throw new Error("update order status failed");
  return mapOrder(res.order);
}

// ---------------------------------------------------------------------------
// Post-purchase: parcel tracking + saga steps
// ---------------------------------------------------------------------------

export type TrackingResult =
  | { status: "ok"; parcel: ViewTracking }
  | { status: "waiting" }
  | { status: "unavailable" };

export async function getTracking(orderId: string): Promise<TrackingResult> {
  try {
    const res = await gateway().logistics.getTracking({
      by: { case: "orderId", value: orderId },
    });
    const parcel = mapTracking(res).find(
      (p) => p.direction === ParcelDirection.TO_BUYER,
    );
    return parcel ? { status: "ok", parcel } : { status: "waiting" };
  } catch (err) {
    return ConnectError.from(err).code === Code.NotFound
      ? { status: "waiting" }
      : { status: "unavailable" };
  }
}

// ---------------------------------------------------------------------------
// Post-purchase: returns / refunds
// ---------------------------------------------------------------------------

export async function decideReturn(
  returnId: string,
  decision: ReturnDecision,
): Promise<ViewOrderReturn> {
  const res = await gateway().order.decideReturn({ returnId, decision });
  if (!res.returnRequest) throw new Error("decide return failed");
  return mapReturn(res.returnRequest);
}

export async function reportCashPaid(
  returnId: string,
): Promise<ViewOrderReturn> {
  const res = await gateway().order.reportCashPaid({ returnId });
  if (!res.returnRequest) throw new Error("report cash paid failed");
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

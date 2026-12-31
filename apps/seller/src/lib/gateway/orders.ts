import "server-only";

import {
  type ViewOrder,
  type ViewOrderReturn,
  type ViewShipment,
  mapOrder,
  mapReturn,
  mapShipment,
} from "@fe-platform/contract/views/orders";
export {
  type ViewOrder,
  type ViewOrderItem,
  type ViewOrderReturn,
  type ViewShipment,
  type ViewShipmentCheckpoint,
  getReturnStatusText,
} from "@fe-platform/contract/views/orders";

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

export async function updateOrderStatus(
  id: string,
  status: OrderStatus,
  trackingNumber?: string,
): Promise<ViewOrder> {
  const res = await gateway().order.updateOrderStatus({
    id,
    status,
    trackingNumber: trackingNumber ?? "",
  });
  if (!res.order) throw new Error("update order status failed");
  return mapOrder(res.order);
}

// ---------------------------------------------------------------------------
// Post-purchase: shipment tracking timeline + saga steps
// ---------------------------------------------------------------------------

/** Fetch the shipment (carrier + checkpoints) for an order's tracking timeline.
 * Returns null when no shipment exists yet or the call fails. */
export async function getShipmentTracking(
  orderId: string,
): Promise<ViewShipment | null> {
  try {
    const res = await gateway().order.getShipmentTracking({ orderId });
    return res.shipment ? mapShipment(res.shipment) : null;
  } catch {
    return null;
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

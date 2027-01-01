import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";

import {
  CancelReason,
  OrderStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { type ViewOrder, gateway, mapOrder } from "./orders-shared.js";

export {
  type ConfirmedAddressInput,
  type CreateOrderOptions,
  type PreviewCheckoutInput,
  type ShopVoucherInput,
  type ViewCheckoutGroup,
  type ViewCheckoutPreview,
  type ViewCheckoutXu,
  type ViewVoucherQuote,
  calculateShippingFee,
  createOrder,
  previewCheckout,
} from "./orders-checkout.js";
export {
  type ViewOrderReturn,
  confirmCashReceived,
  createReturnRequest,
  getReturnStatusText,
  listOrderReturns,
} from "./orders-returns.js";
export type { ViewOrder, ViewOrderItem } from "./orders-shared.js";
export {
  type TrackingResult,
  type ViewSagaStep,
  type ViewTracking,
  type ViewTrackingStep,
  getSagaState,
  getTracking,
} from "./orders-tracking.js";

export async function getOrder(id: string): Promise<ViewOrder | null> {
  try {
    const res = await gateway().order.getOrder({ id });
    return res.order ? mapOrder(res.order) : null;
  } catch {
    return null;
  }
}

/** Outcome of loading one order, so a page can tell 403 / 404 / failure apart. */
export type OrderResult =
  | { kind: "ok"; order: ViewOrder }
  | { kind: "forbidden" }
  | { kind: "not_found" }
  | { kind: "error" };

export async function getOrderResult(id: string): Promise<OrderResult> {
  try {
    const res = await gateway().order.getOrder({ id });
    return res.order
      ? { kind: "ok", order: mapOrder(res.order) }
      : { kind: "not_found" };
  } catch (err) {
    if (err instanceof ConnectError) {
      if (err.code === Code.PermissionDenied) return { kind: "forbidden" };
      if (err.code === Code.NotFound) return { kind: "not_found" };
    }
    return { kind: "error" };
  }
}

export async function listBuyerOrders(
  statusFilter: OrderStatus = OrderStatus.UNSPECIFIED,
): Promise<ViewOrder[]> {
  try {
    const res = await gateway().order.listBuyerOrders({ statusFilter });
    return res.orders.map(mapOrder);
  } catch {
    return [];
  }
}

/** Like listBuyerOrders, but a failed load is distinguishable from "no orders". */
export async function listBuyerOrdersResult(): Promise<
  { ok: true; orders: ViewOrder[] } | { ok: false }
> {
  try {
    const res = await gateway().order.listBuyerOrders({
      statusFilter: OrderStatus.UNSPECIFIED,
    });
    return { ok: true, orders: res.orders.map(mapOrder) };
  } catch {
    return { ok: false };
  }
}

export async function cancelOrder(
  id: string,
  reason?: string,
  reasonCode?: CancelReason,
): Promise<ViewOrder> {
  const res = await gateway().order.cancelOrder({
    id,
    reason: reason ?? "",
    reasonCode: reasonCode ?? CancelReason.UNSPECIFIED,
  });
  if (!res.order) throw new Error("cancel order failed");
  return mapOrder(res.order);
}

/** Buyer confirms receipt of a SHIPPED order; the server completes it. */
export async function confirmReceipt(id: string): Promise<ViewOrder> {
  const res = await gateway().order.confirmReceipt({ id });
  if (!res.order) throw new Error("confirm receipt failed");
  return mapOrder(res.order);
}

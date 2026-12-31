import "server-only";

import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { errorMetadata, errorReason } from "@fe-platform/contract/errors";
import {
  OrderStatus,
  type ReturnDecision,
  ReturnKind,
  ReturnStatus,
  type SagaStepKind,
  type SagaStepStatus,
  UndoBearer,
  UndoChannel,
  type UndoMoneyState,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import {
  type ViewOrder,
  type ViewOrderReturn,
  type ViewShipment,
  fmtTs,
  isoTs,
  mapOrder,
  mapReturn,
  mapShipment,
} from "@fe-platform/contract/views/orders";
import { getPaymentMethodText } from "@fe-platform/contract/views/payment";

import type { RefundBearer } from "@/features/finance/domain/financeParams";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;
const REFUND_TIMEOUT_MS = 10_000;
const PAGE_SIZE = 20;
const CALL = { timeoutMs: TIMEOUT_MS };

export type OrderErrorStatus =
  | "unauthenticated"
  | "forbidden"
  | "not_found"
  | "refused"
  | "ship_from_unknown"
  | "tracking_code_not_accepted"
  | "unavailable";

export type OrderFailure = { status: OrderErrorStatus };

export interface StaffOrderRow {
  id: string;
  buyerId: string;
  sellerId: string;
  status: OrderStatus;
  totalAmount: number;
  paymentMethodText: string;
  itemCount: number;
  createdAt: string;
  paidAt: string;
}

export interface StaffReturnRow {
  id: string;
  orderId: string;
  buyerId: string;
  sellerId: string;
  reason: string;
  kind: ViewOrderReturn["kind"];
  refundAmount: number;
  status: ReturnStatus;
  createdAt: string;
  paidOnline: boolean;
  cashPart: number;
  moneyState: UndoMoneyState;
}

export interface OrderSagaStep {
  kind: SagaStepKind;
  status: SagaStepStatus;
  detail: string;
  at: string;
}

export interface OrderListFilters {
  orderId?: string;
  buyerId?: string;
  sellerId?: string;
  status?: OrderStatus;
  createdFrom?: Date;
  createdTo?: Date;
}

export interface ReturnListFilters {
  orderId?: string;
  buyerId?: string;
  sellerId?: string;
  status: ReturnStatus;
}

function failure(err: unknown): OrderErrorStatus {
  if (!(err instanceof ConnectError)) return "unavailable";
  switch (errorReason(err, "order")) {
    case "SHIP_FROM_UNKNOWN":
      return "ship_from_unknown";
    case "TRACKING_CODE_NOT_ACCEPTED":
      return "tracking_code_not_accepted";
  }
  switch (err.code) {
    case Code.Unauthenticated:
      return "unauthenticated";
    case Code.PermissionDenied:
      return "forbidden";
    case Code.NotFound:
      return "not_found";
    case Code.InvalidArgument:
    case Code.FailedPrecondition:
    case Code.AlreadyExists:
      return "refused";
    default:
      return "unavailable";
  }
}

async function call<T>(
  run: (clients: ReturnType<typeof makeClients>) => Promise<T>,
): Promise<T | OrderFailure> {
  try {
    return await run(makeClients(getToken()));
  } catch (err) {
    return { status: failure(err) };
  }
}

export function listStaffOrders(filters: OrderListFilters, cursor: string) {
  return call(async ({ order }) => {
    const res = await order.listOrdersForStaff(
      {
        orderId: filters.orderId ?? "",
        buyerId: filters.buyerId ?? "",
        sellerId: filters.sellerId ?? "",
        statuses: filters.status ? [filters.status] : [],
        createdFrom:
          filters.createdFrom && Timestamp.fromDate(filters.createdFrom),
        createdTo: filters.createdTo && Timestamp.fromDate(filters.createdTo),
        page: { cursor, pageSize: PAGE_SIZE },
      },
      CALL,
    );
    return {
      status: "ok" as const,
      nextCursor: res.page?.nextCursor ?? "",
      rows: res.orders.map(
        (o): StaffOrderRow => ({
          id: o.id,
          buyerId: o.buyerId,
          sellerId: o.sellerId,
          status: o.status,
          totalAmount: Number(o.totalAmount),
          paymentMethodText: getPaymentMethodText(o.paymentMethod),
          itemCount: o.itemCount,
          createdAt: isoTs(o.createdAt),
          paidAt: isoTs(o.paidAt),
        }),
      ),
    };
  });
}

export function listStaffReturns(filters: ReturnListFilters, cursor: string) {
  return call(async ({ order }) => {
    const res = await order.listReturnsForStaff(
      {
        orderId: filters.orderId ?? "",
        buyerId: filters.buyerId ?? "",
        sellerId: filters.sellerId ?? "",
        statuses: [filters.status],
        page: { cursor, pageSize: PAGE_SIZE },
      },
      CALL,
    );
    return {
      status: "ok" as const,
      nextCursor: res.page?.nextCursor ?? "",
      rows: res.returns.flatMap(({ returnRequest: r, paidOnline }) =>
        r
          ? [
              {
                id: r.id,
                orderId: r.orderId,
                buyerId: r.buyerId,
                sellerId: r.sellerId,
                reason: r.reason,
                kind: r.kind || ReturnKind.GOODS,
                refundAmount: Number(r.refundAmount),
                status: r.status,
                createdAt: isoTs(r.createdAt),
                paidOnline,
                cashPart: Number(r.cashPart),
                moneyState: r.moneyState,
              } satisfies StaffReturnRow,
            ]
          : [],
      ),
    };
  });
}

export function getStaffOrder(
  id: string,
): Promise<{ status: "ok"; order: ViewOrder } | OrderFailure> {
  return call(async ({ order }) => {
    const res = await order.getOrder({ id }, CALL);
    return res.order
      ? {
          status: "ok" as const,
          order: {
            ...mapOrder(res.order),
            paymentMethodText:
              res.order.paymentMethod === PaymentMethod.UNSPECIFIED
                ? "Chưa xác định"
                : getPaymentMethodText(res.order.paymentMethod),
          },
        }
      : { status: "not_found" as const };
  });
}

export function getOrderShipment(
  orderId: string,
): Promise<{ status: "ok"; shipment: ViewShipment } | OrderFailure> {
  return call(async ({ order }) => {
    const res = await order.getShipmentTracking({ orderId }, CALL);
    return res.shipment
      ? { status: "ok" as const, shipment: mapShipment(res.shipment) }
      : { status: "not_found" as const };
  });
}

export function getOrderSaga(
  orderId: string,
): Promise<{ status: "ok"; steps: OrderSagaStep[] } | OrderFailure> {
  return call(async ({ order }) => {
    const res = await order.getSagaState({ orderId }, CALL);
    return {
      status: "ok" as const,
      steps: res.steps.map((s) => ({
        kind: s.kind,
        status: s.stepStatus,
        detail: s.detail,
        at: fmtTs(s.timestamp),
      })),
    };
  });
}

export function listReturnsOfOrder(
  orderId: string,
): Promise<{ status: "ok"; returns: ViewOrderReturn[] } | OrderFailure> {
  return call(async ({ order }) => {
    const res = await order.listOrderReturns({ orderId }, CALL);
    return { status: "ok" as const, returns: res.returns.map(mapReturn) };
  });
}

export function createShipment(
  orderId: string,
  carrier: string,
  trackingCode: string,
) {
  return call(async ({ order }) => {
    await order.createShipment({ orderId, carrier, trackingCode }, CALL);
    return { status: "ok" as const };
  });
}

export function completeOrder(id: string) {
  return call(async ({ order }) => {
    await order.updateOrderStatus({ id, status: OrderStatus.COMPLETED }, CALL);
    return { status: "ok" as const };
  });
}

export function forceCancelOrder(orderId: string) {
  return call(async ({ order }) => {
    const res = await order.forceFailSaga({ orderId }, CALL);
    return { status: "ok" as const, released: res.success };
  });
}

export function decideReturn(returnId: string, decision: ReturnDecision) {
  return call(async ({ order }) => {
    await order.decideReturn({ returnId, decision }, CALL);
    return { status: "ok" as const };
  });
}

export function closeCashClaim(returnId: string, note: string) {
  return call(async ({ order }) => {
    await order.closeCashClaim({ returnId, note }, CALL);
    return { status: "ok" as const };
  });
}

export type GoodwillRefundResult =
  | { status: "ok"; cash?: { returnId: string; money: number } }
  | { status: "above_rest"; goodsLeft: number; shippingLeft: number }
  | {
      status:
        | "cancel_instead"
        | "not_refundable"
        | "id_taken"
        | "refused"
        | "invalid"
        | "not_found"
        | "unauthenticated"
        | "forbidden"
        | "unavailable"
        | "unknown";
    };

function goodwillFailure(err: unknown): GoodwillRefundResult {
  switch (errorReason(err, "order")) {
    case "REFUND_ABOVE_REST": {
      const left = errorMetadata(err, "order");
      return {
        status: "above_rest",
        goodsLeft: Number(left.goods_left) || 0,
        shippingLeft: Number(left.shipping_left) || 0,
      };
    }
    case "CANCEL_ORDER_INSTEAD":
      return { status: "cancel_instead" };
    case "ORDER_NOT_REFUNDABLE":
      return { status: "not_refundable" };
    case "REFUND_ID_TAKEN":
      return { status: "id_taken" };
  }
  switch (err instanceof ConnectError ? err.code : undefined) {
    case Code.FailedPrecondition:
      return { status: "refused" };
    case Code.InvalidArgument:
      return { status: "invalid" };
    case Code.NotFound:
      return { status: "not_found" };
    case Code.Unauthenticated:
      return { status: "unauthenticated" };
    case Code.PermissionDenied:
      return { status: "forbidden" };
    case Code.Unavailable:
      return { status: "unavailable" };
    default:
      return { status: "unknown" };
  }
}

export async function createGoodwillRefund(
  orderId: string,
  refundId: string,
  goods: number,
  shipping: number,
  note: string,
  bearer: RefundBearer,
): Promise<GoodwillRefundResult> {
  try {
    const res = await makeClients(getToken()).order.createGoodwillRefund(
      {
        orderId,
        refundId,
        goodsAmount: BigInt(goods),
        shippingAmount: BigInt(shipping),
        note,
        borneBy: bearer === "agora" ? UndoBearer.AGORA : UndoBearer.SELLER,
      },
      { timeoutMs: REFUND_TIMEOUT_MS },
    );
    if (res.channel !== UndoChannel.SELLER_CASH) return { status: "ok" };
    return {
      status: "ok",
      cash: { returnId: res.returnId, money: Number(res.money) },
    };
  } catch (err) {
    return goodwillFailure(err);
  }
}

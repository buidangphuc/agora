import "server-only";

import {
  type ReturnReason,
  UndoAction,
  type UndoChannel,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { type ViewUndo, mapUndo } from "@fe-platform/contract/views/undos";

import { gateway } from "./orders-shared.js";

export type { ViewUndo };

export type UndoList =
  | {
      status: "ok";
      undos: ViewUndo[];
      canRequestReturn: boolean;
      canCancel: boolean;
    }
  | { status: "unavailable" };

export interface ViewQuote {
  asked: number;
  money: number;
  xu: number;
  goods: number;
  shipping: number;
  channel: UndoChannel;
  goodsLeft: number;
  shippingLeft: number;
}

export type QuoteAsk =
  | { orderId: string; ask: "newReturn"; amount: number }
  | { orderId: string; ask: "cancel" };

export type QuoteResult =
  | { status: "ok"; quote: ViewQuote }
  | { status: "refused"; error: string }
  | { status: "unavailable" };

export async function listOrderUndos(orderId: string): Promise<UndoList> {
  try {
    const res = await gateway().order.listOrderUndos({ orderId });
    return {
      status: "ok",
      undos: res.undos.map(mapUndo),
      canRequestReturn: res.orderActions.includes(UndoAction.REQUEST_RETURN),
      canCancel: res.orderActions.includes(UndoAction.CANCEL_ORDER),
    };
  } catch {
    return { status: "unavailable" };
  }
}

export async function quoteUndo(ask: QuoteAsk): Promise<ViewQuote> {
  const res = await gateway().order.quoteUndo({
    orderId: ask.orderId,
    ask:
      ask.ask === "cancel"
        ? { case: "cancel", value: {} }
        : { case: "newReturn", value: { amount: BigInt(ask.amount) } },
  });
  return {
    asked: Number(res.askedValue),
    money: Number(res.money),
    xu: Number(res.xu),
    goods: Number(res.goodsValue),
    shipping: Number(res.shippingValue),
    channel: res.channel,
    goodsLeft: Number(res.goodsLeft),
    shippingLeft: Number(res.shippingLeft),
  };
}

export async function createReturnRequest(
  orderId: string,
  reason: string,
  refundAmount: number,
  reasonCode: ReturnReason,
): Promise<void> {
  const res = await gateway().order.createReturnRequest({
    orderId,
    reason,
    refundAmount: BigInt(refundAmount),
    reasonCode,
  });
  if (!res.returnRequest) throw new Error("create return request failed");
}

export async function confirmCashReceived(returnId: string): Promise<void> {
  const res = await gateway().order.confirmCashReceived({ returnId });
  if (!res.returnRequest) throw new Error("confirm cash received failed");
}

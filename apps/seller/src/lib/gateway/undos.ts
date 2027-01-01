import "server-only";

import {
  UndoAction,
  type UndoChannel,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { type ViewUndo, mapUndo } from "@fe-platform/contract/views/undos";
import { makeClients } from "./client.js";
import { getToken } from "./session.js";

export type UndoList =
  | {
      status: "ok";
      undos: ViewUndo[];
      canRequestReturn: boolean;
      canCancel: boolean;
    }
  | { status: "unavailable" };

export interface QuoteAsk {
  orderId: string;
  returnId: string;
}

export interface ViewQuote {
  asked: number;
  money: number;
  xu: number;
  goods: number;
  shipping: number;
  channel: UndoChannel;
  goodsLeft: number;
  shippingLeft: number;
  platformVoucher: number;
}

export type QuoteResult =
  | { status: "ok"; quote: ViewQuote }
  | { status: "refused"; error: string }
  | { status: "unavailable" };

function gateway() {
  return makeClients(getToken());
}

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

export async function quoteReturn(
  orderId: string,
  returnId: string,
): Promise<ViewQuote> {
  const res = await gateway().order.quoteUndo({
    orderId,
    ask: { case: "returnId", value: returnId },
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
    platformVoucher: Number(res.platformVoucher),
  };
}

export async function recordGoodsBack(
  returnId: string,
  lines: { orderItemId: string; quantity: number }[],
): Promise<void> {
  await gateway().order.recordGoodsBack({ returnId, lines });
}

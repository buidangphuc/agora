import "server-only";

import {
  ReturnKind,
  ReturnReason,
  UndoAction,
  type UndoChannel,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { alreadyAnswered } from "@fe-platform/contract/views/returnForm";
import {
  type ViewUndo,
  claimedWithoutGoods,
  mapUndo,
} from "@fe-platform/contract/views/undos";

import { gateway } from "./orders-shared.js";

export type { ViewUndo };

export type UndoList =
  | {
      status: "ok";
      undos: ViewUndo[];
      canRequestReturn: boolean;
      canCancel: boolean;
      claimedWithoutGoods: boolean;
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
  lines: { orderItemId: string; left: number }[];
  claimLimit: number;
  goodsBlocked: boolean;
}

export type ClaimContent =
  | {
      kind: "GOODS";
      reason: keyof typeof ReturnReason;
      lines: { orderItemId: string; quantity: number }[];
    }
  | {
      kind: "REFUND_ONLY";
      reason: keyof typeof ReturnReason;
      amount: number;
    };

export type QuoteAsk =
  | { orderId: string; ask: "newReturn"; claim: ClaimContent }
  | { orderId: string; ask: "whatIsLeft" }
  | { orderId: string; ask: "cancel" };

export type QuoteResult =
  | { status: "ok"; quote: ViewQuote }
  | { status: "refused"; error: string }
  | { status: "unavailable" };

export async function listOrderUndos(orderId: string): Promise<UndoList> {
  try {
    const res = await gateway().order.listOrderUndos({ orderId });
    const undos = res.undos.map(mapUndo);
    return {
      status: "ok",
      undos,
      canRequestReturn: res.orderActions.includes(UndoAction.REQUEST_RETURN),
      canCancel: res.orderActions.includes(UndoAction.CANCEL_ORDER),
      claimedWithoutGoods: undos.some(claimedWithoutGoods),
    };
  } catch {
    return { status: "unavailable" };
  }
}

function claimFields(claim: ClaimContent) {
  return {
    kind: ReturnKind[claim.kind],
    reasonCode: ReturnReason[claim.reason],
    ...(claim.kind === "GOODS"
      ? { lines: claim.lines }
      : { amount: BigInt(claim.amount) }),
  };
}

export async function quoteUndo(ask: QuoteAsk): Promise<ViewQuote> {
  const res = await gateway().order.quoteUndo({
    orderId: ask.orderId,
    ask:
      ask.ask === "cancel"
        ? { case: "cancel", value: {} }
        : {
            case: "newReturn",
            value: ask.ask === "whatIsLeft" ? {} : claimFields(ask.claim),
          },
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
    lines: res.lines.map((line) => ({
      orderItemId: line.orderItemId,
      left: line.quantityLeft,
    })),
    claimLimit: Number(res.claimLimit),
    goodsBlocked: res.goodsBlocked,
  };
}

export async function createReturnRequest(
  orderId: string,
  claim: ClaimContent,
  note: string,
  requestKey: string,
): Promise<{ repeated: boolean }> {
  const res = await gateway().order.createReturnRequest({
    orderId,
    reason: note,
    kind: ReturnKind[claim.kind],
    reasonCode: ReturnReason[claim.reason],
    ...(claim.kind === "GOODS"
      ? { lines: claim.lines }
      : { refundAmount: BigInt(claim.amount) }),
    requestKey,
  });
  if (!res.returnRequest) throw new Error("create return request failed");
  return { repeated: alreadyAnswered(res.returnRequest.status) };
}

export async function confirmCashReceived(returnId: string): Promise<void> {
  const res = await gateway().order.confirmCashReceived({ returnId });
  if (!res.returnRequest) throw new Error("confirm cash received failed");
}

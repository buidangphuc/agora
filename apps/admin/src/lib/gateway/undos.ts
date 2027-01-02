import { wordsOf } from "@/lib/gateway/words";
import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";
import { errorMetadata, errorReason } from "@fe-platform/contract/errors";
import {
  type CaseCloseReason,
  UndoChannel,
  UndoQueue,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { type ViewUndo, mapUndo } from "@fe-platform/contract/views/undos";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;
const PAGE_SIZE = 20;
const CALL = { timeoutMs: TIMEOUT_MS };

export type UndoList =
  | { status: "ok"; undos: ViewUndo[] }
  | { status: "unavailable" };

export type QuoteAsk = { orderId: string } & (
  | { returnId: string }
  | { goods: number; shipping: number }
);

export interface ViewQuote {
  asked: number;
  money: number;
  xu: number;
  goods: number;
  shipping: number;
  platformVoucher: number;
  channel: UndoChannel;
  goodsLeft: number;
  shippingLeft: number;
}

export type QuoteAnswer =
  | { status: "ok"; quote: ViewQuote }
  | {
      status: "refused";
      reason: string;
      goodsLeft: number;
      shippingLeft: number;
      words?: string;
    }
  | { status: "unauthenticated" | "unavailable" };

export interface UndoWorkRow {
  undo: ViewUndo;
  since: string;
  late: boolean;
}

export interface UndoQueueCountRow {
  queue: UndoQueue;
  count: number;
  oldestSince: string;
}

export type UndoWork =
  | {
      status: "ok";
      items: UndoWorkRow[];
      nextCursor: string;
      counts: UndoQueueCountRow[];
    }
  | { status: "unauthenticated" | "forbidden" | "unavailable" };

export type RetryResult = {
  status:
    | "ok"
    | "not_repeatable"
    | "unauthenticated"
    | "forbidden"
    | "not_found"
    | "unavailable";
  words?: string;
};

const codeOf = (err: unknown) =>
  err instanceof ConnectError ? err.code : undefined;

export async function listOrderUndos(orderId: string): Promise<UndoList> {
  try {
    const res = await makeClients(getToken()).order.listOrderUndos(
      { orderId },
      CALL,
    );
    return { status: "ok", undos: res.undos.map(mapUndo) };
  } catch {
    return { status: "unavailable" };
  }
}

export async function quoteUndo(ask: QuoteAsk): Promise<QuoteAnswer> {
  try {
    const res = await makeClients(getToken()).order.quoteUndo(
      {
        orderId: ask.orderId,
        ask:
          "returnId" in ask
            ? { case: "returnId", value: ask.returnId }
            : {
                case: "goodwill",
                value: {
                  goodsAmount: BigInt(ask.goods),
                  shippingAmount: BigInt(ask.shipping),
                },
              },
      },
      CALL,
    );
    return {
      status: "ok",
      quote: {
        asked: Number(res.askedValue),
        money: Number(res.money),
        xu: Number(res.xu),
        goods: Number(res.goodsValue),
        shipping: Number(res.shippingValue),
        platformVoucher: Number(res.platformVoucher),
        channel: res.channel,
        goodsLeft: Number(res.goodsLeft),
        shippingLeft: Number(res.shippingLeft),
      },
    };
  } catch (err) {
    switch (codeOf(err)) {
      case Code.FailedPrecondition:
      case Code.InvalidArgument: {
        const left = errorMetadata(err as ConnectError, "order");
        return {
          status: "refused",
          reason: errorReason(err as ConnectError, "order") ?? "",
          goodsLeft: Number(left.goods_left) || 0,
          shippingLeft: Number(left.shipping_left) || 0,
          words: wordsOf(err),
        };
      }
      case Code.Unauthenticated:
        return { status: "unauthenticated" };
      default:
        return { status: "unavailable" };
    }
  }
}

export async function listUndoWork(
  queue: UndoQueue,
  cursor: string,
): Promise<UndoWork> {
  try {
    const res = await makeClients(getToken()).order.listUndoWork(
      { queue, page: { cursor, pageSize: PAGE_SIZE } },
      CALL,
    );
    return {
      status: "ok",
      nextCursor: res.page?.nextCursor ?? "",
      counts: res.counts.map((c) => ({
        queue: c.queue,
        count: c.count,
        oldestSince: c.oldestSince?.toDate().toISOString() ?? "",
      })),
      items: res.items.flatMap((i) =>
        i.undo
          ? [
              {
                undo: mapUndo(i.undo),
                since: i.since?.toDate().toISOString() ?? "",
                late: i.late,
              },
            ]
          : [],
      ),
    };
  } catch (err) {
    switch (codeOf(err)) {
      case Code.Unauthenticated:
        return { status: "unauthenticated" };
      case Code.PermissionDenied:
        return { status: "forbidden" };
      default:
        return { status: "unavailable" };
    }
  }
}

export async function retryUndoBooking(undoId: string): Promise<RetryResult> {
  try {
    await makeClients(getToken()).order.retryUndoBooking({ undoId }, CALL);
    return { status: "ok" };
  } catch (err) {
    if (
      err instanceof ConnectError &&
      errorReason(err, "order") === "UNDO_NOT_REPEATABLE"
    ) {
      return { status: "not_repeatable", words: wordsOf(err) };
    }
    switch (codeOf(err)) {
      case Code.Unauthenticated:
        return { status: "unauthenticated", words: wordsOf(err) };
      case Code.PermissionDenied:
        return { status: "forbidden", words: wordsOf(err) };
      case Code.NotFound:
        return { status: "not_found", words: wordsOf(err) };
      default:
        return { status: "unavailable", words: wordsOf(err) };
    }
  }
}

export type CloseHoldResult = {
  status:
    | "ok"
    | "not_closable"
    | "unauthenticated"
    | "forbidden"
    | "not_found"
    | "unavailable";
  words?: string;
};

export async function closeDisputeHold(
  returnId: string,
  reasonCode: CaseCloseReason,
  note: string,
): Promise<CloseHoldResult> {
  try {
    await makeClients(getToken()).order.closeDisputeHold(
      { returnId, reasonCode, note },
      CALL,
    );
    return { status: "ok" };
  } catch (err) {
    if (
      err instanceof ConnectError &&
      errorReason(err, "order") === "DISPUTE_HOLD_NOT_CLOSABLE"
    ) {
      return { status: "not_closable", words: wordsOf(err) };
    }
    switch (codeOf(err)) {
      case Code.Unauthenticated:
        return { status: "unauthenticated", words: wordsOf(err) };
      case Code.PermissionDenied:
        return { status: "forbidden", words: wordsOf(err) };
      case Code.NotFound:
        return { status: "not_found", words: wordsOf(err) };
      default:
        return { status: "unavailable", words: wordsOf(err) };
    }
  }
}

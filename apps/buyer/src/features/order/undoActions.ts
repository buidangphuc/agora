"use server";

import { Code, ConnectError } from "@connectrpc/connect";

import {
  type QuoteAsk,
  type QuoteResult,
  quoteUndo,
} from "@/lib/gateway/undos";
import { orderErrorReason } from "@fe-platform/contract/order-errors";

import { buyerOrderError } from "./refusals";

const REFUSALS: readonly Code[] = [
  Code.FailedPrecondition,
  Code.InvalidArgument,
];

export async function quoteUndoAction(ask: QuoteAsk): Promise<QuoteResult> {
  try {
    return { status: "ok", quote: await quoteUndo(ask) };
  } catch (err: unknown) {
    const refused =
      orderErrorReason(err) !== "" &&
      REFUSALS.includes(ConnectError.from(err).code);
    return refused
      ? { status: "refused", error: buyerOrderError(err) }
      : { status: "unavailable" };
  }
}

import { wordsOf } from "@/lib/gateway/words";
import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";
import { errorReason } from "@fe-platform/contract/errors";
import type {
  AdjustmentReason,
  ReconciliationRule,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { makeClients } from "./client.js";
import { type ReadFailureResult, readFailure } from "./readFailure.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;
const PAGE_SIZE = 20;

export interface ReconciliationItemRef {
  rule: ReconciliationRule;
  subjectId: string;
}

export interface AdjustmentInput {
  key: string;
  sellerId: string;
  amount: number;
  reason: AdjustmentReason;
  expectedBalance: number;
  batchId?: string;
  item?: ReconciliationItemRef;
  alsoSettles?: ReconciliationItemRef[];
}

const REFUSALS = {
  ADJUSTMENT_KEY_TAKEN: "key_taken",
  ADJUSTMENT_TARGET_UNKNOWN: "target_unknown",
  ADJUSTMENT_ALREADY_MADE: "already_made",
  ADJUSTMENT_BOOKING_MISSING: "booking_missing",
  ADJUSTMENT_OTHER_ITEM_OPEN: "other_item_open",
  ADJUSTMENT_PAYOUT_OPEN: "payout_open",
  ADJUSTMENT_BALANCE_CHANGED: "balance_changed",
  ADJUSTMENT_ABOVE_DEBT: "above_debt",
  ADJUSTMENT_SELLER_ERASED: "seller_erased",
} as const;

type AdjustmentFailure =
  | (typeof REFUSALS)[keyof typeof REFUSALS]
  | "invalid"
  | "forbidden"
  | "unauthenticated"
  | "unavailable"
  | "unknown";

export type CreateAdjustmentResult =
  | {
      status: "ok";
      alreadyBooked: boolean;
      settledItems: ReconciliationItemRef[];
    }
  | { status: AdjustmentFailure; words?: string };

export interface AdjustmentRow {
  id: string;
  sellerId: string;
  orderId: string;
  amount: number;
  reason: AdjustmentReason;
  batchId: string;
  item: ReconciliationItemRef | null;
  createdAt: string;
}

export type ListAdjustmentsResult =
  | { status: "ok"; rows: AdjustmentRow[]; nextCursor: string }
  | ReadFailureResult;

const toRef = (item: ReconciliationItemRef): ReconciliationItemRef => ({
  rule: item.rule,
  subjectId: item.subjectId,
});

function createFailure(err: unknown): AdjustmentFailure {
  if (!(err instanceof ConnectError)) return "unknown";
  const reason = errorReason(err) ?? "";
  if (Object.hasOwn(REFUSALS, reason)) {
    return REFUSALS[reason as keyof typeof REFUSALS];
  }
  switch (err.code) {
    case Code.InvalidArgument:
      return "invalid";
    case Code.PermissionDenied:
      return "forbidden";
    case Code.Unauthenticated:
      return "unauthenticated";
    case Code.Unavailable:
      return "unavailable";
    default:
      return "unknown";
  }
}

function targetOf({ batchId, item }: AdjustmentInput) {
  if (batchId) {
    return { target: { case: "correctsBatchId" as const, value: batchId } };
  }
  return item ? { target: { case: "item" as const, value: toRef(item) } } : {};
}

export async function createAdjustment(
  input: AdjustmentInput,
): Promise<CreateAdjustmentResult> {
  try {
    const res = await makeClients(getToken()).payment.createAdjustment(
      {
        sellerId: input.sellerId,
        amount: BigInt(input.amount),
        reason: input.reason,
        idempotencyKey: input.key,
        expectedBalance: BigInt(input.expectedBalance),
        ...targetOf(input),
        alsoSettles: (input.alsoSettles ?? []).map(toRef),
      },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      alreadyBooked: res.alreadyBooked ?? false,
      settledItems: res.settledItems.map(toRef),
    };
  } catch (err) {
    return { status: createFailure(err), words: wordsOf(err) };
  }
}

export async function listAdjustments(
  sellerId: string,
  cursor: string,
): Promise<ListAdjustmentsResult> {
  try {
    const res = await makeClients(getToken()).payment.listAdjustments(
      { sellerId, page: { cursor, pageSize: PAGE_SIZE } },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      nextCursor: res.page?.nextCursor ?? "",
      rows: res.adjustments.map((a) => ({
        id: a.id,
        sellerId: a.sellerId,
        orderId: a.orderId,
        amount: Number(a.amount),
        reason: a.reason,
        batchId: a.correctsBatchId,
        item: a.item ? toRef(a.item) : null,
        createdAt: a.createdAt?.toDate().toISOString() ?? "",
      })),
    };
  } catch (err) {
    return readFailure(err);
  }
}

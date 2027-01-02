import { type Answer, answer } from "@/lib/gateway/words";
import "server-only";

import type { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { errorReason } from "@fe-platform/contract/errors";

import {
  PayoutFailure,
  PayoutOutcome,
  type PayoutQueueRow,
  PayoutRejectReason,
  PayoutStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;
const PAGE_SIZE = 20;

export type PayoutStatusName =
  | "PENDING"
  | "PROCESSING"
  | "COMPLETED"
  | "FAILED"
  | "REJECTED";

export type PayoutView = { status: PayoutStatusName } | { unclaimed: true };

export interface PayoutRow {
  id: string;
  sellerId: string;
  status: PayoutStatusName | "UNSPECIFIED";
  amount: number;
  bankCode: string;
  accountNumber: string;
  accountName: string;
  accountErased: boolean;
  createdAt: string;
  approvedAt: string;
  paidAt: string;
  transferCode: string;
  failure: PayoutFailure;
  rejectReason: PayoutRejectReason;
  unclaimed: boolean;
  sellerBalance: number;
  canApprove: boolean;
  moneyShort: boolean;
  sellerBanned: boolean;
  /** Paid by the platform for xu in the last 30 days. */
  xuIncome: number;
  xuSharePercent: number;
  needsReview: boolean;
}

export type PayoutDecision =
  | { outcome: "APPROVED"; releaseBanned: boolean }
  | { outcome: "COMPLETED" }
  | { outcome: "FAILED"; failure: PayoutFailure }
  | { outcome: "REJECTED"; rejectReason: PayoutRejectReason };

export type ListPayoutsResult =
  | { status: "ok"; rows: PayoutRow[]; nextCursor: string }
  | { status: "unauthenticated" | "forbidden" | "unavailable" };

export type ResolvePayoutStatus =
  | "ok"
  | "handled"
  | "changed"
  | "money_is_back"
  | "account_erased"
  | "balance_short"
  | "seller_banned"
  | "not_booked"
  | "refused"
  | "not_found"
  | "unauthenticated"
  | "forbidden"
  | "unavailable"
  | "unknown";

const REFUSALS: Record<string, ResolvePayoutStatus> = {
  PAYOUT_STATE_CHANGED: "changed",
  PAYOUT_MONEY_IS_BACK: "money_is_back",
  PAYOUT_ACCOUNT_ERASED: "account_erased",
  SELLER_BALANCE_SHORT: "balance_short",
  SELLER_BANNED: "seller_banned",
  PAYOUT_NOT_BOOKED: "not_booked",
};

function resolveFailure(err: unknown): ResolvePayoutStatus {
  if (!(err instanceof ConnectError)) return "unknown";
  switch (err.code) {
    case Code.Unauthenticated:
      return "unauthenticated";
    case Code.PermissionDenied:
      return "forbidden";
    case Code.NotFound:
      return "not_found";
    case Code.Unavailable:
      return "unavailable";
    case Code.InvalidArgument:
      return "refused";
    case Code.FailedPrecondition: {
      const reason = errorReason(err) ?? "";
      return Object.hasOwn(REFUSALS, reason) ? REFUSALS[reason] : "refused";
    }
    default:
      return "unknown";
  }
}

function toRow({ payout, ...row }: PayoutQueueRow): PayoutRow[] {
  if (!payout) return [];
  const iso = (at?: Timestamp) => at?.toDate().toISOString() ?? "";
  const status = PayoutStatus[payout.status] as PayoutRow["status"] | undefined;
  return [
    {
      id: payout.id,
      sellerId: payout.sellerId,
      status: status ?? "UNSPECIFIED",
      amount: Number(payout.amount),
      bankCode: payout.bankCode,
      accountNumber: payout.accountNumber,
      accountName: payout.accountName,
      accountErased: payout.accountErased ?? false,
      createdAt: iso(payout.createdAt),
      approvedAt: iso(payout.approvedAt),
      paidAt: iso(payout.paidAt),
      transferCode: payout.transferCode ?? "",
      failure: payout.failure ?? PayoutFailure.UNSPECIFIED,
      rejectReason: payout.rejectReason ?? PayoutRejectReason.UNSPECIFIED,
      unclaimed: payout.unclaimed ?? false,
      sellerBalance: Number(row.sellerBalance),
      canApprove: row.canApprove ?? false,
      moneyShort: row.moneyShort ?? false,
      sellerBanned: row.sellerBanned ?? false,
      xuIncome: Number(row.xuIncome) || 0,
      xuSharePercent: (row.xuShareBps ?? 0) / 100,
      needsReview: row.needsReview ?? false,
    },
  ];
}

async function readPayouts(
  filter:
    | { status: PayoutStatus }
    | { unclaimed: true }
    | { transferCode: string },
  cursor: string,
): Promise<ListPayoutsResult> {
  try {
    const res = await makeClients(getToken()).payment.listPayouts(
      { ...filter, page: { cursor, pageSize: PAGE_SIZE } },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      nextCursor: res.page?.nextCursor ?? "",
      rows: res.rows.flatMap(toRow),
    };
  } catch (err) {
    const status = resolveFailure(err);
    return {
      status:
        status === "unauthenticated" || status === "forbidden"
          ? status
          : "unavailable",
    };
  }
}

export function listPayouts(
  view: PayoutView,
  cursor: string,
): Promise<ListPayoutsResult> {
  return readPayouts(
    "unclaimed" in view ? view : { status: PayoutStatus[view.status] },
    cursor,
  );
}

export function findPayout(transferCode: string): Promise<ListPayoutsResult> {
  return readPayouts({ transferCode }, "");
}

function requestOf(decision: PayoutDecision) {
  switch (decision.outcome) {
    case "APPROVED":
      return {
        outcome: PayoutOutcome.APPROVED,
        ...(decision.releaseBanned ? { releaseBanned: true } : {}),
      };
    case "COMPLETED":
      return { outcome: PayoutOutcome.COMPLETED };
    case "FAILED":
      return { outcome: PayoutOutcome.FAILED, failure: decision.failure };
    case "REJECTED":
      return {
        outcome: PayoutOutcome.REJECTED,
        rejectReason: decision.rejectReason,
      };
  }
}

export async function resolvePayout(
  payoutId: string,
  decision: PayoutDecision,
): Promise<Answer<ResolvePayoutStatus>> {
  try {
    const res = await makeClients(getToken()).payment.resolvePayout(
      { payoutId, ...requestOf(decision) },
      { timeoutMs: TIMEOUT_MS },
    );
    return res.alreadyResolved ? "handled" : "ok";
  } catch (err) {
    return answer(resolveFailure(err), err);
  }
}

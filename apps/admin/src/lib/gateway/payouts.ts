import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";
import { errorReason } from "@fe-platform/contract/errors";

import {
  PayoutOutcome,
  PayoutStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;
const PAGE_SIZE = 20;

export type PayoutStatusName = "PENDING" | "COMPLETED" | "REJECTED";
export type PayoutOutcomeName = "COMPLETED" | "REJECTED";

export interface PayoutRow {
  id: string;
  sellerId: string;
  amount: number;
  bankCode: string;
  accountNumber: string;
  accountName: string;
  createdAt: string;
  sellerBalance: number;
  canComplete: boolean;
  /** Paid by the platform for xu in the last 30 days. */
  xuIncome: number;
  xuSharePercent: number;
  needsReview: boolean;
  sellerBanned?: boolean;
}

export type ListPayoutsResult =
  | { status: "ok"; rows: PayoutRow[]; nextCursor: string }
  | { status: "unauthenticated" | "forbidden" | "unavailable" };

export type ResolvePayoutStatus =
  | "ok"
  | "handled"
  | "balance_short"
  | "seller_banned"
  | "not_booked"
  | "refused"
  | "not_found"
  | "unauthenticated"
  | "forbidden"
  | "unavailable"
  | "unknown";

const OUTCOMES: Record<PayoutOutcomeName, PayoutOutcome> = {
  COMPLETED: PayoutOutcome.COMPLETED,
  REJECTED: PayoutOutcome.REJECTED,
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
      const reason = errorReason(err);
      if (reason === "PAYOUT_NOT_PENDING") return "handled";
      if (reason === "SELLER_BALANCE_SHORT") return "balance_short";
      if (reason === "SELLER_BANNED") return "seller_banned";
      if (reason === "PAYOUT_NOT_BOOKED") return "not_booked";
      return "refused";
    }
    default:
      return "unknown";
  }
}

export async function listPayouts(
  status: PayoutStatusName,
  cursor: string,
): Promise<ListPayoutsResult> {
  try {
    const res = await makeClients(getToken()).payment.listPayouts(
      { status: PayoutStatus[status], page: { cursor, pageSize: PAGE_SIZE } },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      nextCursor: res.page?.nextCursor ?? "",
      rows: res.rows.flatMap(({ payout, ...row }) =>
        payout
          ? [
              {
                id: payout.id,
                sellerId: payout.sellerId,
                amount: Number(payout.amount),
                bankCode: payout.bankCode,
                accountNumber: payout.accountNumber,
                accountName: payout.accountName,
                createdAt: payout.createdAt?.toDate().toISOString() ?? "",
                sellerBalance: Number(row.sellerBalance),
                canComplete: row.canComplete,
                xuIncome: Number(row.xuIncome) || 0,
                xuSharePercent: (row.xuShareBps ?? 0) / 100,
                needsReview: row.needsReview ?? false,
                sellerBanned: row.sellerBanned,
              },
            ]
          : [],
      ),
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

export async function resolvePayout(
  payoutId: string,
  outcome: PayoutOutcomeName,
  reason: string,
  releaseBanned = false,
): Promise<ResolvePayoutStatus> {
  try {
    const res = await makeClients(getToken()).payment.resolvePayout(
      {
        payoutId,
        outcome: OUTCOMES[outcome],
        reason,
        ...(releaseBanned ? { releaseBanned } : {}),
      },
      { timeoutMs: TIMEOUT_MS },
    );
    return res.alreadyResolved ? "handled" : "ok";
  } catch (err) {
    return resolveFailure(err);
  }
}

import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";

import {
  type PayoutFailure,
  type PayoutRejectReason,
  PayoutStatus,
  type SellerDebtCause,
  type WalletEntry,
  type WalletEntryStatus,
  type WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { formatDate } from "@/domain/dateTime";
import type {
  PayoutDetails,
  PayoutStatusName,
} from "@/features/seller/domain/payout";
import { makeClients } from "./client.js";
import { getToken } from "./session.js";

function formatDay(at: { seconds: bigint } | undefined): string {
  return at ? formatDate(Number(at.seconds) * 1000) : "";
}

function gateway() {
  return makeClients(getToken());
}

// ── Seller wallet (balance + ledger + payout) ───────────────────────────────

export interface ViewWalletEntry {
  id: string;
  sellerId: string;
  type: WalletTransactionType;
  amount: number;
  status: WalletEntryStatus;
  createdAt: string;
  orderId: string;
}

function mapWalletEntry(e: WalletEntry): ViewWalletEntry {
  return {
    id: e.id,
    sellerId: e.sellerId,
    type: e.entryType,
    amount: Number(e.amount),
    status: e.entryStatus,
    createdAt: formatDay(e.createdAt),
    orderId: e.orderId,
  };
}

export interface ViewWalletDebt {
  cause: SellerDebtCause;
  orderId: string;
  since: string;
}

export interface ViewWalletBalance {
  balance: number;
  withdrawable: number;
  held: number;
  debt: ViewWalletDebt | null;
}

export async function getWalletBalance(
  sellerId: string,
): Promise<ViewWalletBalance> {
  const res = await gateway().payment.getWalletBalance({ sellerId });
  return {
    balance: Number(res.balance),
    withdrawable: Number(res.withdrawable),
    held: Number(res.held),
    debt: res.debt
      ? {
          cause: res.debt.cause,
          orderId: res.debt.orderId,
          since: formatDay(res.debt.openedAt),
        }
      : null,
  };
}

const LEDGER_PAGE_SIZE = 20;

export interface LedgerPage {
  entries: ViewWalletEntry[];
  nextCursor: string;
}

export async function listLedgerEntries(
  sellerId: string,
  cursor: string,
): Promise<LedgerPage> {
  const res = await gateway().payment.listLedgerEntries({
    sellerId,
    page: { cursor, pageSize: LEDGER_PAGE_SIZE },
  });
  return {
    entries: res.entries.map(mapWalletEntry),
    nextCursor: res.page?.nextCursor ?? "",
  };
}

export async function requestPayout(
  sellerId: string,
  details: PayoutDetails,
  idempotencyKey: string,
): Promise<void> {
  await gateway().payment.requestPayout({
    sellerId,
    amount: BigInt(Math.max(0, Math.round(details.amount))),
    bankCode: details.bankCode,
    accountNumber: details.accountNumber,
    accountName: details.accountName,
    idempotencyKey,
  });
}

export interface ViewPayout {
  id: string;
  amount: number;
  bankCode: string;
  status: PayoutStatusName;
  failure: PayoutFailure;
  rejectReason: PayoutRejectReason;
  createdAt: string;
  paidAt: string;
  transferCode: string;
}

const PAYOUT_STATUS_NAMES: Record<PayoutStatus, PayoutStatusName> = {
  [PayoutStatus.UNSPECIFIED]: "UNKNOWN",
  [PayoutStatus.PENDING]: "PENDING",
  [PayoutStatus.PROCESSING]: "PROCESSING",
  [PayoutStatus.COMPLETED]: "COMPLETED",
  [PayoutStatus.REJECTED]: "REJECTED",
  [PayoutStatus.FAILED]: "FAILED",
};

export async function listPayoutHistory(
  sellerId: string,
): Promise<ViewPayout[]> {
  const res = await gateway().payment.listPayoutHistory({ sellerId });
  return res.payouts.map((p) => ({
    id: p.id,
    amount: Number(p.amount),
    bankCode: p.bankCode,
    status: PAYOUT_STATUS_NAMES[p.status] ?? "UNKNOWN",
    failure: p.failure,
    rejectReason: p.rejectReason,
    createdAt: formatDay(p.createdAt),
    paidAt: formatDay(p.paidAt),
    transferCode: p.transferCode,
  }));
}

export interface ViewStatement {
  entries: ViewWalletEntry[];
  totals: { type: WalletTransactionType; amount: number }[];
  net: number;
  commissionRatePercent: number;
  xuCredited: number;
  releasedAt: string;
  cash: { received: number; givenBack: number } | null;
}

export type StatementRead =
  | { status: "ok"; statement: ViewStatement }
  | { status: "none" }
  | { status: "unavailable" };

export async function getOrderStatement(
  orderId: string,
): Promise<StatementRead> {
  try {
    const res = await gateway().payment.getOrderStatement(
      { orderId },
      { timeoutMs: 2000 },
    );
    return {
      status: "ok",
      statement: {
        entries: res.entries.map(mapWalletEntry),
        totals: res.totals.map((t) => ({
          type: t.type,
          amount: Number(t.amount),
        })),
        net: Number(res.net),
        commissionRatePercent: res.commissionRateBps / 100,
        xuCredited: Number(res.xuCredited),
        releasedAt: formatDay(res.releasedAt),
        cash: res.cash
          ? {
              received: Number(res.cash.received),
              givenBack: Number(res.cash.givenBack),
            }
          : null,
      },
    };
  } catch (err) {
    if (err instanceof ConnectError && err.code === Code.NotFound) {
      return { status: "none" };
    }
    return { status: "unavailable" };
  }
}

export interface ViewOrderSettlement {
  credited: number;
  commission: number;
  commissionRatePercent: number;
  commissionReversed: number;
  refundDeducted: number;
  xuClawback: number;
  platformVoucherClawback: number;
  compensation: number;
  net: number;
}

/** Resolves null when the order is not settled yet; any other failure rejects. */
export async function getOrderSettlement(
  orderId: string,
): Promise<ViewOrderSettlement | null> {
  try {
    const res = await gateway().payment.getOrderSettlement(
      { orderId },
      { timeoutMs: 2000 },
    );
    return {
      credited: Number(res.credited),
      commission: Number(res.commission),
      commissionRatePercent: res.commissionRateBps / 100,
      commissionReversed: Number(res.commissionReversed),
      refundDeducted: Number(res.refundDeducted),
      xuClawback: Number(res.xuClawback) || 0,
      platformVoucherClawback: Number(res.platformVoucherClawback) || 0,
      compensation: Number(res.compensation) || 0,
      net: Number(res.net),
    };
  } catch (err) {
    if (err instanceof ConnectError && err.code === Code.NotFound) return null;
    throw err;
  }
}

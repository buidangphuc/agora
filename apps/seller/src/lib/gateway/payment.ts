import "server-only";

import {
  type ViewPaymentTransaction,
  mapTransaction,
} from "@fe-platform/contract/views/payment";
export {
  type ViewPaymentRefund,
  type ViewPaymentTransaction,
  getPaymentMethodText,
  getPaymentStatusText,
} from "@fe-platform/contract/views/payment";

import { Code, ConnectError } from "@connectrpc/connect";

import {
  PayoutStatus,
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

function gateway() {
  return makeClients(getToken());
}

export async function getPayment(
  id?: string,
  orderId?: string,
): Promise<ViewPaymentTransaction | null> {
  try {
    const res = await gateway().payment.getPayment({
      id: id ?? "",
      orderId: orderId ?? "",
    });
    return res.transaction ? mapTransaction(res.transaction) : null;
  } catch {
    return null;
  }
}

// ── Seller wallet (balance + ledger + payout) ───────────────────────────────

export interface ViewWalletEntry {
  id: string;
  sellerId: string;
  type: WalletTransactionType;
  amount: number;
  status: WalletEntryStatus;
  createdAt: string;
}

function mapWalletEntry(e: WalletEntry): ViewWalletEntry {
  let createdAt = "";
  if (e.createdAt) {
    createdAt = formatDate(Number(e.createdAt.seconds) * 1000);
  }
  return {
    id: e.id,
    sellerId: e.sellerId,
    type: e.entryType,
    amount: Number(e.amount),
    status: e.entryStatus,
    createdAt,
  };
}

export interface ViewWalletBalance {
  balance: number;
  withdrawable: number;
  held: number;
}

/** `throwOnError` surfaces a failed call instead of returning zeros. */
export async function getWalletBalance(
  sellerId: string,
  opts: { throwOnError?: boolean } = {},
): Promise<ViewWalletBalance> {
  try {
    const res = await gateway().payment.getWalletBalance({ sellerId });
    return {
      balance: Number(res.balance),
      withdrawable: Number(res.withdrawable),
      held: Number(res.held),
    };
  } catch (err) {
    if (opts.throwOnError) throw err;
    return { balance: 0, withdrawable: 0, held: 0 };
  }
}

/** `throwOnError` surfaces a failed call instead of returning []. */
export async function listLedgerEntries(
  sellerId: string,
  opts: { throwOnError?: boolean } = {},
): Promise<ViewWalletEntry[]> {
  try {
    const res = await gateway().payment.listLedgerEntries({
      sellerId,
      page: { cursor: "", pageSize: 30 },
    });
    return res.entries.map(mapWalletEntry);
  } catch (err) {
    if (opts.throwOnError) throw err;
    return [];
  }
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
  reason: string;
  createdAt: string;
}

const PAYOUT_STATUS_NAMES: Record<PayoutStatus, PayoutStatusName> = {
  [PayoutStatus.UNSPECIFIED]: "UNKNOWN",
  [PayoutStatus.PENDING]: "PENDING",
  [PayoutStatus.PROCESSING]: "PROCESSING",
  [PayoutStatus.COMPLETED]: "COMPLETED",
  [PayoutStatus.REJECTED]: "REJECTED",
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
    reason: p.resolutionReason,
    createdAt: p.createdAt
      ? formatDate(Number(p.createdAt.seconds) * 1000)
      : "",
  }));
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

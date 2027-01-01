import "server-only";

import type {
  SellerDebtCause,
  WalletEntry,
  WalletEntryStatus,
  WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { makeClients } from "./client.js";
import { type ReadFailureResult, readFailure } from "./readFailure.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;
const PAGE_SIZE = 20;

export interface LedgerRow {
  id: string;
  type: WalletTransactionType;
  status: WalletEntryStatus;
  amount: number;
  referenceId: string;
  createdAt: string;
  batchId: string;
  orderId: string;
  batchAmount: number;
}

export interface WalletDebtView {
  cause: SellerDebtCause;
  orderId: string;
  openedAt: string;
}

export type SellerBalanceResult =
  | {
      status: "ok";
      balance: number;
      withdrawable: number;
      held: number;
      heldForRulings: number;
      debt: WalletDebtView | null;
    }
  | ReadFailureResult;

export type SellerLedgerResult =
  | { status: "ok"; rows: LedgerRow[]; nextCursor: string }
  | ReadFailureResult;

export function toLedgerRow(e: WalletEntry): LedgerRow {
  return {
    id: e.id,
    type: e.entryType,
    status: e.entryStatus,
    amount: Number(e.amount),
    referenceId: e.referenceId,
    createdAt: e.createdAt?.toDate().toISOString() ?? "",
    batchId: e.batchId,
    orderId: e.orderId,
    batchAmount: Number(e.batchAmount),
  };
}

export async function getSellerBalance(
  sellerId: string,
): Promise<SellerBalanceResult> {
  try {
    const res = await makeClients(getToken()).payment.getWalletBalance(
      { sellerId },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      balance: Number(res.balance),
      withdrawable: Number(res.withdrawable),
      held: Number(res.held),
      heldForRulings: Number(res.heldForRulings),
      debt: res.debt
        ? {
            cause: res.debt.cause,
            orderId: res.debt.orderId,
            openedAt: res.debt.openedAt?.toDate().toISOString() ?? "",
          }
        : null,
    };
  } catch (err) {
    return readFailure(err);
  }
}

export async function listSellerLedger(
  sellerId: string,
  cursor: string,
): Promise<SellerLedgerResult> {
  try {
    const res = await makeClients(getToken()).payment.listLedgerEntries(
      { sellerId, page: { cursor, pageSize: PAGE_SIZE } },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      nextCursor: res.page?.nextCursor ?? "",
      rows: res.entries.map(toLedgerRow),
    };
  } catch (err) {
    return readFailure(err);
  }
}

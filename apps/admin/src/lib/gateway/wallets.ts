import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";
import type {
  WalletEntryStatus,
  WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { makeClients } from "./client.js";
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
}

type Failure = {
  status: "unauthenticated" | "forbidden" | "unavailable";
};

export type SellerBalanceResult =
  | { status: "ok"; balance: number; withdrawable: number; held: number }
  | Failure;

export type SellerLedgerResult =
  | { status: "ok"; rows: LedgerRow[]; nextCursor: string }
  | Failure;

function failure(err: unknown): Failure {
  const code = err instanceof ConnectError ? err.code : undefined;
  if (code === Code.Unauthenticated) return { status: "unauthenticated" };
  if (code === Code.PermissionDenied) return { status: "forbidden" };
  return { status: "unavailable" };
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
    };
  } catch (err) {
    return failure(err);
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
      rows: res.entries.map((e) => ({
        id: e.id,
        type: e.entryType,
        status: e.entryStatus,
        amount: Number(e.amount),
        referenceId: e.referenceId,
        createdAt: e.createdAt?.toDate().toISOString() ?? "",
      })),
    };
  } catch (err) {
    return failure(err);
  }
}

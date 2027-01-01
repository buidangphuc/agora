import "server-only";

import type { SellerDebtCause } from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { makeClients } from "./client.js";
import { type ReadFailureResult, readFailure } from "./readFailure.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;
const PAGE_SIZE = 20;

export interface DebtRow {
  id: string;
  sellerId: string;
  amount: number;
  peak: number;
  cause: SellerDebtCause;
  orderId: string;
  openedAt: string;
  openPayouts: number;
}

export type ListDebtsResult =
  | { status: "ok"; rows: DebtRow[]; nextCursor: string }
  | ReadFailureResult;

export async function listSellerDebts(
  cursor: string,
): Promise<ListDebtsResult> {
  try {
    const res = await makeClients(getToken()).payment.listSellerDebts(
      { page: { cursor, pageSize: PAGE_SIZE } },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      nextCursor: res.page?.nextCursor ?? "",
      rows: res.debts.map((d) => ({
        id: d.id,
        sellerId: d.sellerId,
        amount: Number(d.amount),
        peak: Number(d.peakAmount),
        cause: d.cause,
        orderId: d.orderId,
        openedAt: d.openedAt?.toDate().toISOString() ?? "",
        openPayouts: Number(d.openPayouts),
      })),
    };
  } catch (err) {
    return readFailure(err);
  }
}

import "server-only";

import type { ReconciliationRule } from "@fe-platform/contract/platform/payment/v1/payment_pb";

import type { ReconciliationItemRef } from "./adjustments.js";
import { makeClients } from "./client.js";
import { type ReadFailureResult, readFailure } from "./readFailure.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;
const PAGE_SIZE = 20;

export interface OpenItemRow {
  item: ReconciliationItemRef;
  sellerId: string;
  orderId: string;
  proposedAmount: number;
  bookingMissing: boolean;
  compareAgain: boolean;
  accountErased: boolean;
  otherItemFirst: boolean;
  firstSeen: string;
}

export type ListOpenItemsResult =
  | { status: "ok"; rows: OpenItemRow[]; nextCursor: string }
  | ReadFailureResult;

export async function listOpenItems(
  filter: { sellerId?: string; orderId?: string },
  cursor: string,
  pageSize = PAGE_SIZE,
): Promise<ListOpenItemsResult> {
  try {
    const res = await makeClients(getToken()).payment.listReconciliationItems(
      {
        sellerId: filter.sellerId ?? "",
        orderId: filter.orderId ?? "",
        page: { cursor, pageSize },
      },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      nextCursor: res.page?.nextCursor ?? "",
      rows: res.items.flatMap((row) =>
        row.item
          ? [
              {
                item: {
                  rule: row.item.rule as ReconciliationRule,
                  subjectId: row.item.subjectId,
                },
                sellerId: row.sellerId,
                orderId: row.orderId,
                proposedAmount: Number(row.proposedAmount),
                bookingMissing: row.bookingMissing,
                compareAgain: row.compareAgain,
                accountErased: row.accountErased,
                otherItemFirst: row.otherItemFirst,
                firstSeen: row.firstSeen?.toDate().toISOString() ?? "",
              },
            ]
          : [],
      ),
    };
  } catch (err) {
    return readFailure(err);
  }
}

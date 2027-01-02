import { type Answer, answer } from "@/lib/gateway/words";
import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";
import { errorReason } from "@fe-platform/contract/errors";
import {
  type ProviderRefundError,
  ProviderRefundResolution,
  ProviderRefundStatus,
  type RefundByHandReason,
  type UnmatchedMoneyReason,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;
const RESOLVE_TIMEOUT_MS = 10_000;
const PAGE_SIZE = 20;

export type RefundFilterName = "failed" | "unmatched" | "all";
export type RefundResolutionName = "RETRY" | "PAID_BY_HAND";

export interface ProviderRefundRow {
  id: string;
  amount: number;
  status: ProviderRefundStatus;
  orderId: string;
  unmatchedReason: UnmatchedMoneyReason;
  providerTxnId: string;
  tries: number;
  lastError: ProviderRefundError;
  paidByHand: boolean;
  note: string;
  bankReference: string;
  createdAt: string;
}

export type ListProviderRefundsResult =
  | { status: "ok"; rows: ProviderRefundRow[]; nextCursor: string }
  | { status: "unauthenticated" | "forbidden" | "unavailable" };

export type ResolveRefundStatus =
  | "ok"
  | "handled"
  | "already_paid"
  | "refused"
  | "not_found"
  | "unauthenticated"
  | "forbidden"
  | "unavailable"
  | "unknown";

function failure(err: unknown): Exclude<ResolveRefundStatus, "ok"> {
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
      if (reason === "REFUND_NOT_FAILED") return "handled";
      if (reason === "REFUND_ALREADY_PAID") return "already_paid";
      return "refused";
    }
    default:
      return "unknown";
  }
}

export async function listProviderRefunds(
  filter: RefundFilterName,
  cursor: string,
  orderId?: string,
): Promise<ListProviderRefundsResult> {
  try {
    const res = await makeClients(getToken()).payment.listProviderRefunds(
      {
        status:
          filter === "failed"
            ? ProviderRefundStatus.FAILED
            : ProviderRefundStatus.UNSPECIFIED,
        unmatchedOnly: filter === "unmatched",
        ...(orderId ? { orderId } : {}),
        page: { cursor, pageSize: PAGE_SIZE },
      },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      nextCursor: res.page?.nextCursor ?? "",
      rows: res.refunds.map((r) => ({
        id: r.id,
        amount: Number(r.amount),
        status: r.status,
        orderId: r.orderId,
        unmatchedReason: r.unmatchedReason,
        providerTxnId: r.providerTxnId,
        tries: r.tries,
        lastError: r.lastError,
        paidByHand: r.paidByHand,
        note: r.note,
        bankReference: r.bankReference,
        createdAt: r.createdAt?.toDate().toISOString() ?? "",
      })),
    };
  } catch (err) {
    const status = failure(err);
    return {
      status:
        status === "unauthenticated" || status === "forbidden"
          ? status
          : "unavailable",
    };
  }
}

export async function resolveProviderRefund(
  id: string,
  resolution: RefundResolutionName,
  note: string,
  bankReference: string,
  reason?: RefundByHandReason,
): Promise<Answer<ResolveRefundStatus>> {
  try {
    await makeClients(getToken()).payment.resolveProviderRefund(
      {
        id,
        resolution: ProviderRefundResolution[resolution],
        note,
        bankReference,
        reason,
      },
      { timeoutMs: RESOLVE_TIMEOUT_MS },
    );
    return "ok";
  } catch (err) {
    return answer(failure(err), err);
  }
}

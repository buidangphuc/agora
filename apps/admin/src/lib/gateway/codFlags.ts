import { type Answer, answer } from "@/lib/gateway/words";
import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";
import { errorReason } from "@fe-platform/contract/errors";
import {
  SellerCodFlagOutcome,
  SellerCodFlagStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;
const PAGE_SIZE = 20;

export type CodFlagStatusName = "OPEN" | "RESOLVED";
export type CodFlagOutcomeName = "DISMISSED" | "ACTIONED";

export interface CodFlagRow {
  id: string;
  sellerId: string;
  settled: number;
  delivered: number;
  windowStart: string;
  createdAt: string;
  outcome: CodFlagOutcomeName | "";
  note: string;
  returns: {
    id: string;
    orderId: string;
    amount: number;
    settledAt: string;
  }[];
}

export type ListCodFlagsResult =
  | { status: "ok"; rows: CodFlagRow[]; nextCursor: string }
  | { status: "unauthenticated" | "forbidden" | "unavailable" };

export type ResolveCodFlagStatus =
  | "ok"
  | "handled"
  | "refused"
  | "not_found"
  | "unauthenticated"
  | "forbidden"
  | "unavailable"
  | "unknown";

const OUTCOME_NAMES: Record<SellerCodFlagOutcome, CodFlagRow["outcome"]> = {
  [SellerCodFlagOutcome.UNSPECIFIED]: "",
  [SellerCodFlagOutcome.DISMISSED]: "DISMISSED",
  [SellerCodFlagOutcome.ACTIONED]: "ACTIONED",
};

const iso = (at?: { toDate(): Date }) => at?.toDate().toISOString() ?? "";

function failure(err: unknown): Exclude<ResolveCodFlagStatus, "ok"> {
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
    case Code.FailedPrecondition:
      return errorReason(err) === "COD_FLAG_NOT_OPEN" ? "handled" : "refused";
    default:
      return "unknown";
  }
}

export async function listCodFlags(
  status: CodFlagStatusName,
  cursor: string,
): Promise<ListCodFlagsResult> {
  try {
    const res = await makeClients(getToken()).order.listSellerCodFlags(
      {
        status: SellerCodFlagStatus[status],
        page: { cursor, pageSize: PAGE_SIZE },
      },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      nextCursor: res.page?.nextCursor ?? "",
      rows: res.flags.map((f) => ({
        id: f.id,
        sellerId: f.sellerId,
        settled: f.settledCount,
        delivered: f.deliveredCount,
        windowStart: iso(f.windowStart),
        createdAt: iso(f.createdAt),
        outcome: OUTCOME_NAMES[f.outcome] ?? "",
        note: f.note,
        returns: f.settledReturns.map((r) => ({
          id: r.returnId,
          orderId: r.orderId,
          amount: Number(r.refundAmount),
          settledAt: iso(r.settledAt),
        })),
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

export async function resolveCodFlag(
  id: string,
  outcome: CodFlagOutcomeName,
  note: string,
): Promise<Answer<ResolveCodFlagStatus>> {
  try {
    await makeClients(getToken()).order.resolveSellerCodFlag(
      { id, outcome: SellerCodFlagOutcome[outcome], note },
      { timeoutMs: TIMEOUT_MS },
    );
    return "ok";
  } catch (err) {
    return answer(failure(err), err);
  }
}

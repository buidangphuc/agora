import { wordsOf } from "@/lib/gateway/words";
import "server-only";

import {
  codeOf,
  errorMetadata,
  errorReason,
} from "@fe-platform/contract/errors";
import {
  type DisputeRulingName,
  type DisputeStatusName,
  type ViewDispute as SharedDispute,
  mapDispute as mapShared,
} from "@fe-platform/contract/views/disputes";
export type {
  DisputeRulingName,
  DisputeStatusName,
} from "@fe-platform/contract/views/disputes";
export type ViewDispute = SharedDispute & { evidenceLinks?: string[] };

import { Code } from "@connectrpc/connect";

import { PageRequest } from "@fe-platform/contract/platform/common/v1/common_pb";
import {
  DisputeRuling,
  DisputeStatus,
  GetDisputeRequest,
  ListDisputesRequest,
  ListOrderDisputesRequest,
  ResolveDisputeRequest,
} from "@fe-platform/contract/platform/engagement/v1/engagement_pb";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;

function mapDispute(d: Parameters<typeof mapShared>[0]): ViewDispute {
  return {
    ...mapShared(d),
    ...(d.evidenceLinks?.length ? { evidenceLinks: d.evidenceLinks } : {}),
  };
}
const PAGE_SIZE = 20;

const STATUS_BY_NAME: Record<DisputeStatusName, DisputeStatus> = {
  OPEN: DisputeStatus.OPEN,
  INVESTIGATING: DisputeStatus.INVESTIGATING,
  RESOLVED: DisputeStatus.RESOLVED,
  REJECTED: DisputeStatus.REJECTED,
};

export type ListDisputesResult =
  | { status: "ok"; disputes: ViewDispute[]; nextCursor: string }
  | { status: "unauthenticated" | "forbidden" | "unavailable" };

export function listDisputes(
  status: string | undefined,
  cursor: string,
): Promise<ListDisputesResult> {
  const wanted =
    status !== undefined && Object.hasOwn(STATUS_BY_NAME, status)
      ? STATUS_BY_NAME[status as DisputeStatusName]
      : DisputeStatus.OPEN;
  return fetchDisputes(wanted, cursor, "");
}

export function listDisputesOfUser(
  userId: string,
): Promise<ListDisputesResult> {
  return fetchDisputes(DisputeStatus.UNSPECIFIED, "", userId);
}

async function fetchDisputes(
  status: DisputeStatus,
  cursor: string,
  userId: string,
): Promise<ListDisputesResult> {
  try {
    const res = await makeClients(getToken()).engagement.listDisputes(
      new ListDisputesRequest({
        status,
        userId,
        page: new PageRequest({ cursor, pageSize: PAGE_SIZE }),
      }),
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      disputes: res.disputes.map((d) => mapDispute(d)),
      nextCursor: res.page?.nextCursor ?? "",
    };
  } catch (err) {
    switch (codeOf(err)) {
      case Code.Unauthenticated:
        return { status: "unauthenticated" };
      case Code.PermissionDenied:
        return { status: "forbidden" };
      default:
        return { status: "unavailable" };
    }
  }
}

export type OrderDisputes =
  | { status: "ok"; disputes: ViewDispute[] }
  | { status: "unauthenticated" | "unavailable" };

export async function listOrderDisputes(
  orderId: string,
): Promise<OrderDisputes> {
  try {
    const res = await makeClients(getToken()).engagement.listOrderDisputes(
      new ListOrderDisputesRequest({ orderId }),
      { timeoutMs: TIMEOUT_MS },
    );
    return { status: "ok", disputes: res.disputes.map((d) => mapDispute(d)) };
  } catch (err) {
    return codeOf(err) === Code.Unauthenticated
      ? { status: "unauthenticated" }
      : { status: "unavailable" };
  }
}

export type GetDisputeResult =
  | { status: "ok"; dispute: ViewDispute }
  | { status: "not_found" | "unauthenticated" | "forbidden" | "unavailable" };

export async function getDispute(id: string): Promise<GetDisputeResult> {
  try {
    const res = await makeClients(getToken()).engagement.getDispute(
      new GetDisputeRequest({ disputeId: id }),
      { timeoutMs: TIMEOUT_MS },
    );
    if (!res.dispute) return { status: "not_found" };
    return { status: "ok", dispute: mapDispute(res.dispute) };
  } catch (err) {
    switch (codeOf(err)) {
      case Code.NotFound:
        return { status: "not_found" };
      case Code.Unauthenticated:
        return { status: "unauthenticated" };
      case Code.PermissionDenied:
        return { status: "forbidden" };
      default:
        return { status: "unavailable" };
    }
  }
}

export type ResolveDisputeResult =
  | { status: "ok"; dispute: ViewDispute }
  | { status: "award_invalid"; limit: number; fixed: boolean; words?: string }
  | {
      status:
        | "failed_precondition"
        | "permission_denied"
        | "not_found"
        | "invalid_argument"
        | "unauthenticated"
        | "unavailable"
        | "timeout";
      words?: string;
    };

export async function resolveDispute(input: {
  disputeId: string;
  status: Exclude<DisputeStatusName, "OPEN">;
  resolution: string;
  ruling?: Exclude<DisputeRulingName, "">;
  awardedValue?: number;
}): Promise<ResolveDisputeResult> {
  try {
    const res = await makeClients(getToken()).engagement.resolveDispute(
      new ResolveDisputeRequest({
        disputeId: input.disputeId,
        status: STATUS_BY_NAME[input.status],
        resolution: input.resolution,
        ruling:
          input.ruling === "BUYER_FAVOUR"
            ? DisputeRuling.BUYER_FAVOUR
            : input.ruling === "SELLER_FAVOUR"
              ? DisputeRuling.SELLER_FAVOUR
              : DisputeRuling.UNSPECIFIED,
        awardedValue: BigInt(input.awardedValue ?? 0),
      }),
      { timeoutMs: TIMEOUT_MS },
    );
    if (!res.dispute) return { status: "unavailable" };
    return { status: "ok", dispute: mapDispute(res.dispute) };
  } catch (err) {
    switch (codeOf(err)) {
      case Code.FailedPrecondition:
        return { status: "failed_precondition", words: wordsOf(err) };
      case Code.PermissionDenied:
        return { status: "permission_denied", words: wordsOf(err) };
      case Code.NotFound:
        return { status: "not_found", words: wordsOf(err) };
      case Code.InvalidArgument: {
        if (errorReason(err, "engagement") !== "AWARD_INVALID") {
          return { status: "invalid_argument", words: wordsOf(err) };
        }
        const metadata = errorMetadata(err, "engagement");
        return {
          status: "award_invalid",
          limit: Number(metadata.award_limit ?? 0),
          fixed: metadata.award_fixed === "true",
          words: wordsOf(err),
        };
      }
      case Code.Unauthenticated:
        return { status: "unauthenticated", words: wordsOf(err) };
      case Code.DeadlineExceeded:
        return { status: "timeout", words: wordsOf(err) };
      default:
        return { status: "unavailable", words: wordsOf(err) };
    }
  }
}

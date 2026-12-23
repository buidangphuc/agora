import "server-only";

import { codeOf } from "@fe-platform/contract/errors";
import {
  type ViewDispute,
  mapDispute,
} from "@fe-platform/contract/views/disputes";
export type {
  DisputeRulingName,
  DisputeStatusName,
  ViewDispute,
} from "@fe-platform/contract/views/disputes";

import { Code } from "@connectrpc/connect";

import {
  CreateDisputeRequest,
  ListOrderDisputesRequest,
} from "@fe-platform/contract/platform/engagement/v1/engagement_pb";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;

export type CreateDisputeResult =
  | { status: "ok"; dispute: ViewDispute }
  | {
      status:
        | "failed_precondition"
        | "already_exists"
        | "permission_denied"
        | "not_found"
        | "invalid_argument"
        | "unauthenticated"
        | "unavailable";
    };

export async function createDispute(input: {
  orderId: string;
  defendantId: string;
  returnId: string;
  reason: string;
}): Promise<CreateDisputeResult> {
  try {
    const res = await makeClients(getToken()).engagement.createDispute(
      new CreateDisputeRequest({
        orderId: input.orderId,
        defendantId: input.defendantId,
        returnId: input.returnId,
        reason: input.reason,
      }),
      { timeoutMs: TIMEOUT_MS },
    );
    if (!res.dispute) return { status: "unavailable" };
    return { status: "ok", dispute: mapDispute(res.dispute) };
  } catch (err) {
    switch (codeOf(err)) {
      case Code.FailedPrecondition:
        return { status: "failed_precondition" };
      case Code.AlreadyExists:
        return { status: "already_exists" };
      case Code.PermissionDenied:
        return { status: "permission_denied" };
      case Code.NotFound:
        return { status: "not_found" };
      case Code.InvalidArgument:
        return { status: "invalid_argument" };
      case Code.Unauthenticated:
        return { status: "unauthenticated" };
      default:
        return { status: "unavailable" };
    }
  }
}

export type ListOrderDisputesResult =
  | { status: "ok"; disputes: ViewDispute[] }
  | { status: "unavailable" };

export async function listOrderDisputes(
  orderId: string,
): Promise<ListOrderDisputesResult> {
  try {
    const res = await makeClients(getToken()).engagement.listOrderDisputes(
      new ListOrderDisputesRequest({ orderId }),
      { timeoutMs: TIMEOUT_MS },
    );
    return { status: "ok", disputes: res.disputes.map(mapDispute) };
  } catch {
    return { status: "unavailable" };
  }
}

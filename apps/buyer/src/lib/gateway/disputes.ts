import { refusalText } from "@fe-platform/contract/views/refusals";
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
  DisputeReason,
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
      message?: string;
    };

export async function createDispute(input: {
  orderId: string;
  returnId: string;
  reason: string;
  reasonCode: string;
  evidenceKeys: string[];
}): Promise<CreateDisputeResult> {
  try {
    const res = await makeClients(getToken()).engagement.createDispute(
      new CreateDisputeRequest({
        orderId: input.orderId,
        returnId: input.returnId,
        reason: input.reason,
        reasonCode:
          DisputeReason[input.reasonCode as keyof typeof DisputeReason],
        evidenceUrls: input.evidenceKeys,
      }),
      { timeoutMs: TIMEOUT_MS },
    );
    if (!res.dispute) return { status: "unavailable" };
    return { status: "ok", dispute: mapDispute(res.dispute) };
  } catch (err) {
    const message = refusalText(err, "buyer");
    switch (codeOf(err)) {
      case Code.FailedPrecondition:
        return { status: "failed_precondition", message };
      case Code.AlreadyExists:
        return { status: "already_exists", message };
      case Code.PermissionDenied:
        return { status: "permission_denied", message };
      case Code.NotFound:
        return { status: "not_found", message };
      case Code.InvalidArgument:
        return { status: "invalid_argument", message };
      case Code.Unauthenticated:
        return { status: "unauthenticated", message };
      default:
        return { status: "unavailable", message };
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

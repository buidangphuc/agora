import "server-only";

import type { DisputeReason } from "@fe-platform/contract/platform/engagement/v1/engagement_pb";
import {
  type ViewDispute,
  mapDispute,
} from "@fe-platform/contract/views/disputes";
import { makeClients } from "./client.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;

export type SellerDispute = Pick<
  ViewDispute,
  "id" | "returnId" | "status" | "ruling" | "reason" | "createdAt"
> & { reasonCode: DisputeReason };

export type SellerDisputeRead =
  | { status: "ok"; disputes: SellerDispute[] }
  | { status: "unavailable" };

export async function listOrderDisputes(
  orderId: string,
): Promise<SellerDisputeRead> {
  try {
    const res = await makeClients(getToken()).engagement.listOrderDisputes(
      { orderId },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      disputes: res.disputes.map((dispute) => {
        const { id, returnId, status, ruling, reason, createdAt } =
          mapDispute(dispute);
        return {
          id,
          returnId,
          status,
          ruling,
          reason,
          createdAt,
          reasonCode: dispute.reasonCode,
        };
      }),
    };
  } catch {
    return { status: "unavailable" };
  }
}

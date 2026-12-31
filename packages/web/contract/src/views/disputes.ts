import {
  type Dispute,
  DisputeRuling,
  DisputeStatus,
} from "../generated/platform/engagement/v1/engagement_pb";
import { labelOf } from "./labels";

export type DisputeStatusName =
  | "OPEN"
  | "INVESTIGATING"
  | "RESOLVED"
  | "REJECTED";

export type DisputeRulingName = "" | "BUYER_FAVOUR" | "SELLER_FAVOUR";

export interface ViewDispute {
  id: string;
  orderId: string;
  claimantId: string;
  defendantId: string;
  reason: string;
  resolution: string;
  returnId: string;
  evidenceUrls: string[];
  status: DisputeStatusName | "UNKNOWN";
  statusText: string;
  ruling: DisputeRulingName;
  rulingText: string;
  createdAt: string;
}

const STATUS_NAMES: Record<DisputeStatus, ViewDispute["status"]> = {
  [DisputeStatus.UNSPECIFIED]: "UNKNOWN",
  [DisputeStatus.OPEN]: "OPEN",
  [DisputeStatus.INVESTIGATING]: "INVESTIGATING",
  [DisputeStatus.RESOLVED]: "RESOLVED",
  [DisputeStatus.REJECTED]: "REJECTED",
};

function rulingName(r: DisputeRuling): DisputeRulingName {
  if (r === DisputeRuling.BUYER_FAVOUR) return "BUYER_FAVOUR";
  if (r === DisputeRuling.SELLER_FAVOUR) return "SELLER_FAVOUR";
  return "";
}

export function mapDispute(d: Dispute): ViewDispute {
  const status = STATUS_NAMES[d.status] ?? "UNKNOWN";
  const ruling = rulingName(d.ruling);
  return {
    id: d.id,
    orderId: d.orderId,
    claimantId: d.claimantId,
    defendantId: d.defendantId,
    reason: d.reason,
    resolution: d.resolution,
    returnId: d.returnId,
    evidenceUrls: d.evidenceUrls ?? [],
    status,
    statusText: labelOf("disputeStatus", status),
    ruling,
    rulingText: ruling === "" ? "" : labelOf("disputeRuling", ruling),
    createdAt: d.createdAt ? d.createdAt.toDate().toISOString() : "",
  };
}

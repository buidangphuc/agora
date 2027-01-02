import {
  type Dispute,
  DisputeReason,
  DisputeRuling,
  DisputeStatus,
} from "../generated/platform/engagement/v1/engagement_pb";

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
  evidenceLinks?: string[];
  reasonCode?: keyof typeof DisputeReason | "";
  status: DisputeStatusName | "UNKNOWN";
  ruling: DisputeRulingName | "UNKNOWN";
  createdAt: string;
  awardedValue: number;
  awardLimit: number;
  awardFixed: boolean;
}

const STATUS_NAMES: Record<DisputeStatus, ViewDispute["status"]> = {
  [DisputeStatus.UNSPECIFIED]: "UNKNOWN",
  [DisputeStatus.OPEN]: "OPEN",
  [DisputeStatus.INVESTIGATING]: "INVESTIGATING",
  [DisputeStatus.RESOLVED]: "RESOLVED",
  [DisputeStatus.REJECTED]: "REJECTED",
};

function rulingName(r: DisputeRuling): ViewDispute["ruling"] {
  if (r === DisputeRuling.UNSPECIFIED) return "";
  if (r === DisputeRuling.BUYER_FAVOUR) return "BUYER_FAVOUR";
  if (r === DisputeRuling.SELLER_FAVOUR) return "SELLER_FAVOUR";
  return "UNKNOWN";
}

export function mapDispute(d: Dispute): ViewDispute {
  const status = STATUS_NAMES[d.status] ?? "UNKNOWN";
  return {
    id: d.id,
    orderId: d.orderId,
    claimantId: d.claimantId,
    defendantId: d.defendantId,
    reason: d.reason,
    resolution: d.resolution,
    returnId: d.returnId,
    evidenceUrls: d.evidenceUrls ?? [],
    evidenceLinks: d.evidenceLinks ?? [],
    reasonCode: d.reasonCode
      ? (DisputeReason[d.reasonCode] as keyof typeof DisputeReason)
      : "",
    status,
    ruling: rulingName(d.ruling),
    awardedValue: Number(d.awardedValue),
    awardLimit: Number(d.awardLimit),
    awardFixed: d.awardFixed,
    createdAt: d.createdAt ? d.createdAt.toDate().toISOString() : "",
  };
}

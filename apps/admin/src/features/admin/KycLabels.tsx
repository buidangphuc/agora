import type { KycSubmissionView } from "@/lib/gateway/kyc";
import {
  type KycDocumentType,
  KycRejectReason,
} from "@fe-platform/contract/platform/verification/v1/verification_pb";
import {
  kycDocumentTypeText,
  kycRejectReasonText,
} from "@fe-platform/contract/views/kyc";

import type { KycStatus } from "./domain/casesParams";

const STATUS_LABELS: Record<KycStatus, string> = {
  PENDING: "Chờ duyệt",
  VERIFIED: "Đã xác minh",
  REJECTED: "Đã từ chối",
};

export function KycDocumentTypeText({ type }: { type: KycDocumentType }) {
  return <>{kycDocumentTypeText(type)}</>;
}

export function KycStatusText({ item }: { item: KycSubmissionView }) {
  return (
    <span className="text-sm">
      {STATUS_LABELS[item.status]}
      {item.rejectReason !== KycRejectReason.UNSPECIFIED ? (
        <span className="block text-text-secondary">
          {kycRejectReasonText(item.rejectReason)}
        </span>
      ) : null}
    </span>
  );
}

import { kycMeaning } from "@/domain/statusMeaning";
import type { KycSubmissionView } from "@/lib/gateway/kyc";
import {
  type KycDocumentType,
  KycRejectReason,
} from "@fe-platform/contract/platform/verification/v1/verification_pb";
import {
  kycDocumentTypeText,
  kycRejectReasonText,
} from "@fe-platform/contract/views/kyc";
import { labelOf } from "@fe-platform/contract/views/labels";
import { StatusTag } from "@fe-platform/ui/adapters/StatusTag";

export function KycDocumentTypeText({ type }: { type: KycDocumentType }) {
  return <>{kycDocumentTypeText(type)}</>;
}

export function KycStatusText({ item }: { item: KycSubmissionView }) {
  return (
    <span className="text-sm">
      <StatusTag meaning={kycMeaning(item.status)}>
        {labelOf("verificationStatus", item.status)}
      </StatusTag>
      {item.rejectReason !== KycRejectReason.UNSPECIFIED ? (
        <span className="block text-text-secondary">
          {kycRejectReasonText(item.rejectReason)}
        </span>
      ) : null}
    </span>
  );
}

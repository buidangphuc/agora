import {
  KycDocumentType,
  KycRejectReason,
} from "../generated/platform/verification/v1/verification_pb";
import { type Language, labelOf } from "./labels";

export const KYC_DOCUMENT_TYPES: readonly KycDocumentType[] = [
  KycDocumentType.NATIONAL_ID,
  KycDocumentType.PASSPORT,
  KycDocumentType.BUSINESS_LICENSE,
];

export const KYC_REJECT_REASONS: readonly KycRejectReason[] = [
  KycRejectReason.DOCUMENT_UNREADABLE,
  KycRejectReason.DOCUMENT_EXPIRED,
  KycRejectReason.DOCUMENT_MISMATCH,
  KycRejectReason.DOCUMENT_TYPE_INVALID,
  KycRejectReason.SUSPECTED_FRAUD,
  KycRejectReason.OTHER,
];

export function kycDocumentTypeText(
  type: KycDocumentType,
  language?: Language,
): string {
  return labelOf("kycDocumentType", KycDocumentType[type], language);
}

export function kycRejectReasonText(
  reason: KycRejectReason,
  language?: Language,
): string {
  return labelOf("kycRejectReason", KycRejectReason[reason], language);
}

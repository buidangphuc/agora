import {
  KycDocumentType,
  KycRejectReason,
} from "../generated/platform/verification/v1/verification_pb";

const DOCUMENT_TYPE_TEXTS: Record<KycDocumentType, string> = {
  [KycDocumentType.UNSPECIFIED]: "Loại giấy tờ không xác định",
  [KycDocumentType.NATIONAL_ID]: "Căn cước công dân",
  [KycDocumentType.PASSPORT]: "Hộ chiếu",
  [KycDocumentType.BUSINESS_LICENSE]: "Giấy phép kinh doanh",
};

const REJECT_REASON_TEXTS: Record<KycRejectReason, string> = {
  [KycRejectReason.UNSPECIFIED]: "Lý do không xác định",
  [KycRejectReason.DOCUMENT_UNREADABLE]: "Giấy tờ không đọc được",
  [KycRejectReason.DOCUMENT_EXPIRED]: "Giấy tờ đã hết hạn",
  [KycRejectReason.DOCUMENT_MISMATCH]: "Giấy tờ không khớp thông tin",
  [KycRejectReason.DOCUMENT_TYPE_INVALID]: "Loại giấy tờ không hợp lệ",
  [KycRejectReason.SUSPECTED_FRAUD]: "Nghi ngờ gian lận",
  [KycRejectReason.OTHER]: "Lý do khác",
};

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

export function kycDocumentTypeText(type: KycDocumentType): string {
  return (
    DOCUMENT_TYPE_TEXTS[type] ??
    DOCUMENT_TYPE_TEXTS[KycDocumentType.UNSPECIFIED]
  );
}

export function kycRejectReasonText(reason: KycRejectReason): string {
  return (
    REJECT_REASON_TEXTS[reason] ??
    REJECT_REASON_TEXTS[KycRejectReason.UNSPECIFIED]
  );
}

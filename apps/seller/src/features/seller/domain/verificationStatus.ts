import {
  KycRejectReason,
  VerificationStatus,
} from "@fe-platform/contract/platform/verification/v1/verification_pb";
import { labelOf } from "@fe-platform/contract/views/labels";

export const MAX_KYC_FILES = 3;
export const MAX_KYC_FILE_BYTES = 5 * 1024 * 1024;
export const KYC_ACCEPTED_TYPES = [
  "image/jpeg",
  "image/png",
  "application/pdf",
];

export function rejectReasonText(reason: KycRejectReason): string {
  return labelOf("kycRejectAdvice", KycRejectReason[reason]);
}

export function verificationStatusLabel(status: VerificationStatus): string {
  return labelOf("verificationStatus", VerificationStatus[status]);
}

export interface KycFileLike {
  name: string;
  type: string;
  size: number;
}

export interface KycValidation {
  ok: boolean;
  fileErrors: (string | null)[];
  limitError: string | null;
}

export function validateKycFile(file: KycFileLike): string | null {
  if (!KYC_ACCEPTED_TYPES.includes(file.type))
    return "Chỉ nhận JPG, PNG hoặc PDF";
  if (file.size <= 0) return "Tệp rỗng";
  if (file.size > MAX_KYC_FILE_BYTES) return "Tệp tối đa 5 MiB";
  return null;
}

export function validateKycFiles(files: KycFileLike[]): KycValidation {
  if (files.length > MAX_KYC_FILES) {
    return {
      ok: false,
      fileErrors: files.map(() => null),
      limitError: `Tối đa ${MAX_KYC_FILES} tệp`,
    };
  }
  const fileErrors = files.map(validateKycFile);
  return {
    ok: files.length > 0 && fileErrors.every((e) => e === null),
    fileErrors,
    limitError: null,
  };
}

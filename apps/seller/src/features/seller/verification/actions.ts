"use server";

import { refusalText } from "@fe-platform/contract/views/refusals";
import { revalidatePath } from "next/cache";

import { Code, ConnectError } from "@connectrpc/connect";

import { type ActionResult, fail, ok } from "@/lib/action-result";
import { createKycUploadUrl, submitKyc } from "@/lib/gateway/verification";

import type { KycDocumentType } from "@fe-platform/contract/platform/verification/v1/verification_pb";
import { KYC_DOCUMENT_TYPES } from "@fe-platform/contract/views/kyc";

import {
  KYC_ACCEPTED_TYPES,
  MAX_KYC_FILE_BYTES,
} from "../domain/verificationStatus";

const UPLOAD_FAILED = "Tải tệp thất bại, vui lòng thử lại";

export async function createKycUploadUrlAction(
  contentType: string,
  sizeBytes: number,
): Promise<ActionResult<{ uploadUrl: string; docRef: string }>> {
  if (
    !KYC_ACCEPTED_TYPES.includes(contentType) ||
    !Number.isInteger(sizeBytes) ||
    sizeBytes <= 0 ||
    sizeBytes > MAX_KYC_FILE_BYTES
  ) {
    return fail("Tệp không hợp lệ");
  }
  try {
    const res = await createKycUploadUrl(contentType, sizeBytes);
    return ok({ uploadUrl: res.uploadUrl, docRef: res.docRef });
  } catch (err) {
    return fail(refusalText(err, "seller") ?? UPLOAD_FAILED);
  }
}

export async function submitKycAction(
  documentType: KycDocumentType,
  docRefs: string[],
): Promise<ActionResult> {
  if (!KYC_DOCUMENT_TYPES.includes(documentType))
    return fail("Vui lòng chọn loại giấy tờ");
  if (docRefs.length === 0) return fail("Vui lòng chọn tệp để gửi");
  const [first, ...rest] = docRefs;
  try {
    await submitKyc(documentType, first, rest);
  } catch (err: unknown) {
    const refusal = refusalText(err, "seller");
    if (refusal) return fail(refusal);
    if (
      err instanceof ConnectError &&
      (err.code === Code.InvalidArgument || err.code === Code.PermissionDenied)
    ) {
      return fail("Hồ sơ không hợp lệ, vui lòng tải lại tệp");
    }
    return fail("Gửi hồ sơ thất bại, vui lòng thử lại");
  }
  revalidatePath("/seller/verification");
  return ok();
}

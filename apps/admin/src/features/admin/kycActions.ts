"use server";

import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import { getKycDocumentUrl, reviewKyc } from "@/lib/gateway/kyc";
import { requirePermission } from "@/lib/gateway/permission";
import { KycRejectReason } from "@fe-platform/contract/platform/verification/v1/verification_pb";
import { KYC_REJECT_REASONS } from "@fe-platform/contract/views/kyc";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export type ViewKycDocumentResult =
  | { ok: true; url: string; expiresAt: string }
  | { ok: false; error: string; documentChanged?: true };

export type ReviewKycActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string; documentChanged?: true };

const PATH = "/admin/kyc";
const PERM = NO_PERMISSION;
const DOCUMENT_CHANGED = {
  ok: false,
  error: "Tài liệu đã thay đổi hoặc bị xóa sau khi gửi.",
  documentChanged: true,
} as const;
const BAD_INPUT = "Dữ liệu không hợp lệ; hồ sơ không thay đổi.";

function field(fd: FormData, key: string): string {
  const v = fd.get(key);
  return typeof v === "string" ? v : "";
}

function holds(permission: "kyc.open_document" | "kyc.decide"): boolean {
  const { principal, allowed } = requirePermission(permission);
  if (!principal) redirectGuestToLogin(PATH);
  return allowed;
}

export async function viewKycDocumentAction(
  formData: FormData,
): Promise<ViewKycDocumentResult> {
  if (!holds("kyc.open_document")) return { ok: false, error: PERM };

  const id = field(formData, "submissionId").trim();
  const rawIndex = field(formData, "index");
  if (!id || !/^\d+$/.test(rawIndex)) {
    return { ok: false, error: "Không tìm thấy tài liệu này." };
  }

  let res: Awaited<ReturnType<typeof getKycDocumentUrl>>;
  try {
    res = await getKycDocumentUrl(id, Number(rawIndex));
  } catch {
    res = { status: "unavailable" };
  }
  switch (res.status) {
    case "ok":
      return { ok: true, url: res.url, expiresAt: res.expiresAt };
    case "unauthenticated":
      return redirectGuestToLogin(PATH);
    case "forbidden":
      return { ok: false, error: PERM };
    case "document_changed":
      return DOCUMENT_CHANGED;
    case "not_found":
    case "invalid":
      return { ok: false, error: "Không tìm thấy tài liệu này." };
    default:
      return {
        ok: false,
        error:
          "Không ghi được nhật ký truy cập nên chưa mở được tài liệu. Vui lòng thử lại sau.",
      };
  }
}

export async function reviewKycAction(
  formData: FormData,
): Promise<ReviewKycActionResult> {
  if (!holds("kyc.decide")) return { ok: false, error: PERM };

  const id = field(formData, "submissionId").trim();
  const decision = field(formData, "decision");
  const reason = Number(field(formData, "reason")) as KycRejectReason;
  if (!id || (decision !== "approve" && decision !== "reject")) {
    return { ok: false, error: BAD_INPUT };
  }
  if (decision === "reject" && !KYC_REJECT_REASONS.includes(reason)) {
    return { ok: false, error: BAD_INPUT };
  }

  let res: Awaited<ReturnType<typeof reviewKyc>>;
  try {
    res = await reviewKyc(
      id,
      decision,
      decision === "approve" ? KycRejectReason.UNSPECIFIED : reason,
    );
  } catch {
    res = { status: "unavailable" };
  }
  if ("words" in res && res.words) {
    return res.status === "document_changed"
      ? { ...DOCUMENT_CHANGED, error: res.words }
      : { ok: false, error: res.words };
  }
  switch (res.status) {
    case "ok":
      revalidatePath(PATH);
      return {
        ok: true,
        message:
          decision === "approve"
            ? "Đã duyệt hồ sơ xác minh."
            : "Đã từ chối hồ sơ xác minh.",
      };
    case "unauthenticated":
      return redirectGuestToLogin(PATH);
    case "forbidden":
      return {
        ok: false,
        error:
          "Bạn không thể xử lý hồ sơ của chính mình hoặc không có quyền thực hiện thao tác này.",
      };
    case "document_changed":
      return DOCUMENT_CHANGED;
    case "failed_precondition":
      return {
        ok: false,
        error: "Hồ sơ đã được xử lý hoặc không còn ở trạng thái chờ.",
      };
    case "not_found":
    case "invalid":
      return { ok: false, error: BAD_INPUT };
    default:
      return {
        ok: false,
        error: "Không xử lý được hồ sơ. Vui lòng thử lại sau.",
      };
  }
}

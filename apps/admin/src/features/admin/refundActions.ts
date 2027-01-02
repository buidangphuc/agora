"use server";

import { read, wordsFor } from "@/lib/gateway/words";
import { revalidatePath } from "next/cache";

import { isReason, noteError } from "@/domain/reasonCodes";
import { requirePermission } from "@/lib/gateway/permission";
import {
  type RefundResolutionName,
  type ResolveRefundStatus,
  resolveProviderRefund,
} from "@/lib/gateway/providerRefunds";
import { RefundByHandReason } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { REFUND_NOTE_MAX, bankReferenceError } from "./domain/refundParams";

export type ResolveRefundActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string; handled?: true };

const PATH = "/admin/payouts/refunds";
const PERM = "Bạn không có quyền thực hiện thao tác này.";
const REFUSED = "Dữ liệu không hợp lệ; khoản hoàn tiền không thay đổi.";

const DONE: Record<RefundResolutionName, string> = {
  RETRY: "Đã đưa khoản hoàn tiền vào hàng đợi gửi lại.",
  PAID_BY_HAND: "Đã ghi nhận trả tiền thủ công.",
};

const FAILED: Record<
  Exclude<ResolveRefundStatus, "ok" | "unauthenticated">,
  string
> = {
  handled: "Khoản hoàn tiền này đã được xử lý.",
  already_paid: wordsFor("payment/REFUND_ALREADY_PAID"),
  refused: REFUSED,
  not_found: "Không tìm thấy khoản hoàn tiền này.",
  forbidden: PERM,
  unavailable:
    "Đơn vị thanh toán hoặc nhật ký kiểm toán đang gián đoạn. Chưa có gì thay đổi, vui lòng thử lại sau.",
  unknown: "Chưa nhận được kết quả. Vui lòng tải lại trang để kiểm tra.",
};

async function resolve(
  id: string,
  resolution: RefundResolutionName,
  note: string,
  bankReference: string,
  reason?: RefundByHandReason,
): Promise<ResolveRefundActionResult> {
  const { principal, allowed } = requirePermission("refund.decide");
  if (!principal) return redirectGuestToLogin(PATH);
  if (!allowed) return { ok: false, error: PERM };
  if (typeof id !== "string" || !id) return { ok: false, error: REFUSED };
  const { status, words } = read(
    await resolveProviderRefund(id, resolution, note, bankReference, reason),
  );
  if (status === "unauthenticated") return redirectGuestToLogin(PATH);
  if (status === "ok" || status === "handled" || status === "already_paid") {
    revalidatePath(PATH);
  }
  if (status === "ok") return { ok: true, message: DONE[resolution] };
  return status === "handled" || status === "already_paid"
    ? { ok: false, handled: true, error: words ?? FAILED[status] }
    : { ok: false, error: words ?? FAILED[status] };
}

export async function retryRefundAction(
  id: string,
): Promise<ResolveRefundActionResult> {
  return resolve(id, "RETRY", "", "");
}

export async function refundPaidByHandAction(
  id: string,
  reason: RefundByHandReason,
  note: string,
  bankReference: string,
): Promise<ResolveRefundActionResult> {
  const invalid =
    isReason(RefundByHandReason, reason) &&
    typeof note === "string" &&
    typeof bankReference === "string"
      ? (noteError(
          note,
          reason === RefundByHandReason.OTHER,
          REFUND_NOTE_MAX,
        ) ?? bankReferenceError(bankReference))
      : REFUSED;
  if (invalid) return { ok: false, error: invalid };
  return resolve(id, "PAID_BY_HAND", note.trim(), bankReference.trim(), reason);
}

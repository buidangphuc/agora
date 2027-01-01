"use server";

import { revalidatePath } from "next/cache";

import {
  type PayoutOutcomeName,
  type ResolvePayoutStatus,
  resolvePayout,
} from "@/lib/gateway/payouts";
import { requirePermission } from "@/lib/gateway/permission";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { rejectReasonError } from "./domain/payoutParams";

export type ResolvePayoutActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string; handled?: true };

const PATH = "/admin/payouts";
const PERM = "Bạn không có quyền thực hiện thao tác này.";
const REFUSED = "Dữ liệu không hợp lệ; yêu cầu rút tiền không thay đổi.";

const DONE: Record<PayoutOutcomeName, string> = {
  COMPLETED: "Đã hoàn tất yêu cầu rút tiền.",
  REJECTED: "Đã từ chối yêu cầu rút tiền.",
};

const FAILED: Record<
  Exclude<ResolvePayoutStatus, "ok" | "unauthenticated">,
  string
> = {
  handled: "Yêu cầu rút tiền này đã được xử lý.",
  balance_short:
    "Số dư của người bán không đủ cho yêu cầu này, chỉ có thể từ chối.",
  seller_banned:
    "Người bán vừa bị khoá. Danh sách đã được tải lại, hãy kiểm tra trước khi giải ngân.",
  not_booked: "Yêu cầu rút tiền này chưa được ghi sổ. Hãy báo kỹ thuật.",
  refused: REFUSED,
  not_found: "Không tìm thấy yêu cầu rút tiền này.",
  forbidden: PERM,
  unavailable:
    "Hệ thống thanh toán hoặc nhật ký kiểm toán đang gián đoạn. Vui lòng thử lại sau.",
  unknown:
    "Chưa nhận được kết quả. Vui lòng thử lại; gửi lại không xử lý hai lần.",
};

async function resolve(
  payoutId: string,
  outcome: PayoutOutcomeName,
  reason: string,
  releaseBanned = false,
): Promise<ResolvePayoutActionResult> {
  const { principal, allowed } = requirePermission("payout.decide");
  if (!principal) return redirectGuestToLogin(PATH);
  if (!allowed) return { ok: false, error: PERM };
  if (typeof payoutId !== "string" || !payoutId) {
    return { ok: false, error: REFUSED };
  }
  if (outcome === "REJECTED") {
    const invalid =
      typeof reason === "string" ? rejectReasonError(reason) : REFUSED;
    if (invalid) return { ok: false, error: invalid };
  }
  const status = releaseBanned
    ? await resolvePayout(payoutId, outcome, reason.trim(), true)
    : await resolvePayout(payoutId, outcome, reason.trim());
  if (status === "unauthenticated") return redirectGuestToLogin(PATH);
  if (["ok", "handled", "balance_short", "seller_banned"].includes(status)) {
    revalidatePath(PATH);
  }
  if (status === "ok") return { ok: true, message: DONE[outcome] };
  return status === "handled" || status === "seller_banned"
    ? { ok: false, handled: true, error: FAILED[status] }
    : { ok: false, error: FAILED[status] };
}

export async function completePayoutAction(
  payoutId: string,
  releaseBanned = false,
): Promise<ResolvePayoutActionResult> {
  return resolve(payoutId, "COMPLETED", "", releaseBanned === true);
}

export async function rejectPayoutAction(
  payoutId: string,
  reason: string,
): Promise<ResolvePayoutActionResult> {
  return resolve(payoutId, "REJECTED", reason);
}

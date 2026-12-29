"use server";

import { revalidatePath } from "next/cache";

import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import {
  type RefundPaymentStatus,
  refundPayment,
} from "@/lib/gateway/payments";
import { requirePermission } from "@/lib/gateway/permission";

import {
  PAYMENTS_PATH,
  isRefundAmount,
  isRefundId,
  refundReasonError,
} from "./domain/financeParams";

export type RefundPaymentActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string; stale?: true };

const PERM = "Bạn không có quyền thực hiện thao tác này.";
const INVALID = "Dữ liệu không hợp lệ; chưa hoàn tiền.";

const FAILED: Record<
  Exclude<RefundPaymentStatus, "ok" | "unauthenticated">,
  string
> = {
  refused:
    "Số tiền vượt quá phần còn lại hoặc thanh toán không còn hoàn được. Hãy kiểm tra lại thanh toán.",
  conflict:
    "Yêu cầu này đã được ghi nhận với số tiền khác. Hãy đóng biểu mẫu và kiểm tra lại thanh toán.",
  invalid: INVALID,
  not_found: "Không tìm thấy thanh toán này.",
  forbidden: PERM,
  unavailable:
    "Hệ thống thanh toán hoặc nhật ký kiểm toán đang gián đoạn. Vui lòng thử lại ngay trên biểu mẫu này để không hoàn tiền hai lần. Nếu đã đóng, hãy tải lại trang và kiểm tra các lần hoàn tiền trước.",
  unknown:
    "Chưa nhận được kết quả. Vui lòng thử lại ngay trên biểu mẫu này để không hoàn tiền hai lần. Nếu đã đóng, hãy tải lại trang và kiểm tra các lần hoàn tiền trước.",
};

export async function refundPaymentAction(
  paymentId: string,
  refundId: string,
  amount: number,
  reason: string,
): Promise<RefundPaymentActionResult> {
  const { principal, allowed } = requirePermission("payment.refund");
  if (!principal) return redirectGuestToLogin(PAYMENTS_PATH);
  if (!allowed) return { ok: false, error: PERM };
  if (
    typeof paymentId !== "string" ||
    !paymentId ||
    typeof refundId !== "string" ||
    !isRefundId(refundId) ||
    !isRefundAmount(amount) ||
    typeof reason !== "string"
  ) {
    return { ok: false, error: INVALID };
  }
  const invalid = refundReasonError(reason);
  if (invalid) return { ok: false, error: invalid };

  const status = await refundPayment(
    paymentId,
    refundId,
    amount,
    reason.trim(),
  );
  if (status === "unauthenticated") return redirectGuestToLogin(PAYMENTS_PATH);
  if (status === "ok") {
    revalidatePath(PAYMENTS_PATH);
    return { ok: true, message: "Đã hoàn tiền." };
  }
  if (status === "refused" || status === "conflict") {
    revalidatePath(PAYMENTS_PATH);
    return { ok: false, stale: true, error: FAILED[status] };
  }
  if (status === "unavailable" || status === "unknown") {
    revalidatePath(PAYMENTS_PATH);
  }
  return { ok: false, error: FAILED[status] };
}

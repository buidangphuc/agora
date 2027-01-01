"use server";

import { revalidatePath } from "next/cache";

import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { requirePermission } from "@/lib/gateway/permission";
import {
  type QuoteAsk,
  type RetryResult,
  type ViewQuote,
  quoteUndo,
  retryUndoBooking,
} from "@/lib/gateway/undos";

import { refusedQuoteText } from "./domain/quoteText";

export type QuoteResult =
  | { status: "ok"; quote: ViewQuote }
  | { status: "refused"; error: string }
  | { status: "unavailable" };

export type RetryActionResult =
  | { ok: true; data: { message: string } }
  | { ok: false; error: string };

const UNDOS = "/admin/undos";
const PERM = "Bạn không có quyền thực hiện thao tác này.";
const INVALID = "Dữ liệu không hợp lệ.";

const FAILED: Record<
  Exclude<RetryResult["status"], "ok" | "unauthenticated">,
  string
> = {
  not_repeatable: "Không gửi lại được khoản hoàn này. Hãy báo kỹ thuật.",
  forbidden: PERM,
  not_found: "Không tìm thấy khoản hoàn này.",
  unavailable:
    "Hệ thống đơn hàng hoặc nhật ký kiểm toán đang gián đoạn. Vui lòng thử lại sau.",
};

const isId = (v: unknown): v is string =>
  typeof v === "string" && v.length > 0 && v.length <= 128;

const isPart = (v: unknown) => Number.isSafeInteger(v) && (v as number) >= 0;

export async function retryUndoBookingAction(
  undoId: string,
): Promise<RetryActionResult> {
  const { principal, allowed } = requirePermission("refund.decide");
  if (!principal) return redirectGuestToLogin(UNDOS, {});
  if (!allowed) return { ok: false, error: PERM };
  if (!isId(undoId)) return { ok: false, error: INVALID };
  const result = await retryUndoBooking(undoId);
  if (result.status === "unauthenticated")
    return redirectGuestToLogin(UNDOS, {});
  revalidatePath(UNDOS);
  revalidatePath("/admin/orders/[orderId]", "page");
  if (result.status !== "ok") {
    return { ok: false, error: FAILED[result.status] };
  }
  return {
    ok: true,
    data: { message: "Đã gửi lại khoản hoàn sang thanh toán." },
  };
}

export async function quoteUndoAction(ask: QuoteAsk): Promise<QuoteResult> {
  const forReturn = "returnId" in ask;
  const { principal, allowed } = requirePermission(
    forReturn ? "return.decide" : "payment.refund",
  );
  if (!principal) return redirectGuestToLogin(UNDOS, {});
  const valid =
    isId(ask.orderId) &&
    (forReturn
      ? isId(ask.returnId)
      : isPart(ask.goods) && isPart(ask.shipping));
  if (!allowed || !valid) return { status: "unavailable" };
  const res = await quoteUndo(ask);
  switch (res.status) {
    case "unauthenticated":
      return redirectGuestToLogin(UNDOS, {});
    case "refused":
      return {
        status: "refused",
        error: refusedQuoteText(res.reason, res.goodsLeft, res.shippingLeft),
      };
    default:
      return res.status === "ok" ? res : { status: "unavailable" };
  }
}

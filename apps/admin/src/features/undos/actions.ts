"use server";

import { wordsFor } from "@/lib/gateway/words";
import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import { CaseCloseReason } from "@fe-platform/contract/platform/order/v1/order_pb";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { isReason, noteError } from "@/domain/reasonCodes";
import { CASH_NOTE_MAX } from "@/features/orders/domain/orderRules";
import { listOrderDisputes } from "@/lib/gateway/disputes";
import { requirePermission } from "@/lib/gateway/permission";
import {
  type CloseHoldResult,
  type QuoteAsk,
  type RetryResult,
  type ViewQuote,
  closeDisputeHold,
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
const PERM = NO_PERMISSION;
const INVALID = "Dữ liệu không hợp lệ.";

const FAILED: Record<
  Exclude<RetryResult["status"], "ok" | "unauthenticated">,
  string
> = {
  not_repeatable: wordsFor("order/UNDO_NOT_REPEATABLE"),
  forbidden: PERM,
  not_found: "Không tìm thấy khoản hoàn này.",
  unavailable:
    "Hệ thống đơn hàng hoặc nhật ký kiểm toán đang gián đoạn. Vui lòng thử lại sau.",
};

const STORED =
  "Khiếu nại này đã được lưu. Hãy xử lý khiếu nại thay vì đóng khoản giữ.";
const UNCHECKED = "Chưa kiểm tra được khiếu nại. Hãy thử lại.";

const NOT_CLOSED: Record<
  Exclude<CloseHoldResult["status"], "ok" | "unauthenticated">,
  string
> = {
  not_closable: wordsFor("order/DISPUTE_HOLD_NOT_CLOSABLE"),
  forbidden: PERM,
  not_found: "Không tìm thấy khoản giữ này.",
  unavailable: FAILED.unavailable,
};

export type HeldDisputeResult =
  | { status: "open"; disputeId: string }
  | { status: "none" }
  | { status: "unknown" };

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
    return { ok: false, error: result.words ?? FAILED[result.status] };
  }
  return {
    ok: true,
    data: { message: "Đã gửi lại khoản hoàn sang thanh toán." },
  };
}

async function heldDispute(
  orderId: string,
  returnId: string,
): Promise<HeldDisputeResult> {
  const res = await listOrderDisputes(orderId);
  if (res.status === "unauthenticated") return redirectGuestToLogin(UNDOS, {});
  if (res.status !== "ok") return { status: "unknown" };
  const open = res.disputes.find(
    (d) =>
      d.returnId === returnId &&
      (d.status === "OPEN" || d.status === "INVESTIGATING"),
  );
  return open ? { status: "open", disputeId: open.id } : { status: "none" };
}

export async function findDisputeOfHoldAction(
  orderId: string,
  returnId: string,
): Promise<HeldDisputeResult> {
  const { principal, allowed } = requirePermission("dispute.decide");
  if (!principal) return redirectGuestToLogin(UNDOS, {});
  if (!allowed || !isId(orderId) || !isId(returnId))
    return { status: "unknown" };
  return heldDispute(orderId, returnId);
}

function readHoldListsAgain() {
  revalidatePath(UNDOS);
  revalidatePath("/admin/returns");
  revalidatePath("/admin/orders/[orderId]", "page");
}

export async function closeDisputeHoldAction(
  orderId: string,
  returnId: string,
  reason: CaseCloseReason,
  note: string,
): Promise<RetryActionResult> {
  const { principal, allowed } = requirePermission("dispute.decide");
  if (!principal) return redirectGuestToLogin(UNDOS, {});
  if (!allowed) return { ok: false, error: PERM };
  if (
    !isId(orderId) ||
    !isId(returnId) ||
    !isReason(CaseCloseReason, reason) ||
    typeof note !== "string" ||
    noteError(note, reason === CaseCloseReason.OTHER, CASH_NOTE_MAX)
  )
    return { ok: false, error: INVALID };
  const held = await heldDispute(orderId, returnId);
  if (held.status !== "none") {
    readHoldListsAgain();
    return { ok: false, error: held.status === "open" ? STORED : UNCHECKED };
  }
  const result = await closeDisputeHold(returnId, reason, note.trim());
  if (result.status === "unauthenticated")
    return redirectGuestToLogin(UNDOS, {});
  readHoldListsAgain();
  if (result.status !== "ok") {
    return { ok: false, error: result.words ?? NOT_CLOSED[result.status] };
  }
  return { ok: true, data: { message: "Đã đóng khoản giữ." } };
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
        error:
          res.words ??
          refusedQuoteText(res.reason, res.goodsLeft, res.shippingLeft),
      };
    default:
      return res.status === "ok" ? res : { status: "unavailable" };
  }
}

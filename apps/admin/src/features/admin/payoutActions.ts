"use server";

import { read, wordsFor } from "@/lib/gateway/words";
import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import {
  type PayoutDecision,
  type PayoutRow,
  type ResolvePayoutStatus,
  findPayout,
  resolvePayout,
} from "@/lib/gateway/payouts";
import { requirePermission } from "@/lib/gateway/permission";
import {
  PayoutFailure,
  PayoutRejectReason,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { transferCodeError } from "@/domain/moneyIds";

export type PayoutActionResult =
  | { ok: true; message: string }
  | {
      ok: false;
      error: string;
      handled?: true;
      stale?: true;
      reread?: true;
    };

export interface PayoutSearchState {
  code: string;
  rows: PayoutRow[] | null;
  error: string;
  typed?: string;
  codeError?: string;
}

const PATH = "/admin/payouts";
const PERM = NO_PERMISSION;
const REFUSED = "Dữ liệu không hợp lệ; yêu cầu rút tiền không thay đổi.";

const FAILURES = [
  PayoutFailure.ACCOUNT_NOT_FOUND,
  PayoutFailure.ACCOUNT_CLOSED,
  PayoutFailure.NAME_MISMATCH,
  PayoutFailure.BANK_REFUSED,
  PayoutFailure.NOT_SENT,
  PayoutFailure.RETURNED_BY_BANK,
];
const REJECTIONS = [
  PayoutRejectReason.WRONG_ACCOUNT,
  PayoutRejectReason.NOT_COVERED,
  PayoutRejectReason.UNDER_REVIEW,
  PayoutRejectReason.ON_REQUEST,
  PayoutRejectReason.OTHER,
];

const FAILED: Record<
  Exclude<ResolvePayoutStatus, "ok" | "unauthenticated">,
  string
> = {
  handled: "Yêu cầu rút tiền này đã được xử lý.",
  changed: wordsFor("payment/PAYOUT_STATE_CHANGED"),
  money_is_back: wordsFor("payment/PAYOUT_MONEY_IS_BACK"),
  account_erased: wordsFor("payment/PAYOUT_ACCOUNT_ERASED"),
  balance_short: wordsFor("payment/SELLER_BALANCE_SHORT"),
  seller_banned: wordsFor("payment/SELLER_BANNED"),
  not_booked: wordsFor("payment/PAYOUT_NOT_BOOKED"),
  refused: REFUSED,
  not_found: "Không tìm thấy yêu cầu rút tiền này.",
  forbidden:
    "Bạn không có quyền xử lý yêu cầu này. Không ai được tự xử lý yêu cầu rút tiền của mình; hãy nhờ một nhân viên khác. Nếu đã chuyển tiền, hãy báo cho người đó.",
  unavailable:
    "Hệ thống thanh toán hoặc nhật ký kiểm toán đang gián đoạn. Vui lòng thử lại sau.",
  unknown:
    "Chưa nhận được kết quả. Vui lòng thử lại; gửi lại không xử lý hai lần.",
};

const HANDLED: ResolvePayoutStatus[] = [
  "handled",
  "changed",
  "account_erased",
  "seller_banned",
];

function doneText(decision: PayoutDecision): string {
  switch (decision.outcome) {
    case "APPROVED":
      return "Đã duyệt yêu cầu rút tiền.";
    case "COMPLETED":
      return "Đã ghi nhận chuyển tiền.";
    case "FAILED":
      return decision.failure === PayoutFailure.RETURNED_BY_BANK
        ? "Đã ghi nhận ngân hàng trả lại tiền."
        : "Đã ghi nhận chuyển không thành công.";
    case "REJECTED":
      return "Đã từ chối yêu cầu rút tiền.";
  }
}

async function resolve(
  payoutId: string,
  decision: PayoutDecision,
): Promise<PayoutActionResult> {
  const { principal, allowed } = requirePermission("payout.decide");
  if (!principal) return redirectGuestToLogin(PATH);
  if (!allowed) return { ok: false, error: PERM };
  if (
    typeof payoutId !== "string" ||
    !payoutId ||
    (decision.outcome === "FAILED" && !FAILURES.includes(decision.failure)) ||
    (decision.outcome === "REJECTED" &&
      !REJECTIONS.includes(decision.rejectReason))
  ) {
    return { ok: false, error: REFUSED };
  }
  const { status, words } = read(await resolvePayout(payoutId, decision));
  if (status === "unauthenticated") return redirectGuestToLogin(PATH);
  if (status === "ok" || status === "balance_short") revalidatePath(PATH);
  if (status === "ok") return { ok: true, message: doneText(decision) };
  const error = words ?? FAILED[status];
  if (HANDLED.includes(status)) {
    revalidatePath(PATH);
    return { ok: false, handled: true, error };
  }
  if (status === "money_is_back") return { ok: false, stale: true, error };
  return status === "balance_short"
    ? { ok: false, reread: true, error }
    : { ok: false, error };
}

export async function approvePayoutAction(
  payoutId: string,
  releaseBanned = false,
): Promise<PayoutActionResult> {
  return resolve(payoutId, {
    outcome: "APPROVED",
    releaseBanned: releaseBanned === true,
  });
}

export async function payPayoutAction(
  payoutId: string,
): Promise<PayoutActionResult> {
  return resolve(payoutId, { outcome: "COMPLETED" });
}

export async function failPayoutAction(
  payoutId: string,
  failure: PayoutFailure,
): Promise<PayoutActionResult> {
  return resolve(payoutId, { outcome: "FAILED", failure });
}

export async function rejectPayoutAction(
  payoutId: string,
  rejectReason: PayoutRejectReason,
): Promise<PayoutActionResult> {
  return resolve(payoutId, { outcome: "REJECTED", rejectReason });
}

export async function findPayoutAction(
  _previous: PayoutSearchState,
  form: FormData,
): Promise<PayoutSearchState> {
  const { principal, allowed } = requirePermission("payout.view");
  if (!principal) return redirectGuestToLogin(PATH);
  const typed = String(form.get("code") ?? "").trim();
  if (!allowed) return { code: "", rows: null, error: PERM };
  const invalid = transferCodeError(typed);
  if (invalid) {
    return { code: "", rows: null, error: "", typed, codeError: invalid };
  }
  const code = typed.toUpperCase();
  const result = await findPayout(code);
  if (result.status === "unauthenticated") return redirectGuestToLogin(PATH);
  return result.status === "ok"
    ? { code, rows: result.rows, error: "" }
    : {
        code,
        rows: null,
        error: "Chưa tải được kết quả. Vui lòng thử lại.",
      };
}

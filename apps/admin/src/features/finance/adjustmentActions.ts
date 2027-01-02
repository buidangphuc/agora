"use server";

import { wordsFor } from "@/lib/gateway/words";
import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import {
  type AdjustmentInput,
  type AdjustmentRow,
  type CreateAdjustmentResult,
  type ReconciliationItemRef,
  createAdjustment,
  listAdjustments,
} from "@/lib/gateway/adjustments";
import { requirePermission } from "@/lib/gateway/permission";
import { listOpenItems } from "@/lib/gateway/reconciliationItems";
import { getSellerBalance } from "@/lib/gateway/wallets";

import { FURTHER_RULES, isValidAdjustment } from "./domain/adjustment";
import {
  ADJUSTMENTS_PATH,
  DEBTS_PATH,
  PAYMENTS_PATH,
  WALLETS_PATH,
} from "./domain/financeParams";

export type AdjustmentActionResult =
  | { ok: true; message: string; settledItems: ReconciliationItemRef[] }
  | { ok: false; error: string; unanswered?: true; balanceChanged?: true };

const PERM = NO_PERMISSION;
const INVALID = "Dữ liệu không hợp lệ; ví không thay đổi.";
const NO_ANSWER =
  "Chưa nhận được kết quả. Hãy bấm Gửi lại ngay trên biểu mẫu này để không ghi hai lần. Nếu đã đóng, hãy xem Điều chỉnh ví của người bán này trước khi ghi lại.";
const LATEST = 5;
const ORDER_ITEMS = 100;

type Failure = Exclude<
  CreateAdjustmentResult["status"],
  "ok" | "unauthenticated" | "unavailable" | "unknown"
>;

const FAILED: Record<Failure, string> = {
  key_taken: wordsFor("payment/ADJUSTMENT_KEY_TAKEN"),
  target_unknown: wordsFor("payment/ADJUSTMENT_TARGET_UNKNOWN"),
  already_made: wordsFor("payment/ADJUSTMENT_ALREADY_MADE"),
  other_item_open: wordsFor("payment/ADJUSTMENT_OTHER_ITEM_OPEN"),
  booking_missing: wordsFor("payment/ADJUSTMENT_BOOKING_MISSING"),
  payout_open: wordsFor("payment/ADJUSTMENT_PAYOUT_OPEN"),
  balance_changed: wordsFor("payment/ADJUSTMENT_BALANCE_CHANGED"),
  above_debt: wordsFor("payment/ADJUSTMENT_ABOVE_DEBT"),
  seller_erased: wordsFor("payment/ADJUSTMENT_SELLER_ERASED"),
  forbidden:
    "Bạn không có quyền điều chỉnh ví này. Không ai được tự điều chỉnh ví của mình.",
  invalid: INVALID,
};

const REREAD: readonly Failure[] = [
  "above_debt",
  "already_made",
  "other_item_open",
  "balance_changed",
  "payout_open",
];

function reread() {
  for (const path of [
    WALLETS_PATH,
    DEBTS_PATH,
    ADJUSTMENTS_PATH,
    PAYMENTS_PATH,
  ]) {
    revalidatePath(path);
  }
}

const isText = (value: unknown): value is string =>
  typeof value === "string" && value !== "";

export async function createAdjustmentAction(
  input: AdjustmentInput,
  orderId: string,
): Promise<AdjustmentActionResult> {
  const { principal, allowed } = requirePermission("wallet.adjust");
  if (!principal) return redirectGuestToLogin(ADJUSTMENTS_PATH);
  if (!allowed) return { ok: false, error: PERM };
  if (!isValidAdjustment(input, orderId)) {
    return { ok: false, error: INVALID };
  }
  const res = await createAdjustment(input);
  if (res.status === "unauthenticated") {
    return redirectGuestToLogin(ADJUSTMENTS_PATH);
  }
  if (res.status === "ok") {
    reread();
    return {
      ok: true,
      message: res.alreadyBooked
        ? "Điều chỉnh này đã được ghi ở lần gửi trước."
        : "Đã ghi điều chỉnh.",
      settledItems: res.settledItems,
    };
  }
  if (res.status === "unavailable" || res.status === "unknown") {
    reread();
    return { ok: false, unanswered: true, error: NO_ANSWER };
  }
  if (REREAD.includes(res.status)) reread();
  return res.status === "balance_changed"
    ? {
        ok: false,
        balanceChanged: true,
        error: res.words ?? FAILED[res.status],
      }
    : { ok: false, error: res.words ?? FAILED[res.status] };
}

export async function walletNowAction(
  sellerId: string,
): Promise<
  { ok: true; balance: number; corrections: AdjustmentRow[] } | { ok: false }
> {
  const { principal, allowed } = requirePermission("wallet.adjust");
  if (!principal) return redirectGuestToLogin(ADJUSTMENTS_PATH);
  if (!allowed || !isText(sellerId)) return { ok: false };
  const wallet = await getSellerBalance(sellerId);
  if (wallet.status === "unauthenticated") {
    return redirectGuestToLogin(ADJUSTMENTS_PATH);
  }
  if (wallet.status !== "ok") return { ok: false };
  const list = await listAdjustments(sellerId, "");
  if (list.status === "unauthenticated") {
    return redirectGuestToLogin(ADJUSTMENTS_PATH);
  }
  return list.status === "ok"
    ? {
        ok: true,
        balance: wallet.balance,
        corrections: list.rows.slice(0, LATEST),
      }
    : { ok: false };
}

export async function furtherItemsAction(
  sellerId: string,
  orderId: string,
): Promise<{ ok: true; items: ReconciliationItemRef[] } | { ok: false }> {
  const { principal, allowed } = requirePermission("wallet.adjust");
  if (!principal) return redirectGuestToLogin(ADJUSTMENTS_PATH);
  if (!allowed || !isText(sellerId) || !isText(orderId)) return { ok: false };
  const list = await listOpenItems({ sellerId, orderId }, "", ORDER_ITEMS);
  if (list.status === "unauthenticated") {
    return redirectGuestToLogin(ADJUSTMENTS_PATH);
  }
  if (list.status !== "ok") return { ok: false };
  return {
    ok: true,
    items: list.rows
      .filter((r) => FURTHER_RULES.includes(r.item.rule) && !r.bookingMissing)
      .map((r) => r.item),
  };
}

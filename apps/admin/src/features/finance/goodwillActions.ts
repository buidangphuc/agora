"use server";

import { wordsFor } from "@/lib/gateway/words";
import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { GoodwillReason } from "@fe-platform/contract/platform/order/v1/order_pb";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { isReason, noteError } from "@/domain/reasonCodes";
import { orderHref } from "@/features/orders/domain/orderFilters";
import {
  CANCEL_INSTEAD,
  NOT_REFUNDABLE,
  REFUSED,
  aboveRestText,
} from "@/features/undos/domain/quoteText";
import {
  type GoodwillRefundResult,
  createGoodwillRefund,
} from "@/lib/gateway/orders";
import { requirePermission } from "@/lib/gateway/permission";

import { formatMoney } from "./domain/amounts";
import {
  PAYMENTS_PATH,
  type RefundBearer,
  isRefundBearer,
  isRefundId,
  isRefundPart,
} from "./domain/financeParams";

export type GoodwillRefundActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string; stale?: true };

const REFUND_NOTE_LIMIT = FIELD_LIMITS["order.goodwill_note"].max;
const PERM = NO_PERMISSION;
const INVALID = "Dữ liệu không hợp lệ; chưa hoàn tiền.";
const ACCEPTED = "Đã chấp nhận hoàn tiền.";
const PAID_BY_AGORA = "Agora bù cho người bán số tiền này.";
const BOOKED_LATER =
  "Khoản hoàn hiện ở trang thanh toán khi hệ thống thanh toán ghi nhận.";

function acceptedText(
  seesReturns: boolean,
  cash?: { returnId: string; money: number },
) {
  if (!cash) return `${ACCEPTED} ${BOOKED_LATER}`;
  if (cash.money === 0) {
    return `${ACCEPTED} Người mua nhận lại bằng xu, không có tiền mặt phải trả.`;
  }
  const owed = `${ACCEPTED} Người bán cần trả ${formatMoney(cash.money)} tiền mặt cho người mua`;
  return seesReturns
    ? `${owed}; theo dõi ở yêu cầu ${cash.returnId} trên trang đơn hàng.`
    : `${owed}.`;
}

type Failure = Exclude<
  GoodwillRefundResult["status"],
  "ok" | "unauthenticated" | "above_rest"
>;

const FAILED: Record<Failure, string> = {
  cancel_instead: CANCEL_INSTEAD,
  not_refundable: NOT_REFUNDABLE,
  id_taken: wordsFor("order/REFUND_ID_TAKEN"),
  refused: REFUSED,
  invalid: INVALID,
  not_found: "Không tìm thấy đơn hàng này.",
  forbidden: PERM,
  unavailable:
    "Hệ thống đơn hàng hoặc nhật ký kiểm toán đang gián đoạn. Vui lòng thử lại ngay trên biểu mẫu này để không hoàn tiền hai lần. Nếu đã đóng, hãy tải lại trang và kiểm tra các lần hoàn tiền trước.",
  unknown:
    "Chưa nhận được kết quả. Vui lòng thử lại ngay trên biểu mẫu này để không hoàn tiền hai lần. Nếu đã đóng, hãy tải lại trang và kiểm tra các lần hoàn tiền trước.",
};

const STALE: readonly Failure[] = [
  "cancel_instead",
  "not_refundable",
  "id_taken",
  "refused",
];

export async function createGoodwillRefundAction(
  orderId: string,
  refundId: string,
  goods: number,
  shipping: number,
  reason: GoodwillReason,
  note: string,
  bearer: RefundBearer,
): Promise<GoodwillRefundActionResult> {
  const { principal, allowed } = requirePermission("payment.refund");
  const back =
    typeof orderId === "string" && orderId ? orderHref(orderId) : PAYMENTS_PATH;
  if (!principal) return redirectGuestToLogin(back);
  if (!allowed) return { ok: false, error: PERM };
  if (
    typeof orderId !== "string" ||
    !orderId ||
    typeof refundId !== "string" ||
    !isRefundId(refundId) ||
    !isRefundPart(goods) ||
    !isRefundPart(shipping) ||
    goods + shipping === 0 ||
    !isReason(GoodwillReason, reason) ||
    typeof note !== "string" ||
    !isRefundBearer(bearer)
  ) {
    return { ok: false, error: INVALID };
  }
  const invalid = noteError(
    note,
    reason === GoodwillReason.OTHER,
    REFUND_NOTE_LIMIT,
  );
  if (invalid) return { ok: false, error: invalid };

  const res = await createGoodwillRefund(
    orderId,
    refundId,
    goods,
    shipping,
    reason,
    note.trim(),
    bearer,
  );
  if (res.status === "unauthenticated") return redirectGuestToLogin(back);
  const reload = () => {
    revalidatePath(PAYMENTS_PATH);
    revalidatePath(orderHref(orderId));
  };
  if (res.status === "ok") {
    reload();
    const accepted = acceptedText(
      principal.scopes.includes("return.view"),
      res.cash,
    );
    return {
      ok: true,
      message: bearer === "agora" ? `${accepted} ${PAID_BY_AGORA}` : accepted,
    };
  }
  if (res.status === "above_rest") {
    reload();
    return {
      ok: false,
      stale: true,
      error: res.words ?? aboveRestText(res.goodsLeft, res.shippingLeft),
    };
  }
  if (STALE.includes(res.status)) {
    reload();
    return { ok: false, stale: true, error: res.words ?? FAILED[res.status] };
  }
  if (res.status === "unavailable" || res.status === "unknown") reload();
  return { ok: false, error: res.words ?? FAILED[res.status] };
}

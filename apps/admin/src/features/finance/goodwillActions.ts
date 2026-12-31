"use server";

import { revalidatePath } from "next/cache";

import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { formatPrice } from "@/components/ui/format";
import { orderHref } from "@/features/orders/domain/orderFilters";
import {
  type GoodwillRefundResult,
  createGoodwillRefund,
} from "@/lib/gateway/orders";
import { requirePermission } from "@/lib/gateway/permission";

import {
  PAYMENTS_PATH,
  isRefundId,
  isRefundPart,
  refundReasonError,
} from "./domain/financeParams";

export type GoodwillRefundActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string; stale?: true };

const PERM = "Bạn không có quyền thực hiện thao tác này.";
const INVALID = "Dữ liệu không hợp lệ; chưa hoàn tiền.";
const ACCEPTED =
  "Đã chấp nhận hoàn tiền. Khoản hoàn hiện ở đây khi hệ thống thanh toán ghi nhận.";

type Failure = Exclude<
  GoodwillRefundResult["status"],
  "ok" | "unauthenticated" | "above_rest"
>;

const FAILED: Record<Failure, string> = {
  cancel_instead:
    "Khoản này sẽ hoàn toàn bộ đơn chưa gửi. Hãy hủy đơn thay vì hoàn tiền.",
  not_refundable:
    "Đơn này không hoàn tiền được vì người mua chưa trả tiền hoặc đơn đã hủy.",
  id_taken:
    "Yêu cầu này đã được ghi nhận với số tiền khác. Hãy đóng biểu mẫu và kiểm tra lại các lần hoàn tiền.",
  bearer: "Chưa thể chọn Agora chịu khoản hoàn này.",
  refused: "Đơn hàng không còn hoàn được khoản này. Hãy kiểm tra lại đơn.",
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
  "bearer",
  "refused",
];

export async function createGoodwillRefundAction(
  orderId: string,
  refundId: string,
  goods: number,
  shipping: number,
  note: string,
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
    typeof note !== "string"
  ) {
    return { ok: false, error: INVALID };
  }
  const invalid = refundReasonError(note);
  if (invalid) return { ok: false, error: invalid };

  const res = await createGoodwillRefund(
    orderId,
    refundId,
    goods,
    shipping,
    note.trim(),
  );
  if (res.status === "unauthenticated") return redirectGuestToLogin(back);
  const reload = () => {
    revalidatePath(PAYMENTS_PATH);
    revalidatePath(orderHref(orderId));
  };
  if (res.status === "ok") {
    reload();
    return { ok: true, message: ACCEPTED };
  }
  if (res.status === "above_rest") {
    reload();
    return {
      ok: false,
      stale: true,
      error: `Số tiền vượt quá phần còn lại: còn ${formatPrice(res.goodsLeft)} tiền hàng và ${formatPrice(res.shippingLeft)} phí vận chuyển.`,
    };
  }
  if (STALE.includes(res.status)) {
    reload();
    return { ok: false, stale: true, error: FAILED[res.status] };
  }
  if (res.status === "unavailable" || res.status === "unknown") reload();
  return { ok: false, error: FAILED[res.status] };
}

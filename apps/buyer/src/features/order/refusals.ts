import { errorMetadata, errorReason } from "@fe-platform/contract/errors";
import {
  orderErrorMessage,
  orderErrorReason,
} from "@fe-platform/contract/order-errors";

import {
  ADDRESS_CHANGED_MESSAGE,
  ADDRESS_NOT_FOUND_MESSAGE,
  PRICE_CHANGED_MESSAGE,
  flashLimitMessage,
} from "./domain/shippingCopy";

const XU_CHANGED =
  "Số xu của bạn hoặc giá đơn vừa thay đổi. Hãy kiểm tra lại đơn hàng.";

const BUYER_REFUSALS: ReadonlyMap<string, string> = new Map([
  ["PRICE_CHANGED", PRICE_CHANGED_MESSAGE],
  ["ADDRESS_CHANGED", ADDRESS_CHANGED_MESSAGE],
  ["ADDRESS_NOT_FOUND", ADDRESS_NOT_FOUND_MESSAGE],
  ["CART_EMPTY", "Giỏ hàng không còn sản phẩm nào để đặt."],
  ["OWN_LISTING", "Bạn không thể mua sản phẩm của chính mình."],
  [
    "OUT_OF_STOCK",
    "Có sản phẩm không còn đủ hàng. Vui lòng kiểm tra lại giỏ hàng.",
  ],
  [
    "RESERVATION_LOST",
    "Sản phẩm không còn được giữ cho bạn. Vui lòng đặt hàng lại.",
  ],
  [
    "VOUCHER_REJECTED",
    "Mã giảm giá không còn áp dụng được. Vui lòng bỏ mã hoặc chọn mã khác.",
  ],
  ["XU_SHORT", XU_CHANGED],
  ["XU_AMOUNT_CHANGED", XU_CHANGED],
  [
    "XU_FIRST_PURCHASE_NEEDED",
    "Bạn dùng được xu sau khi hoàn thành một đơn hàng có trả bằng tiền.",
  ],
  ["VOUCHER_COMBINATION_INVALID", "Các mã giảm giá này không dùng chung được."],
  [
    "CHECKOUT_DISABLED",
    "Chức năng đặt hàng đang tạm ngưng. Vui lòng thử lại sau.",
  ],
  ["LISTING_NOT_FOUND", "Sản phẩm không còn được bán."],
  ["CART_ITEM_NOT_FOUND", "Sản phẩm không còn trong giỏ hàng."],
  [
    "ORDER_STATUS_NOT_ALLOWED",
    "Trạng thái hiện tại của đơn hàng không cho phép thao tác này.",
  ],
  [
    "RETURN_STATUS_NOT_ALLOWED",
    "Yêu cầu đã đổi trạng thái, không thể thực hiện thao tác này.",
  ],
  [
    "RETURN_WINDOW_CLOSED",
    "Đã hết thời hạn trả hàng (15 ngày kể từ khi đơn hoàn thành).",
  ],
  [
    "ORDER_NOT_RETURNABLE",
    "Đơn hàng ở trạng thái hiện tại không thể trả hàng.",
  ],
  [
    "ORDER_NOT_DELIVERED",
    "Đơn hàng chưa được giao đến bạn. Hãy thử lại sau khi nhận được hàng.",
  ],
  [
    "SHIP_FROM_UNKNOWN",
    "Một sản phẩm trong giỏ hiện chưa thể giao. Vui lòng bỏ sản phẩm đó rồi thử lại.",
  ],
  [
    "NOTHING_TO_RETURN",
    "Với lựa chọn này không còn số tiền nào có thể hoàn.",
  ],
  [
    "CLAIMED_WITHOUT_GOODS",
    "Đơn này đã có yêu cầu hoàn tiền không trả hàng, nên bạn không thể gửi thêm yêu cầu trả hàng.",
  ],
  [
    "RETURN_UNITS_TAKEN",
    "Một số sản phẩm đã nằm trong yêu cầu khác hoặc đã được trả. Hãy kiểm tra lại số lượng.",
  ],
  [
    "REQUEST_KEY_TAKEN",
    "Yêu cầu này đã được gửi với nội dung khác. Hãy tải lại trang để xem.",
  ],
  [
    "REFUND_AMOUNT_INVALID",
    "Số tiền hoàn không hợp lệ hoặc vượt quá số tiền còn có thể hoàn.",
  ],
]);

export function flashLimitRefusal(err: unknown): string | undefined {
  if (orderErrorReason(err) !== "FLASH_BUYER_LIMIT") return undefined;
  return flashLimitMessage(errorMetadata(err, "order").allowed);
}

export function buyerOrderError(err: unknown): string {
  const limit = flashLimitRefusal(err);
  if (limit) return limit;
  return orderErrorMessage(err, BUYER_REFUSALS);
}

const PAYMENT_REFUSALS: ReadonlyMap<string, string> = new Map([
  ["PAYMENT_DEADLINE_PASSED", "Đơn đã hết hạn thanh toán."],
  ["ORDER_NOT_AWAITING_PAYMENT", "Đơn này không còn chờ thanh toán."],
  ["CHECKOUT_MIXED", "Các đơn này không thể thanh toán cùng nhau."],
  [
    "PAYMENT_METHOD_DISABLED",
    "Phương thức thanh toán của đơn hàng hiện không khả dụng.",
  ],
]);

export function buyerPaymentRefusal(err: unknown): string | undefined {
  return PAYMENT_REFUSALS.get(errorReason(err, "payment"));
}

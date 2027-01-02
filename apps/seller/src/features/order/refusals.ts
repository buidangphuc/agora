import {
  mayHaveArrived,
  orderErrorMessage,
  orderErrorReason,
} from "@fe-platform/contract/order-errors";

import { NO_ANSWER } from "@/lib/action-result";

const SELLER_REFUSALS: ReadonlyMap<string, string> = new Map([
  [
    "ORDER_STATUS_NOT_ALLOWED",
    "Trạng thái hiện tại của đơn hàng không cho phép thao tác này.",
  ],
  [
    "SHIP_FROM_UNKNOWN",
    "Chưa xác định được nơi gửi của đơn hàng này. Vui lòng liên hệ Agora.",
  ],
  [
    "RETURN_STATUS_NOT_ALLOWED",
    "Yêu cầu đã đổi trạng thái, không thể thực hiện thao tác này.",
  ],
  [
    "GOODS_BACK_RECORDED",
    "Bạn đã báo số lượng bán lại cho yêu cầu này. Muốn thay đổi, hãy sửa tồn kho của sản phẩm.",
  ],
]);

export function sellerOrderError(err: unknown): string {
  return orderErrorMessage(err, SELLER_REFUSALS);
}

export function sellerMoveError(err: unknown): string {
  return !SELLER_REFUSALS.has(orderErrorReason(err)) && mayHaveArrived(err)
    ? NO_ANSWER
    : sellerOrderError(err);
}

export function sellerShipRefusal(err: unknown): string | undefined {
  const reason = orderErrorReason(err);
  return reason === "ORDER_STATUS_NOT_ALLOWED"
    ? undefined
    : SELLER_REFUSALS.get(reason);
}

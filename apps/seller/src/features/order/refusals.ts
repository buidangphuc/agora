import {
  orderErrorMessage,
  orderErrorReason,
} from "@fe-platform/contract/order-errors";

const SELLER_REFUSALS: ReadonlyMap<string, string> = new Map([
  [
    "ORDER_STATUS_NOT_ALLOWED",
    "Trạng thái hiện tại của đơn hàng không cho phép thao tác này.",
  ],
  [
    "TRACKING_CODE_NOT_ACCEPTED",
    "Không cần nhập mã vận đơn: mã được tạo khi giao hàng. Hãy tải lại trang.",
  ],
  [
    "SHIP_FROM_UNKNOWN",
    "Chưa xác định được nơi gửi của đơn hàng này. Vui lòng liên hệ Agora.",
  ],
  [
    "RETURN_STATUS_NOT_ALLOWED",
    "Yêu cầu trả hàng đã đổi trạng thái, không thể thực hiện thao tác này.",
  ],
]);

export function sellerOrderError(err: unknown): string {
  return orderErrorMessage(err, SELLER_REFUSALS);
}

export function sellerShipRefusal(err: unknown): string | undefined {
  const reason = orderErrorReason(err);
  return reason === "ORDER_STATUS_NOT_ALLOWED"
    ? undefined
    : SELLER_REFUSALS.get(reason);
}

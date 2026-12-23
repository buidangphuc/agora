import { orderErrorMessage } from "@fe-platform/contract/order-errors";

const SELLER_REFUSALS: ReadonlyMap<string, string> = new Map([
  [
    "ORDER_STATUS_NOT_ALLOWED",
    "Trạng thái hiện tại của đơn hàng không cho phép thao tác này.",
  ],
  ["TRACKING_CODE_TAKEN", "Mã vận đơn đã được dùng cho đơn khác"],
  [
    "RETURN_STATUS_NOT_ALLOWED",
    "Yêu cầu trả hàng đã đổi trạng thái, không thể thực hiện thao tác này.",
  ],
  [
    "ORDER_NOT_PAID_ONLINE",
    "Đơn thanh toán khi nhận hàng (COD): việc hoàn tiền được xử lý ngoài hệ thống.",
  ],
]);

export function sellerOrderError(err: unknown): string {
  return orderErrorMessage(err, SELLER_REFUSALS);
}

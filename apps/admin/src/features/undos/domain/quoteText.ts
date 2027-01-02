import { formatMoney } from "@fe-platform/contract/views/money";
import { reasonText } from "@fe-platform/contract/views/refusals";

export const CANCEL_INSTEAD = reasonText("order/CANCEL_ORDER_INSTEAD", "admin");
export const NOT_REFUNDABLE = reasonText("order/ORDER_NOT_REFUNDABLE", "admin");
export const REFUSED =
  "Đơn hàng không còn hoàn được khoản này. Hãy kiểm tra lại đơn.";

export function aboveRestText(goodsLeft: number, shippingLeft: number) {
  return `Chỉ còn hoàn được ${formatMoney(goodsLeft)} tiền hàng và ${formatMoney(shippingLeft)} phí vận chuyển. Phần đang có yêu cầu (đơn tiền mặt: cả yêu cầu đã từ chối) không tính vào đây.`;
}

export function refusedQuoteText(
  reason: string,
  goodsLeft: number,
  shippingLeft: number,
) {
  switch (reason) {
    case "REFUND_ABOVE_REST":
      return aboveRestText(goodsLeft, shippingLeft);
    case "CANCEL_ORDER_INSTEAD":
      return CANCEL_INSTEAD;
    case "ORDER_NOT_REFUNDABLE":
      return NOT_REFUNDABLE;
    default:
      return REFUSED;
  }
}

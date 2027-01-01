import { CancelReason } from "../generated/platform/order/v1/order_pb";
import { labelOf } from "./labels";
import type { ViewOrder } from "./orders";

type Lang = "vi" | "en";

type ParcelEnd =
  | "PARCEL_RETURNED"
  | "PARCEL_LOST"
  | "PARCEL_DAMAGED"
  | "PICKUP_FAILED";

const buyerEnd = (code: ParcelEnd, lang: Lang) =>
  labelOf("deliveryEndBuyer", code, lang);
const sellerEnd = (code: ParcelEnd, lang: Lang) =>
  labelOf("deliveryEndSeller", code, lang);

const BUYER_STOCK_BACK: Record<Lang, string> = {
  vi: "Tồn kho sản phẩm đã được hoàn lại cho người bán.",
  en: "The stock of the products was returned to the seller.",
};

const SELLER_STOCK_BACK: Record<Lang, string> = {
  vi: "Người mua đã hủy đơn hàng này. Tồn kho đã được hoàn lại.",
  en: "The buyer cancelled this order. The stock was added back.",
};

export const BUYER_CANCEL_TEXT: Record<Lang, Record<CancelReason, string>> = {
  vi: {
    [CancelReason.UNSPECIFIED]: "Đơn hàng đã bị hủy.",
    [CancelReason.CHANGED_MIND]: BUYER_STOCK_BACK.vi,
    [CancelReason.WRONG_ITEM]: BUYER_STOCK_BACK.vi,
    [CancelReason.DAMAGED]: BUYER_STOCK_BACK.vi,
    [CancelReason.DELIVERY_DELAY]: BUYER_STOCK_BACK.vi,
    [CancelReason.OTHER]: BUYER_STOCK_BACK.vi,
    [CancelReason.PAYMENT_EXPIRED]:
      "Đơn hàng đã hết hạn thanh toán và được hệ thống hủy tự động.",
    [CancelReason.ADMIN_FORCE_FAIL]: "Agora đã hủy đơn hàng này.",
    [CancelReason.SELLER_UNAVAILABLE]:
      "Người bán không thể giao đơn hàng này nên hệ thống đã hủy đơn.",
    [CancelReason.PARCEL_RETURNED]: buyerEnd("PARCEL_RETURNED", "vi"),
    [CancelReason.PARCEL_LOST]: buyerEnd("PARCEL_LOST", "vi"),
    [CancelReason.PARCEL_DAMAGED]: buyerEnd("PARCEL_DAMAGED", "vi"),
    [CancelReason.PICKUP_FAILED]: buyerEnd("PICKUP_FAILED", "vi"),
  },
  en: {
    [CancelReason.UNSPECIFIED]: "The order was cancelled.",
    [CancelReason.CHANGED_MIND]: BUYER_STOCK_BACK.en,
    [CancelReason.WRONG_ITEM]: BUYER_STOCK_BACK.en,
    [CancelReason.DAMAGED]: BUYER_STOCK_BACK.en,
    [CancelReason.DELIVERY_DELAY]: BUYER_STOCK_BACK.en,
    [CancelReason.OTHER]: BUYER_STOCK_BACK.en,
    [CancelReason.PAYMENT_EXPIRED]:
      "The payment time ran out, so the system cancelled the order.",
    [CancelReason.ADMIN_FORCE_FAIL]: "Agora cancelled this order.",
    [CancelReason.SELLER_UNAVAILABLE]:
      "The seller cannot deliver this order, so the system cancelled it.",
    [CancelReason.PARCEL_RETURNED]: buyerEnd("PARCEL_RETURNED", "en"),
    [CancelReason.PARCEL_LOST]: buyerEnd("PARCEL_LOST", "en"),
    [CancelReason.PARCEL_DAMAGED]: buyerEnd("PARCEL_DAMAGED", "en"),
    [CancelReason.PICKUP_FAILED]: buyerEnd("PICKUP_FAILED", "en"),
  },
};

export const SELLER_CANCEL_TEXT: Record<Lang, Record<CancelReason, string>> = {
  vi: {
    [CancelReason.UNSPECIFIED]: "Đơn hàng này đã bị hủy.",
    [CancelReason.CHANGED_MIND]: SELLER_STOCK_BACK.vi,
    [CancelReason.WRONG_ITEM]: SELLER_STOCK_BACK.vi,
    [CancelReason.DAMAGED]: SELLER_STOCK_BACK.vi,
    [CancelReason.DELIVERY_DELAY]: SELLER_STOCK_BACK.vi,
    [CancelReason.OTHER]: SELLER_STOCK_BACK.vi,
    [CancelReason.PAYMENT_EXPIRED]:
      "Đơn hàng bị hủy vì người mua không thanh toán đúng hạn. Tồn kho đã được hoàn lại.",
    [CancelReason.ADMIN_FORCE_FAIL]: "Agora đã hủy đơn hàng này.",
    [CancelReason.SELLER_UNAVAILABLE]:
      "Hệ thống đã hủy đơn hàng này vì shop không thể giao hàng.",
    [CancelReason.PARCEL_RETURNED]: sellerEnd("PARCEL_RETURNED", "vi"),
    [CancelReason.PARCEL_LOST]: sellerEnd("PARCEL_LOST", "vi"),
    [CancelReason.PARCEL_DAMAGED]: sellerEnd("PARCEL_DAMAGED", "vi"),
    [CancelReason.PICKUP_FAILED]: sellerEnd("PICKUP_FAILED", "vi"),
  },
  en: {
    [CancelReason.UNSPECIFIED]: "This order was cancelled.",
    [CancelReason.CHANGED_MIND]: SELLER_STOCK_BACK.en,
    [CancelReason.WRONG_ITEM]: SELLER_STOCK_BACK.en,
    [CancelReason.DAMAGED]: SELLER_STOCK_BACK.en,
    [CancelReason.DELIVERY_DELAY]: SELLER_STOCK_BACK.en,
    [CancelReason.OTHER]: SELLER_STOCK_BACK.en,
    [CancelReason.PAYMENT_EXPIRED]:
      "The order was cancelled because the buyer did not pay in time. The stock was added back.",
    [CancelReason.ADMIN_FORCE_FAIL]: "Agora cancelled this order.",
    [CancelReason.SELLER_UNAVAILABLE]:
      "The system cancelled this order because the shop cannot deliver it.",
    [CancelReason.PARCEL_RETURNED]: sellerEnd("PARCEL_RETURNED", "en"),
    [CancelReason.PARCEL_LOST]: sellerEnd("PARCEL_LOST", "en"),
    [CancelReason.PARCEL_DAMAGED]: sellerEnd("PARCEL_DAMAGED", "en"),
    [CancelReason.PICKUP_FAILED]: sellerEnd("PICKUP_FAILED", "en"),
  },
};

function textOf(table: Record<CancelReason, string>, reason: number): string {
  return table[reason as CancelReason] ?? table[CancelReason.UNSPECIFIED];
}

export function buyerCancelText(reason: number, lang: Lang): string {
  return textOf(BUYER_CANCEL_TEXT[lang], reason);
}

export function sellerCancelText(reason: number, lang: Lang): string {
  return textOf(SELLER_CANCEL_TEXT[lang], reason);
}

const MONEY_BACK: readonly CancelReason[] = [
  CancelReason.SELLER_UNAVAILABLE,
  CancelReason.PARCEL_RETURNED,
  CancelReason.PARCEL_LOST,
  CancelReason.PARCEL_DAMAGED,
  CancelReason.PICKUP_FAILED,
];

export function buyerCancelNote(
  order: Pick<
    ViewOrder,
    | "cancelReason"
    | "paidAt"
    | "totalAmount"
    | "xuAmount"
    | "directRefundedAmount"
  >,
): string {
  const note = buyerCancelText(order.cancelReason, "vi");
  if (!MONEY_BACK.includes(order.cancelReason)) return note;
  const back = [
    order.paidAt && order.totalAmount > 0 ? "số tiền đã thanh toán" : "",
    order.xuAmount > 0 ? "số xu đã dùng" : "",
  ]
    .filter(Boolean)
    .join(" và ");
  if (back && order.directRefundedAmount)
    return `${note} Phần còn lại của ${back} (nếu còn) sẽ được hoàn lại.`;
  return back
    ? `${note} ${back.charAt(0).toUpperCase()}${back.slice(1)} sẽ được hoàn lại.`
    : note;
}

export function sellerCancelNote(
  order: Pick<ViewOrder, "cancelReason">,
): string {
  return sellerCancelText(order.cancelReason, "vi");
}

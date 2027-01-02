import type { Address } from "@fe-platform/contract/platform/identity/v1/identity_pb";
import type { PreviewCheckoutResponse } from "@fe-platform/contract/platform/order/v1/order_pb";
import { formatMoney } from "@fe-platform/contract/views/money";

export type AddressView = {
  id: string;
  recipient: string;
  phone: string;
  line: string;
  isDefault: boolean;
};

export type QuoteGroupView = {
  sellerId: string;
  itemsSubtotal: string;
  shippingFee: string;
  freeShipping: boolean;
  total: string;
};

export type QuoteView = {
  groups: QuoteGroupView[];
  itemsSubtotal: string;
  shippingFee: string;
  shippingQuoted: boolean;
  discount: string;
  total: string;
};

export function toAddressView(a: Address): AddressView {
  return {
    id: a.id,
    recipient: a.recipientName,
    phone: a.phone,
    line: [a.street, a.wardName, a.provinceName].filter(Boolean).join(", "),
    isDefault: a.isDefault,
  };
}

export function toQuoteView(q: PreviewCheckoutResponse): QuoteView {
  return {
    groups: q.groups.map((g) => ({
      sellerId: g.sellerId,
      itemsSubtotal: formatMoney(g.itemsSubtotal),
      shippingFee: formatMoney(g.shippingFee),
      freeShipping: g.isFreeShipping,
      total: formatMoney(g.totalAmount),
    })),
    itemsSubtotal: formatMoney(q.itemsSubtotal),
    shippingFee: formatMoney(q.shippingFee),
    shippingQuoted: q.shippingQuoted,
    discount: formatMoney(q.discountAmount),
    total: formatMoney(q.totalAmount),
  };
}

import type { Cart } from "@fe-platform/contract/platform/order/v1/order_pb";
import { formatMoney } from "@fe-platform/contract/views/money";

export type CartLineView = {
  id: string;
  listingId: string;
  title: string;
  variantName: string;
  quantity: number;
  unitPrice: string;
  imageUrl: string;
};

export type CartView = {
  lines: CartLineView[];
  subtotal: string;
  empty: boolean;
};

export function toCartView(cart: Cart | undefined): CartView {
  const items = cart?.items ?? [];
  return {
    lines: items.map((i) => ({
      id: i.id,
      listingId: i.listingId,
      title: i.title,
      variantName: i.variantName,
      quantity: i.quantity,
      unitPrice: formatMoney(i.unitPrice),
      imageUrl: i.imageUrl,
    })),
    subtotal: formatMoney(cart?.subtotal ?? 0n),
    empty: items.length === 0,
  };
}

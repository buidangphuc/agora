import type { GetDeliveryDetailsResponse } from "@fe-platform/contract/platform/order/v1/order_pb";

import type { ProvinceOption } from "./rows";

export interface DeliveryRow {
  erased: boolean;
  name: string;
  phone: string;
  address: string;
  items: string[];
}

export function toDeliveryRow(
  details: Pick<
    GetDeliveryDetailsResponse,
    "recipientName" | "phone" | "street" | "wardName" | "province" | "erased"
  > & {
    items: { title: string; variantName: string; quantity: number }[];
  },
  provinces: readonly ProvinceOption[],
): DeliveryRow {
  const province = provinces.find((option) => option.code === details.province);
  return {
    erased: details.erased,
    name: details.recipientName,
    phone: details.phone,
    address: [details.street, details.wardName, province?.name]
      .filter(Boolean)
      .join(", "),
    items: details.items.map((item) => {
      const variant = item.variantName ? ` (${item.variantName})` : "";
      return `${item.title}${variant} × ${item.quantity}`;
    }),
  };
}

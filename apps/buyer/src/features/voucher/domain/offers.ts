import type { ViewVoucher } from "@/lib/gateway/promotion";
import { VoucherScope } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";

export function isShopVoucher(v: ViewVoucher): boolean {
  return v.scope === VoucherScope.SHOP;
}

export function fitsShop(v: ViewVoucher, sellerId: string): boolean {
  return !isShopVoucher(v) || v.sellerId === sellerId;
}

export function uniqueByCode(vouchers: ViewVoucher[]): ViewVoucher[] {
  return [...new Map(vouchers.map((v) => [v.code, v])).values()];
}

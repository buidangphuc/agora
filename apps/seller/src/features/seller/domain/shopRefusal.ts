import { errorReasons } from "@fe-platform/contract/errors";

export type ShopRefusal = "shop_required" | "not_selling";

export const SHOP_REFUSAL_TEXT: Record<ShopRefusal, string> = {
  shop_required: "Bạn cần mở gian hàng trước khi đăng sản phẩm.",
  not_selling:
    "Cửa hàng đang không hoạt động nên chưa thể đăng bán. Bạn có thể lưu bản nháp.",
};

export function shopRefusalOf(err: unknown): ShopRefusal | undefined {
  const reasons = errorReasons(err);
  if (reasons.includes("SHOP_REQUIRED")) return "shop_required";
  if (reasons.includes("SHOP_NOT_SELLING")) return "not_selling";
  return undefined;
}

export function shopRefusalText(err: unknown): string | undefined {
  const refusal = shopRefusalOf(err);
  return refusal && SHOP_REFUSAL_TEXT[refusal];
}

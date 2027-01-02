import { errorReasons } from "@fe-platform/contract/errors";

export type ShopRefusal = "shop_required" | "not_selling";

export function shopRefusalOf(err: unknown): ShopRefusal | undefined {
  const reasons = errorReasons(err);
  if (reasons.includes("SHOP_REQUIRED")) return "shop_required";
  if (reasons.includes("SHOP_NOT_SELLING")) return "not_selling";
  return undefined;
}

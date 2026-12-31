import {
  type Shop,
  ShopStatus,
  ShopTheme,
} from "../generated/platform/shop/v1/shop_pb";

export interface ShopRef {
  shopId: string;
  name: string;
}

export type ShopSaleStatus = "active" | "closed" | "suspended" | "unknown";

export interface ViewShop {
  shopId: string;
  ownerId: string;
  name: string;
  slug: string;
  province: number;
  wardCode: string;
  tagline: string;
  bannerUrl: string;
  theme: "default" | "dark" | "festive";
  version: number;
  status: ShopSaleStatus;
  suspendReason: string;
}

export type ShopLookup =
  | { kind: "found"; shop: ViewShop }
  | { kind: "none" }
  | { kind: "unavailable" };

const THEME_KEYS: Partial<Record<ShopTheme, ViewShop["theme"]>> = {
  [ShopTheme.DARK]: "dark",
  [ShopTheme.FESTIVE]: "festive",
};

const STATUS_KEYS: Partial<Record<ShopStatus, ShopSaleStatus>> = {
  [ShopStatus.ACTIVE]: "active",
  [ShopStatus.CLOSED]: "closed",
  [ShopStatus.SUSPENDED]: "suspended",
};

export function mapShop(s: Shop): ViewShop {
  return {
    shopId: s.shopId,
    ownerId: s.ownerId,
    name: s.name,
    slug: s.slug,
    province: s.province,
    wardCode: s.wardCode,
    tagline: s.tagline,
    bannerUrl: s.bannerUrl,
    theme: THEME_KEYS[s.theme] ?? "default",
    version: Number(s.version),
    status: STATUS_KEYS[s.status] ?? "unknown",
    suspendReason: s.suspendReason,
  };
}

export function shopHref(ownerId: string, shopId?: string | null): string {
  return `/shop/${shopId || ownerId}`;
}

/** The only place the fallback label is built. */
export function shopLabel(
  sellerId: string,
  displayName?: string | null,
): string {
  const name = (displayName ?? "").trim();
  if (name !== "") return name;
  if (sellerId === "") return "Shop";
  return `Shop #${sellerId.slice(0, 6)}`;
}

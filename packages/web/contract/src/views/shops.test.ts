import { describe, expect, it } from "vitest";

import { Shop, type ShopStatus } from "../generated/platform/shop/v1/shop_pb";
import { mapShop, shopLabel } from "./shops";

describe("shopLabel", () => {
  it("uses the trimmed display name when present", () => {
    expect(shopLabel("seller-77", "  Tiem Hoa Nho ")).toBe("Tiem Hoa Nho");
  });
  it("falls back to Shop #<first 6 chars>", () => {
    expect(shopLabel("seller-77")).toBe("Shop #seller");
    expect(shopLabel("seller-77", "")).toBe("Shop #seller");
    expect(shopLabel("seller-77", "   ")).toBe("Shop #seller");
    expect(shopLabel("seller-77", null)).toBe("Shop #seller");
  });
  it("uses a short id whole and handles an empty id", () => {
    expect(shopLabel("s1")).toBe("Shop #s1");
    expect(shopLabel("")).toBe("Shop");
  });
});

describe("mapShop", () => {
  it("shows a status that this build does not know as unknown", () => {
    const shop = mapShop(new Shop({ status: 99 as ShopStatus }));
    expect(shop.status).toBe("unknown");
  });
});

import { Code, ConnectError } from "@connectrpc/connect";
import { reasonText } from "@fe-platform/contract/views/refusals";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ShopTheme } from "@fe-platform/contract/platform/shop/v1/shop_pb";

import { setFeaturedListings } from "@/lib/gateway/listings";
import { getPrincipal } from "@/lib/gateway/session";
import { updateShop } from "@/lib/gateway/shop-owner";
import { ErrorInfo } from "@fe-platform/contract/errors";

import { openShopAction, updateShopAction } from "./actions";
import type { ShopState } from "./domain/shopProfile";

vi.mock("@/lib/gateway/listings", () => ({ setFeaturedListings: vi.fn() }));
vi.mock("@/lib/gateway/shop-owner", () => ({
  createShop: vi.fn(),
  updateShop: vi.fn(),
  getShopImageUploadUrl: vi.fn(),
}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));

const BASE: ShopState = {
  shopId: "shop-1",
  version: 3,
  name: "Hoa Mai",
  province: 1,
  wardCode: "00008",
  tagline: "Cũ",
  theme: "default",
  featured: ["l1"],
};

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "s1",
    name: "S",
    scopes: ["listing.write"],
  });
  vi.mocked(updateShop).mockResolvedValue({ version: 4 } as never);
  vi.mocked(setFeaturedListings).mockResolvedValue(["l2"]);
});

function planRefusal() {
  return new ConnectError("no", Code.ResourceExhausted, undefined, [
    new ErrorInfo({
      reason: "PLAN_FEATURED_LIMIT",
      domain: "listing",
    }),
  ]);
}

describe("updateShopAction", () => {
  it("sends only the changed fields with the version", async () => {
    const res = await updateShopAction(BASE, { ...BASE, tagline: "Mới" });
    expect(updateShop).toHaveBeenCalledTimes(1);
    expect(vi.mocked(updateShop).mock.calls[0][0]).toStrictEqual({
      shopId: "shop-1",
      expectedVersion: 3n,
      tagline: "Mới",
    });
    expect(setFeaturedListings).not.toHaveBeenCalled();
    expect(res).toMatchObject({ ok: true, saved: { version: 4 } });
  });

  it("sends the place together, the theme as the enum and the banner key", async () => {
    await updateShopAction(BASE, {
      ...BASE,
      wardCode: "00009",
      theme: "dark",
      bannerKey: "shop-1/b.png",
    });
    expect(vi.mocked(updateShop).mock.calls[0][0]).toStrictEqual({
      shopId: "shop-1",
      expectedVersion: 3n,
      province: 1,
      wardCode: "00009",
      theme: ShopTheme.DARK,
      bannerKey: "shop-1/b.png",
    });
  });

  it("writes only the featured products when only they changed", async () => {
    const res = await updateShopAction(BASE, { ...BASE, featured: ["l2"] });
    expect(updateShop).not.toHaveBeenCalled();
    expect(setFeaturedListings).toHaveBeenCalledWith("shop-1", ["l2"]);
    expect(res).toMatchObject({ ok: true, saved: { featured: ["l2"] } });
  });

  it("asks to load again when the version is old", async () => {
    vi.mocked(updateShop).mockRejectedValue(
      new ConnectError("old", Code.Aborted),
    );
    const res = await updateShopAction(BASE, {
      ...BASE,
      tagline: "Mới",
      featured: ["l2"],
    });
    expect(res).toEqual({
      ok: false,
      error: "Gian hàng vừa được thay đổi ở nơi khác. Hãy tải lại trang.",
      saved: BASE,
    });
    expect(setFeaturedListings).not.toHaveBeenCalled();
  });

  it("names the part that was not saved", async () => {
    vi.mocked(setFeaturedListings).mockRejectedValue(planRefusal());
    const res = await updateShopAction(BASE, {
      ...BASE,
      tagline: "Mới",
      featured: ["l1", "l2"],
    });
    expect(res).toEqual({
      ok: false,
      error: `Chưa lưu được sản phẩm nổi bật: ${reasonText("listing/PLAN_FEATURED_LIMIT", "seller")} Thông tin gian hàng đã được lưu.`,
      saved: { ...BASE, tagline: "Mới", version: 4 },
    });
  });

  it("names the shop information when only that was not saved", async () => {
    vi.mocked(updateShop).mockRejectedValue(
      new ConnectError("down", Code.Unavailable),
    );
    const res = await updateShopAction(BASE, {
      ...BASE,
      tagline: "Mới",
      featured: ["l2"],
    });
    expect(res.ok).toBe(false);
    expect(!res.ok && res.error).toMatch(
      /^Chưa lưu được thông tin gian hàng.*Sản phẩm nổi bật đã được lưu\./,
    );
  });
});

describe("openShopAction", () => {
  it("refuses a missing place before any call", async () => {
    const res = await openShopAction({ name: "A", province: 0, wardCode: "" });
    expect(res.ok).toBe(false);
  });
});

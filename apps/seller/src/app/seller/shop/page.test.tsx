import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  getListing,
  getListings,
  listFeaturedListings,
} from "@/lib/gateway/listings";
import { getOwnShop } from "@/lib/gateway/shop-owner";

const form = vi.hoisted(() => vi.fn());
const open = vi.hoisted(() => vi.fn());
vi.mock("@/lib/gateway/listings", () => ({
  getListing: vi.fn(),
  getListings: vi.fn(),
  listFeaturedListings: vi.fn(),
}));
vi.mock("@/lib/gateway/shop-owner", () => ({ getOwnShop: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: () => ({ id: "s1", name: "A", scopes: ["listing.write"] }),
  hasScope: () => true,
}));
vi.mock("@/features/seller/ShopProfileForm", () => ({
  ShopProfileForm: (props: unknown) => {
    form(props);
    return null;
  },
}));
vi.mock("@/features/seller/OpenShopForm", () => ({
  OpenShopForm: (props: unknown) => {
    open(props);
    return null;
  },
}));

import SellerShopPage from "./page";

const SHOP = {
  shopId: "shop-1",
  ownerId: "s1",
  name: "A",
  slug: "a",
  province: 1,
  wardCode: "00008",
  tagline: "",
  bannerUrl: "",
  theme: "default" as const,
  version: 5,
  status: "active" as const,
  suspendReason: "",
};

const page = async (query: Record<string, string> = {}) =>
  render(await SellerShopPage({ searchParams: Promise.resolve(query) }));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getOwnShop).mockResolvedValue({ kind: "found", shop: SHOP });
  vi.mocked(listFeaturedListings).mockResolvedValue(["l2", "l1"]);
  vi.mocked(getListings).mockResolvedValue(new Map() as never);
});

describe("/seller/shop page", () => {
  it("reads the titles of the featured listings with one batch call", async () => {
    vi.mocked(getListings).mockResolvedValue(
      new Map([["l1", { id: "l1", title: "Áo thun" }]]) as never,
    );
    await page();
    expect(getOwnShop).toHaveBeenCalledWith("s1");
    expect(listFeaturedListings).toHaveBeenCalledWith("shop-1");
    expect(getListings).toHaveBeenCalledTimes(1);
    expect(getListings).toHaveBeenCalledWith(["l2", "l1"]);
    expect(getListing).not.toHaveBeenCalled();
    expect(form.mock.calls[0][0]).toMatchObject({
      initial: { shopId: "shop-1", version: 5, featured: ["l2", "l1"] },
      titles: { l1: "Áo thun" },
    });
  });

  it("renders the form without titles when the read fails", async () => {
    vi.mocked(getListings).mockRejectedValue(new Error("listing down"));
    await page();
    expect(form.mock.calls[0][0]).toMatchObject({ titles: {} });
  });

  it("offers to open a shop to a seller without one", async () => {
    vi.mocked(getOwnShop).mockResolvedValue({ kind: "none" });
    await page({ open: "failed" });
    expect(open).toHaveBeenCalled();
    expect(form).not.toHaveBeenCalled();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "chưa mở được gian hàng",
    );
  });

  it("shows no form when the shop or its featured products cannot be read", async () => {
    vi.mocked(getOwnShop).mockResolvedValue({ kind: "unavailable" });
    await page();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Không tải được hồ sơ gian hàng hiện tại",
    );
    vi.mocked(getOwnShop).mockResolvedValue({ kind: "found", shop: SHOP });
    vi.mocked(listFeaturedListings).mockRejectedValue(new Error("down"));
    await page();
    expect(form).not.toHaveBeenCalled();
    expect(open).not.toHaveBeenCalled();
  });
});

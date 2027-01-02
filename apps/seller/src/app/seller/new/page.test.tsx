import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { getOwnShop } from "@/lib/gateway/shop-owner";

vi.mock("@/lib/gateway/listings", () => ({
  listBrands: vi.fn(async () => []),
  listCategories: vi.fn().mockResolvedValue([]),
}));
vi.mock("@/lib/gateway/shop-owner", () => ({ getOwnShop: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: () => ({ id: "s1", name: "A", scopes: ["listing.write"] }),
  hasScope: () => true,
}));
vi.mock("@/features/seller/OpenShopForm", () => ({
  OpenShopForm: () => <p>open-shop-form</p>,
}));
vi.mock("@/features/listing/ListingForm", () => ({
  ListingForm: () => <p>listing-form</p>,
}));

import SellerNewPage from "./page";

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
  version: 1,
  status: "active" as const,
  suspendReason: "",
};

beforeEach(() => vi.clearAllMocks());

describe("/seller/new page", () => {
  it("asks for a shop before the first product", async () => {
    vi.mocked(getOwnShop).mockResolvedValue({ kind: "none" });
    const first = render(await SellerNewPage());
    expect(screen.getByText("open-shop-form")).toBeTruthy();
    expect(screen.queryByText("listing-form")).toBeNull();
    first.unmount();

    vi.mocked(getOwnShop).mockResolvedValue({ kind: "found", shop: SHOP });
    render(await SellerNewPage());
    expect(getOwnShop).toHaveBeenCalledWith("s1");
    expect(screen.getByText("listing-form")).toBeTruthy();
    expect(screen.queryByText("open-shop-form")).toBeNull();
  });

  it("keeps the product form when the shop cannot be read", async () => {
    vi.mocked(getOwnShop).mockResolvedValue({ kind: "unavailable" });
    render(await SellerNewPage());
    expect(screen.getByText("listing-form")).toBeTruthy();
  });
});

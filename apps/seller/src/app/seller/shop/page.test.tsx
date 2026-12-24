import { render } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { getListing, getListings, getStorefront } from "@/lib/gateway/listings";

const form = vi.hoisted(() => vi.fn());
vi.mock("@/lib/gateway/listings", () => ({
  getListing: vi.fn(),
  getListings: vi.fn(),
  getStorefront: vi.fn(),
}));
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

import SellerShopPage from "./page";

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getStorefront).mockResolvedValue({
    sellerId: "s1",
    slug: "a",
    bannerUrl: "",
    tagline: "",
    featuredListingIds: ["l2", "l1"],
    theme: "default",
    displayName: "A",
  });
});

describe("/seller/shop page", () => {
  it("reads the titles of the featured listings with one batch call", async () => {
    vi.mocked(getListings).mockResolvedValue(
      new Map([["l1", { id: "l1", title: "Áo thun" }]]) as never,
    );
    render(await SellerShopPage());
    expect(getListings).toHaveBeenCalledTimes(1);
    expect(getListings).toHaveBeenCalledWith(["l2", "l1"]);
    expect(getListing).not.toHaveBeenCalled();
    expect(form.mock.calls[0][0]).toMatchObject({
      initial: { featuredListingIds: ["l2", "l1"] },
      titles: { l1: "Áo thun" },
    });
  });

  it("renders the form without titles when the read fails", async () => {
    vi.mocked(getListings).mockRejectedValue(new Error("listing down"));
    render(await SellerShopPage());
    expect(form.mock.calls[0][0]).toMatchObject({ titles: {} });
  });
});

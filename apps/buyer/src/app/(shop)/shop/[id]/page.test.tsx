import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const searchListings = vi.hoisted(() => vi.fn());
const getPublicBadges = vi.hoisted(() => vi.fn());
const view = vi.hoisted(() => vi.fn());

vi.mock("@/lib/gateway/search", () => ({ searchListings }));
const getShop = vi.hoisted(() => vi.fn());
const listFeaturedListings = vi.hoisted(() => vi.fn());
const redirect = vi.hoisted(() =>
  vi.fn((url: string) => {
    throw new Error(`redirect:${url}`);
  }),
);
const getListing = vi.hoisted(() => vi.fn());
const getListings = vi.hoisted(() => vi.fn());
const listBundlesBySeller = vi.hoisted(() => vi.fn());
vi.mock("@/lib/gateway/shops", async (orig) => ({
  ...(await orig<typeof import("@/lib/gateway/shops")>()),
  getShop,
}));
vi.mock("@/lib/gateway/listings", () => ({
  listFeaturedListings,
  getListing,
  getListings,
  listBundlesBySeller,
}));
vi.mock("next/navigation", () => ({
  redirect,
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
}));
vi.mock("@/features/cart/actions", () => ({ addBundleToCartAction: vi.fn() }));
vi.mock("@/lib/gateway/engagement", () => ({ isFollowing: vi.fn() }));
vi.mock("@/lib/gateway/reviews", () => ({
  getShopRatingSummary: vi.fn().mockResolvedValue(null),
}));
vi.mock("@/lib/gateway/verification", () => ({ getPublicBadges }));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: () => null }));
vi.mock("@/features/shop/ShopStorefrontView", () => ({
  ShopStorefrontView: (props: unknown) => {
    view(props);
    return null;
  },
}));

import ShopPage, { generateMetadata } from "./page";

beforeEach(() => {
  vi.clearAllMocks();
  getListings.mockResolvedValue(new Map());
  searchListings.mockResolvedValue({ items: [] });
  getPublicBadges.mockResolvedValue(new Map([["s1", false]]));
  getShop.mockResolvedValue({ kind: "none" });
  listFeaturedListings.mockResolvedValue([]);
  listBundlesBySeller.mockResolvedValue([]);
});

const shop = {
  shopId: "sh1",
  ownerId: "s1",
  name: "Tiệm An",
  slug: "tiem-an",
  province: 1,
  wardCode: "",
  tagline: "",
  bannerUrl: "",
  theme: "default",
  version: 1,
};

function featuring(ids: string[]) {
  getShop.mockImplementation(async (by: { shopId?: string }) =>
    by.shopId
      ? { kind: "found", shop: { ...shop, shopId: "s1" } }
      : { kind: "none" },
  );
  listFeaturedListings.mockResolvedValue(ids);
}

async function renderPage() {
  render(
    await ShopPage({
      params: Promise.resolve({ id: "s1" }),
      searchParams: Promise.resolve({}),
    }),
  );
  return view.mock.calls[0][0] as { fetchedFeatured?: unknown[] };
}

describe("ShopPage", () => {
  it("lists only the shop's own listings through a seller-filtered search", async () => {
    searchListings.mockResolvedValue({ items: [{ id: "l1", sellerId: "s1" }] });
    render(
      await ShopPage({
        params: Promise.resolve({ id: "s1" }),
        searchParams: Promise.resolve({}),
      }),
    );
    expect(searchListings).toHaveBeenCalledWith("", { sellerId: "s1" });
    expect(view.mock.calls[0][0]).toMatchObject({
      sellerId: "s1",
      listings: [{ id: "l1", sellerId: "s1" }],
    });
  });

  it("hands the ?sort= of the URL to the storefront view", async () => {
    render(
      await ShopPage({
        params: Promise.resolve({ id: "s1" }),
        searchParams: Promise.resolve({ sort: "price_asc" }),
      }),
    );
    expect(view.mock.calls[0][0]).toMatchObject({ sort: "price_asc" });
  });

  it("never falls back to other shops' listings when the search fails", async () => {
    searchListings.mockRejectedValue(new Error("down"));
    render(
      await ShopPage({
        params: Promise.resolve({ id: "s1" }),
        searchParams: Promise.resolve({}),
      }),
    );
    expect(view.mock.calls[0][0]).toMatchObject({ listings: [] });
  });

  it("[Featured listings appear first in the chosen order] fetches only featured ids missing from the shop listing", async () => {
    searchListings.mockResolvedValue({ items: [{ id: "l1", sellerId: "s1" }] });
    featuring(["l2", "l1", "l3"]);
    getListings.mockResolvedValue(
      new Map([
        ["l3", { id: "l3", sellerId: "s1", status: "published" }],
        ["l2", { id: "l2", sellerId: "s1", status: "published" }],
      ]),
    );
    const props = await renderPage();
    expect(getListings).toHaveBeenCalledTimes(1);
    expect(getListings).toHaveBeenCalledWith(["l2", "l3"]);
    expect(getListing).not.toHaveBeenCalled();
    expect(props.fetchedFeatured).toEqual([
      expect.objectContaining({ id: "l2" }),
      expect.objectContaining({ id: "l3" }),
    ]);
  });

  it("[Featured listings appear first in the chosen order] does not fetch when every featured id is already listed", async () => {
    searchListings.mockResolvedValue({ items: [{ id: "l1", sellerId: "s1" }] });
    featuring(["l1"]);
    const props = await renderPage();
    expect(getListing).not.toHaveBeenCalled();
    expect(props.fetchedFeatured).toEqual([]);
  });

  it("[A listing unpublished after being featured is skipped] a listing missing from the answer is not handed to the view", async () => {
    searchListings.mockResolvedValue({ items: [] });
    featuring(["gone"]);
    getListings.mockResolvedValue(new Map());
    const props = await renderPage();
    expect(getListings).toHaveBeenCalledWith(["gone"]);
    expect(props.fetchedFeatured ?? []).not.toContainEqual(
      expect.objectContaining({ id: "gone" }),
    );
    expect(view).toHaveBeenCalledTimes(1);
  });

  it("[A storefront outage does not break the page] renders when a featured fetch rejects", async () => {
    searchListings.mockResolvedValue({ items: [{ id: "l1", sellerId: "s1" }] });
    featuring(["l9"]);
    getListings.mockRejectedValue(new Error("down"));
    const props = await renderPage();
    expect(getListings).toHaveBeenCalledWith(["l9"]);
    expect(props.fetchedFeatured).toEqual([]);
    expect(view.mock.calls[0][0]).toMatchObject({
      listings: [{ id: "l1", sellerId: "s1" }],
    });
  });

  it("[A storefront outage does not break the page] makes no featured fetch without a shop", async () => {
    searchListings.mockResolvedValue({ items: [] });
    await renderPage();
    expect(listFeaturedListings).not.toHaveBeenCalled();
    expect(getListing).not.toHaveBeenCalled();
  });

  const combo = {
    id: "b1",
    sellerId: "s1",
    title: "Combo hè",
    listingIds: ["l1", "l2"],
    bundlePrice: 120000,
    createdAt: "",
  };

  it("[C7] renders the combo card with the saving and an add button when all listings are published", async () => {
    searchListings.mockResolvedValue({
      items: [
        { id: "l1", sellerId: "s1", title: "Áo thun", price: 100000 },
        { id: "l2", sellerId: "s1", title: "Quần short", price: 50000 },
      ],
    });
    listBundlesBySeller.mockResolvedValue([combo]);
    await renderPage();
    expect(screen.getByText(/Tiết kiệm 30\.000 VND/)).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Thêm combo vào giỏ" }),
    ).toBeInTheDocument();
  });

  it("[C2] renders the combo as unavailable without a button when a listing is unpublished", async () => {
    searchListings.mockResolvedValue({
      items: [{ id: "l1", sellerId: "s1", title: "Áo thun", price: 100000 }],
    });
    listBundlesBySeller.mockResolvedValue([combo]);
    await renderPage();
    expect(screen.getByText("Combo tạm không khả dụng")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Thêm combo vào giỏ" }),
    ).toBeNull();
  });
});

async function renderShop(id = "s1") {
  return render(
    await ShopPage({
      params: Promise.resolve({ id }),
      searchParams: Promise.resolve({}),
    }),
  );
}

describe("ShopPage verified badge", () => {
  it("[Verified seller's shop shows the badge] renders exactly 1 Đã xác minh badge", async () => {
    getPublicBadges.mockResolvedValue(new Map([["s1", true]]));
    await renderShop();
    expect(screen.getAllByText("Đã xác minh")).toHaveLength(1);
  });

  it("[Non-verified shops show no badge and no status] renders no badge and no status words", async () => {
    getPublicBadges.mockResolvedValue(new Map([["s1", false]]));
    const { container } = await renderShop();
    expect(screen.queryByText("Đã xác minh")).toBeNull();
    for (const w of ["Đang chờ duyệt", "Bị từ chối", "Chưa gửi hồ sơ"]) {
      expect(container.textContent).not.toContain(w);
    }
  });

  it("[Non-verified shops show no badge and no status] a seller missing from the response shows no badge", async () => {
    getPublicBadges.mockResolvedValue(new Map());
    await renderShop();
    expect(screen.queryByText("Đã xác minh")).toBeNull();
  });

  it("[Badge lookup failure does not break the page] still renders the storefront with 0 badges", async () => {
    getPublicBadges.mockRejectedValue(new Error("deadline exceeded"));
    await renderShop();
    expect(screen.queryByText("Đã xác minh")).toBeNull();
    expect(view).toHaveBeenCalledTimes(1);
  });

  it("[The badge call asks for the shop seller only] asks GetPublicBadges for the shop seller only", async () => {
    await renderShop("s9");
    expect(getPublicBadges).toHaveBeenCalledTimes(1);
    expect(getPublicBadges).toHaveBeenCalledWith(["s9"]);
  });
});

describe("ShopPage address", () => {
  const open = (id: string, searchParams: Record<string, string> = {}) =>
    ShopPage({
      params: Promise.resolve({ id }),
      searchParams: Promise.resolve(searchParams),
    });

  const foundBy = (key: string) =>
    getShop.mockImplementation(async (by: Record<string, string>) =>
      by[key] ? { kind: "found", shop } : { kind: "none" },
    );

  it("draws the shop id and keys the seller data by its owner", async () => {
    foundBy("shopId");
    render(await open("sh1"));
    expect(redirect).not.toHaveBeenCalled();
    expect(searchListings).toHaveBeenCalledWith("", { sellerId: "s1" });
    expect(listBundlesBySeller).toHaveBeenCalledWith("s1");
    expect(getPublicBadges).toHaveBeenCalledWith(["s1"]);
    expect(listFeaturedListings).toHaveBeenCalledWith("sh1");
    expect(view.mock.calls[0][0]).toMatchObject({
      sellerId: "s1",
      shop: { shopId: "sh1", name: "Tiệm An" },
    });
  });

  it("leads an owner id to the shop id and keeps the query", async () => {
    foundBy("ownerId");
    await expect(open("s1", { sort: "price_asc" })).rejects.toThrow(
      "redirect:/shop/sh1?sort=price_asc",
    );
  });

  it("leads a slug to the shop id", async () => {
    foundBy("slug");
    await expect(open("tiem-an")).rejects.toThrow("redirect:/shop/sh1");
  });

  it("draws a seller without a shop as before", async () => {
    render(await open("s1"));
    expect(redirect).not.toHaveBeenCalled();
    expect(searchListings).toHaveBeenCalledWith("", { sellerId: "s1" });
    expect(view.mock.calls[0][0]).toMatchObject({
      sellerId: "s1",
      shop: null,
    });
  });

  it("offers to try again when the shop cannot be read", async () => {
    getShop.mockResolvedValue({ kind: "unavailable" });
    render(await open("sh1", { sort: "price_asc" }));
    expect(screen.getByRole("link", { name: "Thử lại" })).toHaveAttribute(
      "href",
      "/shop/sh1?sort=price_asc",
    );
    expect(searchListings).not.toHaveBeenCalled();
    expect(view).not.toHaveBeenCalled();
  });
});

describe("a shop that is not active", () => {
  it("says that a shop is not active without a reason", async () => {
    for (const status of ["closed", "suspended"]) {
      getShop.mockResolvedValue({
        kind: "found",
        shop: { ...shop, status, suspendReason: "Bán hàng cấm" },
      });
      const params = Promise.resolve({ id: "sh1" });
      const ui = render(
        await ShopPage({ params, searchParams: Promise.resolve({}) }),
      );
      expect(screen.getByText("Tiệm An")).toBeTruthy();
      expect(
        screen.getByText("Cửa hàng hiện không hoạt động"),
      ).toBeTruthy();
      expect(ui.container.textContent).not.toContain("Bán hàng cấm");
      expect((await generateMetadata({ params })).robots).toMatchObject({
        index: false,
      });
      ui.unmount();
    }
    expect(view).not.toHaveBeenCalled();
    expect(searchListings).not.toHaveBeenCalled();
    expect(listBundlesBySeller).not.toHaveBeenCalled();
  });
});

import { Code, ConnectError } from "@connectrpc/connect";
import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { FABRICATED_PDP_TEXT } from "@/features/listing/domain/fabricatedText";
import { makeReviews } from "@/features/review/domain/reviewFixtures";
import { listAddresses } from "@/lib/gateway/addresses";
import { isFavorite } from "@/lib/gateway/engagement";
import { getCategory, getListing } from "@/lib/gateway/listings";
import { calculateShippingFee } from "@/lib/gateway/orders";
import { getActiveFlashSale } from "@/lib/gateway/promotion";
import {
  getListingRatingSummary,
  getShopRatingSummary,
  listReviews,
  listReviewsPage,
} from "@/lib/gateway/reviews";
import { getPrincipal } from "@/lib/gateway/session";
import { batchGetShops } from "@/lib/gateway/shops";
import ProductDetailPage from "./page";
import {
  makeListing,
  noVariantListing,
  rated,
  shopUnrated,
  unrated,
  variantListing,
} from "./pdpFixtures";

vi.mock("next/navigation", () => ({
  notFound: () => {
    throw new Error("NEXT_NOT_FOUND");
  },
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  usePathname: () => "/listing/L",
  useSearchParams: () => new URLSearchParams(),
}));
vi.mock("@/lib/gateway/shops", async (orig) => ({
  ...(await orig<typeof import("@/lib/gateway/shops")>()),
  batchGetShops: vi.fn(async () => new Map()),
}));
vi.mock("@/lib/gateway/listings", () => ({
  getListing: vi.fn(),
  getCategory: vi.fn(),
}));
vi.mock("@/lib/gateway/engagement", () => ({
  isFavorite: vi.fn().mockResolvedValue(false),
  listCollections: vi.fn().mockResolvedValue([]),
  recordView: vi.fn().mockResolvedValue(undefined),
}));
vi.mock("@/lib/gateway/notification", () => ({
  AlertType: { PRICE_DROP: 1, BACK_IN_STOCK: 2 },
  listAlertSubscriptions: vi.fn().mockResolvedValue([]),
}));
vi.mock("@/lib/gateway/addresses", () => ({
  listAddresses: vi.fn().mockResolvedValue([]),
}));
vi.mock("@/lib/gateway/orders", () => ({
  calculateShippingFee: vi.fn().mockResolvedValue(null),
}));
vi.mock("@/lib/gateway/promotion", () => ({ getActiveFlashSale: vi.fn() }));
vi.mock("@/lib/gateway/reviews", () => ({
  getListingRatingSummary: vi.fn(),
  getShopRatingSummary: vi.fn(),
  listReviews: vi.fn(),
  listReviewsPage: vi.fn(),
}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn(() => null) }));
vi.mock("@/features/cart/actions", () => ({ addToCartAction: vi.fn() }));
vi.mock("@fe-platform/analytics", () => ({ trackEcommerce: vi.fn() }));

// Client leaves with their own behaviour, and async server children that stream
// in their own Suspense boundaries, are stubbed: this file tests the page itself.
vi.mock("@/components/alerts/AlertToggle", () => ({ AlertToggle: () => null }));
vi.mock("@/features/engagement/AddToCollectionButton", () => ({
  AddToCollectionButton: () => null,
}));
vi.mock("@/features/engagement/FavoriteButton", () => ({
  FavoriteButton: ({ initial }: { initial: boolean }) => (
    <span data-testid="favorite-button" data-initial={String(initial)} />
  ),
}));
vi.mock("@/features/listing/ShareButton", () => ({ ShareButton: () => null }));
vi.mock("@/features/chat/ChatWithSellerButton", () => ({
  ChatWithSellerButton: () => <button type="button">Chat Ngay</button>,
}));
vi.mock("@/features/listing/LiveFlashSaleStock", () => ({
  LiveFlashSaleStock: () => null,
}));
vi.mock("@/features/recommendations/RecommendationsRow", () => ({
  RecommendationsRow: () => null,
}));
const reviewList = vi.hoisted(() => vi.fn());
vi.mock("@/features/review/ReviewList", () => ({
  ReviewList: (props: object) => {
    reviewList(props);
    return null;
  },
}));
vi.mock("@/features/review/AiReviewSummary", () => ({
  AiReviewSummary: () => null,
}));
vi.mock("@/features/listing/qa/QuestionList", () => ({
  QuestionList: () => null,
}));

type Params = Parameters<typeof ProductDetailPage>[0];

async function renderPage(
  searchParams: Awaited<NonNullable<Params["searchParams"]>> = {},
) {
  return render(
    await ProductDetailPage({
      params: Promise.resolve({ id: "L" }),
      searchParams: Promise.resolve(searchParams),
    }),
  );
}

const SHIPPING_RULE = {
  shippingFee: 20000,
  isFreeShipping: false,
  estimatedDeliveryAt: null,
  minFee: 20000,
  maxFee: 35000,
  freeShippingFrom: 500000,
};

function setup(
  over: {
    listing?: ReturnType<typeof makeListing> | null;
    rating?: typeof unrated;
    flash?: Awaited<ReturnType<typeof getActiveFlashSale>>;
  } = {},
) {
  vi.mocked(getListing).mockResolvedValue(
    over.listing === undefined ? noVariantListing : over.listing,
  );
  vi.mocked(calculateShippingFee).mockResolvedValue(SHIPPING_RULE);
  vi.mocked(getCategory).mockResolvedValue({
    id: "cat1",
    name: "Điện thoại",
    slug: "dien-thoai",
    parentId: "",
    displayOrder: 0,
    iconUrl: "",
  });
  vi.mocked(batchGetShops).mockResolvedValue(
    new Map([
      ["seller-abcdef123", { shopId: "sh1", name: "Cửa hàng Hoa Mai" }],
    ]),
  );
  vi.mocked(getListingRatingSummary).mockResolvedValue(over.rating ?? unrated);
  vi.mocked(getShopRatingSummary).mockResolvedValue(shopUnrated);
  vi.mocked(getActiveFlashSale).mockResolvedValue(
    over.flash ?? { active: false },
  );
  vi.mocked(listReviews).mockResolvedValue([]);
  vi.mocked(listReviewsPage).mockResolvedValue({
    reviews: [],
    total: 0,
    page: 1,
    pages: 1,
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  setup();
});

describe("ProductDetailPage: only real data", () => {
  it("shows no invented numbers for a listing with no reviews and no sale", async () => {
    const { container } = await renderPage();
    const ratingRow = screen.getByTestId("pdp-rating");
    expect(ratingRow).toHaveTextContent("Chưa có đánh giá");
    // No stars in the header rating row, no sold count, no compare-at price.
    expect(within(ratingRow).queryByRole("img")).toBeNull();
    const price = screen.getByTestId("pdp-price");
    expect(price.querySelector(".line-through")).toBeNull();
    expect(price).not.toHaveTextContent(/-\d+%/);
    expect(price).toHaveTextContent("1.000.000");
    for (const fake of FABRICATED_PDP_TEXT) {
      expect(container).not.toHaveTextContent(fake);
    }
    // the shipping / insurance texts with no data behind them are gone and
    // registered as fabricated; the row states the real threshold and range
    for (const gone of [
      "Miễn phí vận chuyển cho đơn hàng từ 0Đ",
      "(1-2 ngày)",
      "Bảo hiểm thiết bị và bảo vệ người mua",
    ]) {
      expect(FABRICATED_PDP_TEXT).toContain(gone);
      expect(container).not.toHaveTextContent(gone);
    }
    expect(container).toHaveTextContent("Vận chuyển");
    expect(container).toHaveTextContent("500.000");
    expect(container).toHaveTextContent("20.000");
    expect(container).toHaveTextContent("35.000");
    expect(listAddresses).not.toHaveBeenCalled();
    expect(calculateShippingFee).toHaveBeenCalledWith(0, 0, 0);
    expect(container.querySelector('img[src*="unsplash"]')).toBeNull();
  });

  it("names the sending province of the listing", async () => {
    setup({ listing: makeListing({ shipFromProvince: 48 }) });
    const { container } = await renderPage();
    expect(container).toHaveTextContent("Gửi từ Đà Nẵng.");
  });

  it("never guesses a Mall badge from the price or a brand keyword", async () => {
    setup({
      listing: makeListing({
        price: 6_000_000,
        title: "Apple Sony Nike Chính Hãng",
      }),
    });
    const { container } = await renderPage();
    expect(container).not.toHaveTextContent(/mall/i);
  });

  it("shows the rating with a Rate and the count when there are reviews", async () => {
    setup({ rating: rated });
    await renderPage();
    const ratingRow = screen.getByTestId("pdp-rating");
    expect(
      within(ratingRow).getByRole("img", { name: "4.2 trên 5 sao" }),
    ).toBeInTheDocument();
    expect(ratingRow).toHaveTextContent("4.2");
    expect(ratingRow).toHaveTextContent("12 đánh giá");
    expect(ratingRow).not.toHaveTextContent("Chưa có đánh giá");
  });

  it("shows the real flash-sale discount: regular price struck through, sale price, computed percent", async () => {
    setup({
      flash: {
        active: true,
        campaign: {
          id: "c1",
          salePrice: 800_000,
          stockCap: 10,
          perBuyerLimit: 0,
          stockSold: 2,
          remaining: 8,
        },
      } as never,
    });
    await renderPage();
    const price = screen.getByTestId("pdp-price");
    const struck = price.querySelector(".line-through");
    expect(struck).not.toBeNull();
    expect(struck).toHaveTextContent("1.000.000");
    expect(price).toHaveTextContent("800.000");
    expect(price).toHaveTextContent("-20%");
  });

  it("applies a variant-specific campaign only while that variant is shown", async () => {
    const flash = {
      active: true,
      campaign: {
        id: "c1",
        variantId: "v2",
        salePrice: 1_200_000,
        stockCap: 5,
        perBuyerLimit: 0,
        stockSold: 0,
        remaining: 5,
      },
    } as never;
    setup({ listing: variantListing, flash });
    const { unmount } = await renderPage({ variant: "v2" });
    expect(
      screen.getByTestId("pdp-price").querySelector(".line-through"),
    ).toHaveTextContent("1.500.000");
    expect(screen.getByTestId("pdp-price")).toHaveTextContent("1.200.000");
    unmount();
    await renderPage({ variant: "v1" });
    expect(
      screen.getByTestId("pdp-price").querySelector(".line-through"),
    ).toBeNull();
  });

  it("ignores a flash-sale price that is not below the regular price", async () => {
    setup({
      flash: {
        active: true,
        campaign: {
          id: "c1",
          salePrice: 1_200_000,
          stockCap: 1,
          perBuyerLimit: 0,
          stockSold: 0,
          remaining: 1,
        },
      } as never,
    });
    await renderPage();
    expect(
      screen.getByTestId("pdp-price").querySelector(".line-through"),
    ).toBeNull();
  });
});

describe("ProductDetailPage: anatomy", () => {
  it("has exactly one h1 with the title, in the order breadcrumb, header, shop card, anchor nav, sections", async () => {
    await renderPage();
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(
      "Điện thoại Demo",
    );

    const order = [
      screen.getByRole("navigation", { name: "Breadcrumb" }),
      screen.getByRole("heading", { level: 1 }),
      screen.getByTestId("shop-header-card"),
      screen.getByRole("navigation", { name: "Nội dung sản phẩm" }),
      document.getElementById("specs") as HTMLElement,
      document.getElementById("reviews") as HTMLElement,
      document.getElementById("qa") as HTMLElement,
    ];
    for (let i = 0; i < order.length - 1; i++) {
      expect(
        order[i].compareDocumentPosition(order[i + 1]) &
          Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    }
  });

  it("breadcrumb is Trang chủ > category > title", async () => {
    await renderPage();
    const crumbs = within(
      screen.getByRole("navigation", { name: "Breadcrumb" }),
    );
    expect(crumbs.getByRole("link", { name: "Trang chủ" })).toHaveAttribute(
      "href",
      "/",
    );
    expect(crumbs.getByRole("link", { name: "Điện thoại" })).toHaveAttribute(
      "href",
      "/search?category=cat1",
    );
    expect(crumbs.getByText("Điện thoại Demo")).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  it("renders stock and category in a Descriptions block followed by the description", async () => {
    await renderPage();
    const specs = document.getElementById("specs") as HTMLElement;
    const stock = within(specs).getByText("Kho hàng");
    expect(stock.tagName).toBe("DT");
    expect(stock.parentElement).toHaveTextContent("Kho hàng12 sản phẩm");
    expect(within(specs).getByText("Danh mục").parentElement).toHaveTextContent(
      "Điện thoại",
    );
    expect(specs).toHaveTextContent("Mô tả sản phẩm");
    // No invented rows.
    expect(specs).not.toHaveTextContent("Thương hiệu");
    expect(specs).not.toHaveTextContent("Gửi từ");
  });

  it("has the anchor nav with links matching the always-rendered section ids and no tabs", async () => {
    await renderPage();
    const nav = screen.getByRole("navigation", { name: "Nội dung sản phẩm" });
    const hrefs = within(nav)
      .getAllByRole("link")
      .map((a) => a.getAttribute("href"));
    expect(hrefs).toEqual(["#specs", "#reviews", "#qa"]);
    for (const id of ["specs", "reviews", "qa"]) {
      expect(document.getElementById(id)).not.toBeNull();
    }
    expect(screen.queryByRole("tablist")).toBeNull();
    expect(screen.queryByRole("tab")).toBeNull();
    // Sticky from lg only; below it the nav scrolls horizontally.
    expect(nav).toHaveClass("lg:sticky", "overflow-x-auto");
    expect(nav).not.toHaveClass("sticky");
  });

  it("renders the shop name from the shop-display-name contract in the shop card", async () => {
    await renderPage();
    expect(screen.getByTestId("shop-name")).toHaveTextContent(
      "Cửa hàng Hoa Mai",
    );
    expect(screen.getByRole("link", { name: "Xem Shop" })).toHaveAttribute(
      "href",
      "/shop/sh1",
    );
  });

  it("does not wait for the reviews (they stream in their own boundaries)", async () => {
    vi.mocked(listReviews).mockReturnValue(new Promise(() => {}));
    await renderPage();
    expect(screen.getByRole("heading", { level: 1 })).toBeInTheDocument();
  });

  it("asks the server for the ?rpage page and ?rating filter instead of all reviews", async () => {
    await renderPage({ rpage: "11", rating: "4" });
    expect(listReviewsPage).toHaveBeenCalledWith("L", { rating: 4, page: 11 });
  });

  it("calls notFound only when the listing does not exist", async () => {
    setup({ listing: null });
    await expect(
      ProductDetailPage({
        params: Promise.resolve({ id: "nope" }),
        searchParams: Promise.resolve({}),
      }),
    ).rejects.toThrow("NEXT_NOT_FOUND");
  });

  it("rejects with the error of a failed listing read", async () => {
    const outage = new ConnectError("listing is down", Code.Unavailable);
    vi.mocked(getListing).mockRejectedValue(outage);
    await expect(renderPage()).rejects.toBe(outage);
  });
});

describe("ProductDetailPage: variant from the URL", () => {
  it("shows the variant's price, stock and SKU in the first server render for ?variant=", async () => {
    setup({ listing: variantListing });
    await renderPage({ variant: "v2" });
    expect(screen.getByRole("radio", { name: "256GB" })).toBeChecked();
    expect(screen.getByTestId("pdp-price")).toHaveTextContent("1.500.000");
    const specs = document.getElementById("specs") as HTMLElement;
    expect(within(specs).getByText("Kho hàng").parentElement).toHaveTextContent(
      "3 sản phẩm",
    );
    expect(screen.getByTestId("pdp-sku")).toHaveTextContent("SKU-256");
    expect(screen.getByTestId("pdp-stock")).toHaveTextContent(
      "3 sản phẩm có sẵn",
    );
  });

  it("falls back to the first in-stock variant for an unknown id", async () => {
    setup({ listing: variantListing });
    await renderPage({ variant: "does-not-exist" });
    expect(screen.getByRole("radio", { name: "128GB" })).toBeChecked();
    expect(screen.getByTestId("pdp-price")).toHaveTextContent("1.000.000");
  });

  it("disables an out-of-stock variant with an Hết hàng tag", async () => {
    setup({ listing: variantListing });
    await renderPage();
    const gone = screen.getByRole("radio", { name: /512GB/ });
    expect(gone).toBeDisabled();
    expect(gone).toHaveAttribute("aria-disabled", "true");
  });
});

describe("ProductDetailPage: saved favorite", () => {
  it("shows a filled heart for a listing the signed-in buyer already favorited", async () => {
    vi.mocked(getPrincipal).mockReturnValueOnce({
      id: "u-1",
      name: "b",
      scopes: [],
    } as never);
    vi.mocked(isFavorite).mockResolvedValueOnce(true);
    await renderPage();
    expect(isFavorite).toHaveBeenCalledWith("L");
    expect(screen.getByTestId("favorite-button")).toHaveAttribute(
      "data-initial",
      "true",
    );
  });

  it("does not ask for favorite state for an anonymous visitor", async () => {
    vi.mocked(isFavorite).mockClear();
    await renderPage();
    expect(isFavorite).not.toHaveBeenCalled();
    expect(screen.getByTestId("favorite-button")).toHaveAttribute(
      "data-initial",
      "false",
    );
  });
});

describe("ProductDetailPage: review moderation", () => {
  it("lists the reviews without a hide control for an admin session", async () => {
    vi.mocked(getPrincipal).mockReturnValueOnce({
      id: "u3",
      name: "A",
      scopes: ["buyer", "admin"],
    } as never);
    vi.mocked(listReviewsPage).mockResolvedValue({
      reviews: makeReviews(3),
      total: 3,
      page: 1,
      pages: 1,
    });
    const { ReviewList } = await vi.importActual<
      typeof import("@/features/review/ReviewList")
    >("@/features/review/ReviewList");
    await renderPage();
    render(await ReviewList(reviewList.mock.lastCall?.[0]));
    expect(screen.getAllByTestId("review-item")).toHaveLength(3);
    expect(screen.queryByTestId("hide-review")).toBeNull();
    expect(screen.queryByRole("button", { name: "Ẩn" })).toBeNull();
  });
});

describe("ProductDetailPage: report control", () => {
  it("hides the report control from the owner", async () => {
    // Moderation UI: Seller does not see the control on their own listing
    vi.mocked(getPrincipal).mockReturnValueOnce({
      id: "seller-abcdef123",
      name: "s",
      scopes: [],
    } as never);
    await renderPage();
    expect(screen.queryByText("Báo cáo tin đăng")).toBeNull();
  });

  it("shows the report control to a signed-in non-owner", async () => {
    // Moderation UI: Signed-in buyer sees the report control
    vi.mocked(getPrincipal).mockReturnValueOnce({
      id: "u-1",
      name: "b",
      scopes: [],
    } as never);
    await renderPage();
    expect(
      screen.getByRole("button", { name: "Báo cáo tin đăng" }),
    ).toBeInTheDocument();
  });

  it("shows a guest a login link returning to the product page", async () => {
    // Moderation UI: Guest is sent to login and back (unit level)
    await renderPage();
    expect(
      screen.getByRole("link", { name: "Báo cáo tin đăng" }),
    ).toHaveAttribute("href", "/login?returnUrl=%2Flisting%2FL");
  });
});

describe("ProductDetailPage: shop rating summary", () => {
  it("shows the seller's average when rated and Chưa có đánh giá when not", async () => {
    vi.mocked(getShopRatingSummary).mockResolvedValue({
      ...shopUnrated,
      averageRating: 4.3,
      reviewCount: 7,
    });
    const first = await renderPage();
    expect(screen.getByTestId("shop-rating-summary")).toHaveTextContent(
      "4.3 / 5.0",
    );
    expect(getShopRatingSummary).toHaveBeenCalledWith(
      noVariantListing.sellerId,
    );
    first.unmount();

    vi.mocked(getShopRatingSummary).mockResolvedValue(shopUnrated);
    await renderPage();
    expect(screen.getByTestId("shop-rating-summary")).toHaveTextContent(
      "Chưa có đánh giá",
    );
  });
});

describe("ProductDetailPage: accessibility", () => {
  it.each([
    ["without variants", noVariantListing, rated],
    ["with variants", variantListing, unrated],
    ["sold out", makeListing({ stock: 0 }), unrated],
  ])("a listing %s has no axe violations", async (_name, listing, rating) => {
    setup({ listing, rating });
    await renderPage();
    expect(await violations(document.body)).toEqual([]);
  });
});

import { ReviewSentiment } from "@fe-platform/contract/platform/ai/v1/ai_pb";
import { within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { makeReviews } from "@/features/review/domain/reviewFixtures";
import { summarizeReviews } from "@/lib/gateway/ai";
import { getActiveFlashSale } from "@/lib/gateway/promotion";
import { getRecommendations } from "@/lib/gateway/recommendations";
import { renderComplete, renderShell } from "@/test/serverRender";
import ProductDetailPage from "./page";
import {
  makeListing,
  noVariantListing,
  rated,
  shopUnrated,
} from "./pdpFixtures";

vi.mock("next/navigation", () => ({
  notFound: vi.fn(),
  useRouter: () => ({ push: vi.fn(), replace: vi.fn(), refresh: vi.fn() }),
  usePathname: () => "/listing/L",
  useSearchParams: () => new URLSearchParams(),
}));
vi.mock("@/lib/gateway/shops", async (orig) => ({
  ...(await orig<typeof import("@/lib/gateway/shops")>()),
  batchGetShops: vi.fn(async () => new Map()),
}));
vi.mock("@/lib/gateway/listings", () => ({
  getListing: async () => noVariantListing,
  getCategory: async () => null,
}));
vi.mock("@/lib/gateway/engagement", () => ({
  isFavorite: async () => false,
  listCollections: async () => [],
  recordView: async () => undefined,
  listQuestionsByListing: async () => [],
}));
vi.mock("@/lib/gateway/notification", () => ({
  AlertType: { PRICE_DROP: 1, BACK_IN_STOCK: 2 },
  listAlertSubscriptions: async () => [],
}));
vi.mock("@/lib/gateway/addresses", () => ({ listAddresses: async () => [] }));
vi.mock("@/lib/gateway/orders", () => ({
  calculateShippingFee: async () => null,
}));
vi.mock("@/lib/gateway/promotion", () => ({
  getActiveFlashSale: vi.fn(),
  getFlashSaleStock: vi.fn(),
}));
vi.mock("@/lib/gateway/reviews", () => ({
  getListingRatingSummary: async () => rated,
  getShopRatingSummary: async () => shopUnrated,
  listReviews: async () => makeReviews(3),
  listReviewsPage: async () => ({
    reviews: makeReviews(3),
    total: 3,
    page: 1,
    pages: 1,
  }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: () => null,
  getToken: () => undefined,
}));
vi.mock("@/lib/gateway/ai", () => ({ summarizeReviews: vi.fn() }));
vi.mock("@/lib/gateway/recommendations", () => ({
  getRecommendations: vi.fn(),
  RecommendationContext: { HOMEPAGE: 1, SIMILAR_ITEMS: 2 },
}));

const recommendations = {
  items: [
    makeListing({ id: "R1", title: "Gợi ý 1" }),
    makeListing({ id: "R2", title: "Gợi ý 2" }),
  ],
  requestId: "req-1",
  placementId: "similar_items",
  modelVersion: "m1",
};
const summary = {
  summary: "Pin tốt, giao nhanh",
  pros: ["Pin tốt"],
  cons: [],
  sentiment: ReviewSentiment.POSITIVE,
  requestId: "req-2",
  modelVersion: "m1",
};

const page = () =>
  ProductDetailPage({
    params: Promise.resolve({ id: "L" }),
    searchParams: Promise.resolve({}),
  });

const busyRows = (body: HTMLElement) =>
  body.querySelectorAll('section[aria-busy="true"]');

beforeEach(() => {
  vi.mocked(getActiveFlashSale).mockResolvedValue({ active: false });
  vi.mocked(getRecommendations).mockResolvedValue(recommendations);
  vi.mocked(summarizeReviews).mockResolvedValue(summary);
});

describe("ProductDetailPage streaming", () => {
  it("flushes header, price and actions while ai hangs", async () => {
    vi.mocked(getRecommendations).mockReturnValue(new Promise(() => {}));
    vi.mocked(summarizeReviews).mockReturnValue(new Promise(() => {}));
    const shell = await renderShell(await page());
    const view = within(shell);

    expect(view.getByRole("heading", { level: 1 })).toHaveTextContent(
      "Điện thoại Demo",
    );
    expect(view.getByTestId("pdp-price")).toHaveTextContent("1.000.000");
    expect(view.getByTestId("pdp-add-to-cart")).toHaveTextContent(
      "Thêm vào giỏ",
    );
    expect(
      view
        .getByTestId("review-summary")
        .previousElementSibling?.querySelector("[data-variant='text']"),
    ).toBeInstanceOf(HTMLElement);
    expect(view.queryByTestId("ai-review-summary")).toBeNull();
    expect(busyRows(shell)).toHaveLength(1);
    expect(
      busyRows(shell)[0].querySelectorAll("[data-variant='card']"),
    ).toHaveLength(6);
  });

  it("the similar-items row replaces its skeleton", async () => {
    vi.mocked(getRecommendations).mockReturnValueOnce(new Promise(() => {}));
    const shell = await renderShell(await page());
    expect(busyRows(shell)).toHaveLength(1);
    expect(shell).not.toHaveTextContent("Sản phẩm tương tự");

    const body = await renderComplete(await page());
    expect(busyRows(body)).toHaveLength(0);
    expect(body).toHaveTextContent("Sản phẩm tương tự");
    expect(within(body).getByTestId("ai-review-summary")).toHaveTextContent(
      "Pin tốt, giao nhanh",
    );
  });

  it("an empty answer leaves neither a row nor a skeleton", async () => {
    vi.mocked(getRecommendations).mockResolvedValue({
      ...recommendations,
      items: [],
    });
    const body = await renderComplete(await page());
    expect(busyRows(body)).toHaveLength(0);
    expect(body.querySelector("[data-recs-request-id]")).toBeNull();
  });
});

describe("ProductDetailPage composition", () => {
  it("the similar-items row follows the Q&A", async () => {
    const body = await renderComplete(await page());
    const qa = body.querySelector("#qa") as HTMLElement;
    const row = body.querySelector("[data-recs-request-id]") as HTMLElement;
    expect(
      qa.compareDocumentPosition(row) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(qa.contains(row)).toBe(false);
  });

  it("gallery and info are columns of one grid", async () => {
    const body = await renderComplete(await page());
    const gallery = within(body).getByTestId("gallery-stage");
    const title = within(body).getByRole("heading", { level: 1 });
    const grid = title.closest(".grid") as HTMLElement;
    expect(grid).toHaveClass(
      "grid-cols-1",
      "md:grid-cols-2",
      "lg:grid-cols-12",
    );
    expect(grid.children).toHaveLength(2);
    expect(grid.children[0].contains(gallery)).toBe(true);
    expect(grid.children[1].contains(title)).toBe(true);
    expect(grid.children[0]).toHaveClass("lg:col-span-6");
    expect(grid.children[1]).toHaveClass("lg:col-span-6");
  });

  it("an active campaign renders the stock meter with its price, cap and remaining", async () => {
    vi.mocked(getActiveFlashSale).mockResolvedValue({
      active: true,
      campaign: {
        id: "fs1",
        listingId: "L",
        variantId: "",
        salePrice: 499_000,
        stockCap: 50,
        perBuyerLimit: 0,
        stockSold: 3,
        remaining: 47,
      },
    });
    const body = await renderComplete(await page());
    const meter = within(body).getByTestId("flash-sale-stock");
    expect(meter).toHaveAttribute("data-remaining", "47");
    expect(meter).toHaveAttribute("data-stock-cap", "50");
    const banner = meter.closest("[data-listing-id]");
    expect(banner).toHaveAttribute("data-listing-id", "L");
    expect(banner).toHaveTextContent("499.000đ");
  });

  it("an ended campaign renders no stock meter", async () => {
    vi.mocked(getActiveFlashSale).mockResolvedValue({
      active: false,
      campaign: {
        id: "fs1",
        listingId: "L",
        variantId: "",
        salePrice: 499_000,
        stockCap: 50,
        perBuyerLimit: 0,
        stockSold: 3,
        remaining: 47,
      },
    });
    const body = await renderComplete(await page());
    expect(within(body).queryByTestId("flash-sale-stock")).toBeNull();
  });
});

import { beforeEach, describe, expect, it, vi } from "vitest";

import { getListing } from "@/lib/gateway/listings";
import { getActiveFlashSale } from "@/lib/gateway/promotion";
import { getListingRatingSummary } from "@/lib/gateway/reviews";
import { renderComplete } from "@/test/serverRender";
import ProductDetailPage, { generateMetadata } from "./page";
import {
  makeListing,
  noVariantListing,
  rated,
  shopUnrated,
  unrated,
  variantListing,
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
  getListing: vi.fn(),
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
  getListingRatingSummary: vi.fn(),
  getShopRatingSummary: async () => shopUnrated,
  listReviews: async () => [],
  listReviewsPage: async () => ({ reviews: [], total: 0, page: 1, pages: 1 }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: () => null,
  getToken: () => undefined,
}));
vi.mock("@/lib/gateway/ai", () => ({ summarizeReviews: vi.fn() }));
vi.mock("@/lib/gateway/recommendations", () => ({
  getRecommendations: async () => ({ items: [] }),
  RecommendationContext: { HOMEPAGE: 1, SIMILAR_ITEMS: 2 },
}));

async function serve(searchParams: Record<string, string> = {}) {
  const root = await renderComplete(
    await ProductDetailPage({
      params: Promise.resolve({ id: "L" }),
      searchParams: Promise.resolve(searchParams),
    }),
  );
  const blocks = root.querySelectorAll('script[type="application/ld+json"]');
  expect(blocks).toHaveLength(1);
  const raw = blocks[0]?.textContent ?? "";
  return { root, raw, product: JSON.parse(raw) };
}

function flashSale(salePrice: number, variantId = "") {
  vi.mocked(getActiveFlashSale).mockResolvedValue({
    active: true,
    campaign: {
      id: "c1",
      variantId,
      salePrice,
      stockCap: 10,
      perBuyerLimit: 0,
      stockSold: 2,
      remaining: 8,
    },
  } as never);
}

beforeEach(() => {
  vi.mocked(getListing).mockResolvedValue(noVariantListing);
  vi.mocked(getActiveFlashSale).mockResolvedValue({ active: false });
  vi.mocked(getListingRatingSummary).mockResolvedValue(unrated);
});

describe("product structured data", () => {
  it("SEO-46 describes the listing as one product in stock", async () => {
    const { product } = await serve();
    expect(product).toEqual({
      "@context": "https://schema.org",
      "@type": "Product",
      name: "Điện thoại Demo",
      description: "Mô tả sản phẩm Dòng hai",
      image: ["http://x/1.png", "http://x/2.png"],
      url: "http://localhost:3000/listing/L",
      offers: {
        "@type": "Offer",
        url: "http://localhost:3000/listing/L",
        price: 1_000_000,
        priceCurrency: "VND",
        availability: "https://schema.org/InStock",
      },
    });
  });

  it("SEO-46 uses the text of the meta description and omits missing images", async () => {
    vi.mocked(getListing).mockResolvedValue(
      makeListing({ description: " ", imageKeys: [], imageUrl: undefined }),
    );
    const { product } = await serve();
    const meta = await generateMetadata({
      params: Promise.resolve({ id: "L" }),
    });
    expect(product.description).toBe(meta.description);
    expect(product).not.toHaveProperty("image");
  });

  it("SEO-47 says out of stock when the shown variant is sold out", async () => {
    vi.mocked(getListing).mockResolvedValue(makeListing({ stock: 0 }));
    expect((await serve()).product.offers.availability).toBe(
      "https://schema.org/OutOfStock",
    );

    vi.mocked(getListing).mockResolvedValue(variantListing);
    expect((await serve()).product.offers.availability).toBe(
      "https://schema.org/InStock",
    );
    expect((await serve({ variant: "v3" })).product.offers.availability).toBe(
      "https://schema.org/OutOfStock",
    );
  });

  it("SEO-48 carries a rating only when there are reviews", async () => {
    expect((await serve()).product).not.toHaveProperty("aggregateRating");

    vi.mocked(getListingRatingSummary).mockResolvedValue(rated);
    expect((await serve()).product.aggregateRating).toEqual({
      "@type": "AggregateRating",
      ratingValue: 4.2,
      reviewCount: 12,
    });
  });

  it("SEO-49 a title with a closing script tag stays inside the block", async () => {
    const title = 'Đèn </script><script>alert(1)</script> "A & B"';
    vi.mocked(getListing).mockResolvedValue(makeListing({ title }));
    const { root, raw, product } = await serve();
    expect(raw).not.toContain("<");
    expect(product.name).toBe(title);
    expect(
      [...root.querySelectorAll("script")].map((el) => el.textContent),
    ).not.toContain("alert(1)");
  });

  it("SEO-50 offers the price the page shows", async () => {
    flashSale(800_000);
    expect((await serve()).product.offers.price).toBe(800_000);

    flashSale(1_200_000);
    expect((await serve()).product.offers.price).toBe(1_000_000);

    vi.mocked(getListing).mockResolvedValue(variantListing);
    flashSale(1_200_000, "v2");
    expect((await serve({ variant: "v2" })).product.offers.price).toBe(
      1_200_000,
    );
    expect((await serve({ variant: "v1" })).product.offers.price).toBe(
      1_000_000,
    );
  });
});

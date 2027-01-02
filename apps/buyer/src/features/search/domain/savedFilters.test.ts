import { describe, expect, it } from "vitest";

import {
  buildSearchHref,
  parseSearchParams,
  savedFiltersJson,
  savedSearchHref,
} from "./url";

const state = parseSearchParams({
  q: "áo",
  category: "c1",
  seller: "s1",
  brand: "SAMSUNG",
  minPrice: "1000",
  maxPrice: "2000",
  minRating: "4",
  "sku.color": "do,xanh-la",
  sort: "newest",
  page: "3",
});

describe("filters of a saved search", () => {
  it("are kept under the keys of the search service", () => {
    expect(JSON.parse(savedFiltersJson(state))).toEqual({
      category_id: "c1",
      seller_id: "s1",
      brand_code: "SAMSUNG",
      min_price: "1000",
      max_price: "2000",
      min_rating: "4",
      "sku.color": "do,xanh-la",
    });
    expect(savedFiltersJson(parseSearchParams({ q: "áo" }))).toBe("");
  });

  it("come back when the saved search is opened", () => {
    expect(savedSearchHref("áo", savedFiltersJson(state))).toBe(
      buildSearchHref(state, { sort: "relevance" }),
    );
    expect(savedSearchHref("áo", "not json")).toBe(
      buildSearchHref(parseSearchParams({ q: "áo" })),
    );
  });
});

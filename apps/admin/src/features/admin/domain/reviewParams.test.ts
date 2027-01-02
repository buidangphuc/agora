import { describe, expect, it } from "vitest";

import { parseReviewParams, reviewsHref } from "./reviewParams";

describe("parseReviewParams", () => {
  it.each([
    [{}, { listing: "", rating: 0, page: 1, hidden: false }],
    [
      { listing: " l-1 ", rating: "2", page: "3" },
      { listing: "l-1", rating: 2, page: 3, hidden: false },
    ],
    [
      { listing: ["l-1", "l-2"] },
      { listing: "l-1", rating: 0, page: 1, hidden: false },
    ],
    [
      { listing: "l-1", rating: "6", page: "0" },
      { listing: "l-1", rating: 0, page: 1, hidden: false },
    ],
    [
      { listing: "l-1", rating: "1.5", page: "-2" },
      { listing: "l-1", rating: 0, page: 1, hidden: false },
    ],
    [
      { listing: "l-1", rating: "abc", page: "1e9" },
      { listing: "l-1", rating: 0, page: 1, hidden: false },
    ],
    [
      { listing: "x".repeat(129), page: "9999999" },
      { listing: "", rating: 0, page: 1, hidden: false },
    ],
    [
      { listing: "l-1", rating: "2", page: "2", view: "hidden" },
      { listing: "l-1", rating: 0, page: 2, hidden: true },
    ],
    [
      { listing: "l-1", view: "all" },
      { listing: "l-1", rating: 0, page: 1, hidden: false },
    ],
  ])("reads %j", (sp, want) => {
    expect(parseReviewParams(sp)).toEqual(want);
  });
});

describe("reviewsHref", () => {
  it("carries the listing, the filter and the page", () => {
    expect(reviewsHref("l-1")).toBe("/admin/reviews?listing=l-1");
    expect(reviewsHref("a&b", 2, 3)).toBe(
      "/admin/reviews?listing=a%26b&rating=2&page=3",
    );
    expect(reviewsHref("l-1", 0, 2, true)).toBe(
      "/admin/reviews?listing=l-1&view=hidden&page=2",
    );
  });
});

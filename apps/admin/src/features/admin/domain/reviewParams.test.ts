import { describe, expect, it } from "vitest";

import {
  hideReasonError,
  parseReviewParams,
  reviewsHref,
} from "./reviewParams";

describe("parseReviewParams", () => {
  it.each([
    [{}, { listing: "", rating: 0, page: 1 }],
    [
      { listing: " l-1 ", rating: "2", page: "3" },
      { listing: "l-1", rating: 2, page: 3 },
    ],
    [{ listing: ["l-1", "l-2"] }, { listing: "l-1", rating: 0, page: 1 }],
    [
      { listing: "l-1", rating: "6", page: "0" },
      { listing: "l-1", rating: 0, page: 1 },
    ],
    [
      { listing: "l-1", rating: "1.5", page: "-2" },
      { listing: "l-1", rating: 0, page: 1 },
    ],
    [
      { listing: "l-1", rating: "abc", page: "1e9" },
      { listing: "l-1", rating: 0, page: 1 },
    ],
    [
      { listing: "x".repeat(129), page: "9999999" },
      { listing: "", rating: 0, page: 1 },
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
  });
});

describe("hideReasonError", () => {
  it("needs 1 to 500 characters that are not all spaces", () => {
    expect(hideReasonError("")).toBe("Vui lòng nhập lý do ẩn.");
    expect(hideReasonError("   ")).toBe("Vui lòng nhập lý do ẩn.");
    expect(hideReasonError("a".repeat(501))).toBe("Lý do ẩn tối đa 500 ký tự.");
    expect(hideReasonError(` ${"a".repeat(500)} `)).toBeNull();
    expect(hideReasonError("😀".repeat(500))).toBeNull();
  });
});

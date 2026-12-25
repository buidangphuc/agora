import { describe, expect, it } from "vitest";

import {
  hideReasonError,
  parseReviewParams,
  reviewsHref,
  unhideReasonError,
} from "./reviewParams";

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

describe("hideReasonError", () => {
  it("needs 1 to 500 characters that are not all spaces", () => {
    expect(hideReasonError("")).toBe("Vui lòng nhập lý do ẩn.");
    expect(hideReasonError("   ")).toBe("Vui lòng nhập lý do ẩn.");
    expect(hideReasonError("a".repeat(501))).toBe("Lý do ẩn tối đa 500 ký tự.");
    expect(hideReasonError(` ${"a".repeat(500)} `)).toBeNull();
    expect(hideReasonError("😀".repeat(500))).toBeNull();
  });
});

describe("unhideReasonError", () => {
  it("needs 1 to 500 characters that are not all spaces", () => {
    expect(unhideReasonError("  ")).toBe("Vui lòng nhập lý do hiện lại.");
    expect(unhideReasonError("a".repeat(501))).toBe(
      "Lý do hiện lại tối đa 500 ký tự.",
    );
    expect(unhideReasonError("Ẩn nhầm")).toBeNull();
  });
});

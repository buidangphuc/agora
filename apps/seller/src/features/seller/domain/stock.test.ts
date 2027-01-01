import { describe, expect, it } from "vitest";

import { knownForWholeWindow, outOfStockText } from "./stock";

describe("outOfStockText", () => {
  it.each([
    [0, "0 giờ"],
    [0.25, "dưới 1 giờ"],
    [1, "1 giờ"],
    [5.9, "5 giờ"],
    [23.99, "23 giờ"],
    [48, "2 ngày"],
    [48.5, "2 ngày"],
    [84, "3 ngày 12 giờ"],
    [720, "30 ngày"],
  ])("writes %s hours as %s", (hours, text) => {
    expect(outOfStockText(hours)).toBe(text);
  });
});

describe("knownForWholeWindow", () => {
  const now = Date.parse("2026-12-31T00:00:00.000Z");

  it("is true from 30 days on", () => {
    expect(knownForWholeWindow("2026-12-01T00:00:00.000Z", now)).toBe(true);
    expect(knownForWholeWindow("2026-10-01T00:00:00.000Z", now)).toBe(true);
  });

  it("is false for a younger unit", () => {
    expect(knownForWholeWindow("2026-12-01T00:00:01.000Z", now)).toBe(false);
  });
});

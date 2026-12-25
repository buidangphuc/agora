import { describe, expect, it } from "vitest";

import { daysInRange, parseRange, rangeWindow, ratio } from "./analyticsRange";

const NOW = Date.parse("2026-10-10T00:00:00Z");
const day = (d: string) => ({ day: d, revenue: 1, orderCount: 1 });

describe("parseRange", () => {
  it("accepts the three ranges and defaults everything else", () => {
    expect(parseRange("30d")).toBe("30d");
    expect(parseRange("90d")).toBe("90d");
    expect(parseRange("7d")).toBe("7d");
    expect(parseRange("bogus")).toBe("7d");
    expect(parseRange(undefined)).toBe("7d");
    expect(parseRange(["90d", "7d"])).toBe("90d");
  });
});

describe("daysInRange", () => {
  const days = [
    day("2026-10-09"),
    day("2026-10-01"),
    day("2026-09-20"),
    day("2026-07-20"),
  ];
  it("keeps only the days inside the range", () => {
    expect(daysInRange(days, "7d", NOW).map((d) => d.day)).toEqual([
      "2026-10-09",
    ]);
    expect(daysInRange(days, "30d", NOW).map((d) => d.day)).toEqual([
      "2026-10-09",
      "2026-10-01",
      "2026-09-20",
    ]);
    expect(daysInRange(days, "90d", NOW)).toHaveLength(4);
  });

  it("keeps a day it cannot parse rather than dropping data", () => {
    expect(daysInRange([day("n/a")], "7d", NOW)).toHaveLength(1);
  });
});

describe("Vietnam days", () => {
  const hours = [
    ["06:30", Date.parse("2026-10-09T23:30:00Z")],
    ["23:30", Date.parse("2026-10-10T16:30:00Z")],
  ] as const;

  it.each(hours)("shows exactly 7 Vietnam days at %s", (_, now) => {
    const october = Array.from({ length: 10 }, (_, i) =>
      day(`2026-10-${String(i + 1).padStart(2, "0")}`),
    );
    expect(daysInRange(october, "7d", now).map((d) => d.day)).toEqual([
      "2026-10-04",
      "2026-10-05",
      "2026-10-06",
      "2026-10-07",
      "2026-10-08",
      "2026-10-09",
      "2026-10-10",
    ]);
  });

  it.each(hours)(
    "starts the window at Vietnam midnight of the first day at %s",
    (_, now) => {
      const { from, to } = rangeWindow("7d", now);
      expect(from.toISOString()).toBe("2026-10-03T17:00:00.000Z");
      expect(to.getTime()).toBe(now);
    },
  );
});

describe("ratio", () => {
  it("is a percentage of impressions, safe at zero", () => {
    expect(ratio(50, 200)).toBe(25);
    expect(ratio(5, 0)).toBe(0);
    expect(ratio(300, 200)).toBe(100);
  });
});

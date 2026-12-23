import { describe, expect, it } from "vitest";

import { formatPeriodEnd } from "./periodEnd";

describe("formatPeriodEnd", () => {
  it.each([
    ["2026-12-12T18:30:00.000Z", "13/12/2026"],
    ["2026-12-12T16:59:59.000Z", "12/12/2026"],
    ["2026-12-31T17:00:00.000Z", "01/01/2027"],
  ])("shows %s as the Vietnam day", (iso, day) => {
    expect(formatPeriodEnd(iso)).toBe(day);
  });

  it("shows nothing for a missing period end", () => {
    expect(formatPeriodEnd("")).toBe("");
  });
});

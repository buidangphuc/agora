import { describe, expect, it } from "vitest";

import { formatMoney, formatParts, formatXu } from "./money";

describe("money and xu", () => {
  it("writes money and xu in one way", () => {
    expect(formatParts(75290, 7106)).toBe("75.290đ và 7.106 xu");
    expect(formatParts(75290, 0)).toBe("75.290đ");
    expect(formatParts(0, 7106)).toBe("7.106 xu");
    expect(formatParts(0, 0)).toBe("0đ");
    expect(formatParts("9007199254740993", 0n)).toBe("9.007.199.254.740.993đ");
    expect(formatMoney(9007199254740993n)).toBe("9.007.199.254.740.993đ");
    expect(formatXu("7106")).toBe("7.106 xu");
    expect(formatParts(75290, 7106, "en")).toBe("75,290đ and 7,106 xu");
  });
});

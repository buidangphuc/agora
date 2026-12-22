import { describe, expect, it } from "vitest";

import { shopLabel } from "./shops";

describe("shopLabel", () => {
  it("uses the trimmed display name when present", () => {
    expect(shopLabel("abc123xyz", "  Tiem Hoa Nho ")).toBe("Tiem Hoa Nho");
  });
  it("falls back to Shop #<first 6 chars>", () => {
    expect(shopLabel("abc123xyz")).toBe("Shop #abc123");
    expect(shopLabel("abc123xyz", "")).toBe("Shop #abc123");
    expect(shopLabel("abc123xyz", "   ")).toBe("Shop #abc123");
    expect(shopLabel("abc123xyz", null)).toBe("Shop #abc123");
  });
  it("uses a short id whole and handles an empty id", () => {
    expect(shopLabel("ab")).toBe("Shop #ab");
    expect(shopLabel("")).toBe("Shop");
  });
});

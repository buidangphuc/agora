import { describe, expect, it } from "vitest";

import { SELLER_NAV } from "../nav";

describe("SELLER_NAV marketing entry", () => {
  it("Navigate to marketing: lists Marketing pointing to /seller/marketing", () => {
    const items = SELLER_NAV.flatMap((group) => group.items);
    const item = items.find((i) => i.label === "Marketing");
    expect(item?.href).toBe("/seller/marketing");
  });
});

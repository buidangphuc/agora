import { describe, expect, it, vi } from "vitest";

import { SHOP_NAMES_TIMEOUT_MS, shopNames } from "./shops";

const answer = (ids: string[]) => ({
  shops: ids.map((id) => ({ shopId: id, name: `Shop ${id}` })),
});

describe("shop names", () => {
  it("asks once per hundred ids, each id once", async () => {
    const batchGetShops = vi.fn(async ({ shopIds }: { shopIds: string[] }) =>
      answer(shopIds),
    );
    const ids = Array.from({ length: 150 }, (_, i) => `s${i}`);
    const names = await shopNames({ batchGetShops }, [...ids, "s0", ""]);
    expect(batchGetShops.mock.calls.map(([r]) => r.shopIds.length)).toEqual([
      100, 50,
    ]);
    expect(names.s149).toBe("Shop s149");
  });

  it("gives up on a read that never answers", async () => {
    const batchGetShops = vi.fn(() => new Promise<never>(() => {}));
    expect(await shopNames({ batchGetShops }, ["s1"])).toEqual({});
    expect(batchGetShops).toHaveBeenCalledWith(
      { shopIds: ["s1"] },
      { timeoutMs: SHOP_NAMES_TIMEOUT_MS },
    );
  });

  it("answers no names when the read fails", async () => {
    const batchGetShops = vi.fn(async () => {
      throw new Error("down");
    });
    expect(await shopNames({ batchGetShops }, ["s1"])).toEqual({});
  });
});

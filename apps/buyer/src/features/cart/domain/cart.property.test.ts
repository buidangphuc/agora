import { describe, expect, it } from "vitest";

import type { ViewCartItem } from "@/lib/gateway/cart";
import { groupByShop } from "./groupByShop";
import { resolveSelection, selectionHref } from "./selection";

const CARTS = 300;

function random(seed: number) {
  let state = seed;
  return (bound: number) => {
    state = (Math.imul(state, 1664525) + 1013904223) >>> 0;
    return Math.floor((state / 2 ** 32) * bound);
  };
}

type Next = ReturnType<typeof random>;

const uuid = (next: Next) =>
  "00000000-0000-4000-8000-000000000000".replace(/0/g, () =>
    next(16).toString(16),
  );

function cartOf(next: Next): ViewCartItem[] {
  const sellers = 1 + next(5);
  return Array.from({ length: 1 + next(50) }, () => {
    const seller = next(sellers);
    const combo = next(3) === 0;
    return {
      id: uuid(next),
      listingId: uuid(next),
      variantId: "",
      quantity: 1 + next(99),
      unitPrice: 1 + next(50_000_000),
      title: "",
      variantName: "",
      imageUrl: "",
      sellerId: `seller-${seller}`,
      sellerDisplayName: "",
      bundleId: combo ? `bundle-${seller}-${next(3)}` : "",
      bundleDiscount: combo ? next(3) * 1000 : 0,
    };
  });
}

const ids = (items: readonly { id: string }[]) => items.map((i) => i.id);

describe("any cart", () => {
  const next = random(20261224);
  const carts = Array.from({ length: CARTS }, () => cartOf(next));

  it("the shop subtotals add up to the total of the lines", () => {
    for (const cart of carts) {
      const total = cart.reduce(
        (sum, i) => sum + BigInt(i.unitPrice) * BigInt(i.quantity),
        0n,
      );
      const subtotals = groupByShop(cart).map((g) => BigInt(g.subtotal));
      expect(subtotals.reduce((sum, s) => sum + s, 0n)).toBe(total);
    }
  });

  it("each line is once in the group of its shop, in cart order", () => {
    for (const cart of carts) {
      const groups = groupByShop(cart);
      const shops = groups.map((g) => g.sellerId);
      expect(shops).toEqual([...new Set(cart.map((i) => i.sellerId))]);
      for (const g of groups) {
        const own = cart.filter((i) => i.sellerId === g.sellerId);
        expect(ids(g.items)).toEqual(ids(own));
      }
    }
  });

  it("each discounted combo line is once in the combo of its bundle", () => {
    for (const cart of carts) {
      for (const g of groupByShop(cart)) {
        const discounted = g.items.filter((i) => i.bundleDiscount > 0);
        expect(ids(g.combos.flatMap((c) => c.items)).sort()).toEqual(
          ids(discounted).sort(),
        );
        expect(new Set(g.combos.map((c) => c.bundleId)).size).toBe(
          g.combos.length,
        );
        for (const c of g.combos) {
          expect(new Set(c.items.map((i) => i.bundleId))).toEqual(
            new Set([c.bundleId]),
          );
        }
      }
    }
  });

  it("the checkout link carries exactly the ticked lines, read back in cart order", () => {
    for (const cart of carts) {
      const lines = ids(cart);
      const ticked = lines.filter(() => next(2) === 0);
      const shuffled = [...ticked].sort();
      const link = new URL(selectionHref(shuffled), "https://shop.example.vn");
      expect(link.pathname).toBe("/checkout");
      const raw = link.searchParams.get("items") ?? undefined;
      expect(resolveSelection(lines, raw)).toEqual(ticked);
    }
  });
});

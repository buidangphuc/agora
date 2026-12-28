import { type ShopLookup, getShop } from "@/lib/gateway/shops";
import { requestCache } from "@/lib/requestCache";

async function findShop(value: string): Promise<ShopLookup> {
  for (const by of [{ shopId: value }, { ownerId: value }, { slug: value }]) {
    const found = await getShop(by);
    if (found.kind !== "none") return found;
  }
  return { kind: "none" };
}

export const resolveShop = requestCache(findShop);

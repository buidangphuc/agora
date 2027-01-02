const BATCH = 100;

interface ShopReader {
  batchGetShops: (request: {
    shopIds: string[];
  }) => Promise<{ shops: { shopId: string; name: string }[] }>;
}

export async function shopNames(
  shop: ShopReader,
  ids: readonly string[],
): Promise<Record<string, string>> {
  const wanted = [...new Set(ids.filter(Boolean))];
  const names: Record<string, string> = {};
  try {
    for (let from = 0; from < wanted.length; from += BATCH) {
      const answer = await shop.batchGetShops({
        shopIds: wanted.slice(from, from + BATCH),
      });
      for (const found of answer.shops) names[found.shopId] = found.name;
    }
  } catch {
    return {};
  }
  return names;
}

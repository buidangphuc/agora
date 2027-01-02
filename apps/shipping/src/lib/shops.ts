import { toApiError } from "@fe-platform/contract";

const BATCH = 100;

export const SHOP_NAMES_TIMEOUT_MS = 800;

interface ShopReader {
  batchGetShops: (
    request: { shopIds: string[] },
    options: { timeoutMs: number },
  ) => Promise<{ shops: { shopId: string; name: string }[] }>;
}

async function readNames(
  shop: ShopReader,
  wanted: string[],
): Promise<Record<string, string>> {
  const names: Record<string, string> = {};
  for (let from = 0; from < wanted.length; from += BATCH) {
    const answer = await shop.batchGetShops(
      { shopIds: wanted.slice(from, from + BATCH) },
      { timeoutMs: SHOP_NAMES_TIMEOUT_MS },
    );
    for (const found of answer.shops) names[found.shopId] = found.name;
  }
  return names;
}

export async function shopNames(
  shop: ShopReader,
  ids: readonly string[],
): Promise<Record<string, string>> {
  const wanted = [...new Set(ids.filter(Boolean))];
  let timer: ReturnType<typeof setTimeout> | undefined;
  const deadline = new Promise<never>((_, reject) => {
    timer = setTimeout(
      () => reject(new Error("deadline")),
      SHOP_NAMES_TIMEOUT_MS,
    );
  });
  try {
    return await Promise.race([readNames(shop, wanted), deadline]);
  } catch (error) {
    console.warn("shop names not read", toApiError(error).kind);
    return {};
  } finally {
    clearTimeout(timer);
  }
}

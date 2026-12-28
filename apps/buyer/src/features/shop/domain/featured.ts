import type { ViewListing } from "@/lib/gateway/listings";

export const MAX_FEATURED = 6;

export function resolveFeatured(
  ownerId: string,
  featuredIds: string[],
  shopListings: ViewListing[],
  fetched: (ViewListing | null)[],
): ViewListing[] {
  const pool = new Map<string, ViewListing>();
  for (const l of [...fetched, ...shopListings]) {
    if (l) pool.set(l.id, l);
  }
  const seen = new Set<string>();
  const out: ViewListing[] = [];
  for (const id of featuredIds) {
    if (out.length >= MAX_FEATURED) break;
    if (seen.has(id)) continue;
    seen.add(id);
    const l = pool.get(id);
    if (!l) continue;
    if (l.sellerId !== ownerId) continue;
    if (l.status && l.status !== "published") continue;
    out.push(l);
  }
  return out;
}

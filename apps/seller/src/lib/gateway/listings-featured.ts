import "server-only";

import { gateway } from "./listings-shared.js";

export async function listFeaturedListings(shopId: string): Promise<string[]> {
  const res = await gateway().listing.listFeaturedListings({ shopId });
  return res.listingIds;
}

export async function setFeaturedListings(
  shopId: string,
  listingIds: string[],
): Promise<string[]> {
  const res = await gateway().listing.setFeaturedListings({
    shopId,
    listingIds,
  });
  return res.listingIds;
}

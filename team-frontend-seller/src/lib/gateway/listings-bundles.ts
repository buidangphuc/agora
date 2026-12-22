import "server-only";

import {
  type ViewBundle,
  mapBundle,
} from "@fe-platform/contract/views/listings";
export type { ViewBundle } from "@fe-platform/contract/views/listings";

import { gateway, publicGateway } from "./listings-shared.js";

// ── Listing bundles ─────────────────────────────────────────────────────────
// A bundle groups several of a seller's listings for one bundle price.
// team-listing owns validation/pricing; this module forwards + maps.

export async function createBundle(
  title: string,
  listingIds: string[],
  bundlePrice: number,
): Promise<ViewBundle> {
  const res = await gateway().listing.createBundle({
    title: title.trim(),
    listingIds,
    bundlePrice: BigInt(Math.max(0, Math.round(bundlePrice))),
  });
  if (!res.bundle) throw new Error("create bundle failed");
  return mapBundle(res.bundle);
}

export async function listBundlesBySeller(
  sellerId: string,
): Promise<ViewBundle[]> {
  try {
    const res = await publicGateway().listing.listBundlesBySeller({ sellerId });
    return res.bundles.map(mapBundle);
  } catch {
    return [];
  }
}

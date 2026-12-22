import "server-only";

import { formatDate } from "@/domain/dateTime";
import type { Bundle } from "@/generated/platform/listing/v1/listing_pb.js";

import { gateway, publicGateway } from "./listings-shared.js";

// ── Listing bundles ─────────────────────────────────────────────────────────
// A bundle groups several of a seller's listings for one bundle price.
// team-listing owns validation/pricing; this module forwards + maps.

export interface ViewBundle {
  id: string;
  sellerId: string;
  title: string;
  listingIds: string[];
  bundlePrice: number;
  createdAt: string;
}

function mapBundle(b: Bundle): ViewBundle {
  let createdAt = "";
  if (b.createdAt) {
    createdAt = formatDate(Number(b.createdAt.seconds) * 1000);
  }
  return {
    id: b.id,
    sellerId: b.sellerId,
    title: b.title,
    listingIds: b.listingIds ?? [],
    bundlePrice: Number(b.bundlePrice),
    createdAt,
  };
}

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

export async function getBundle(id: string): Promise<ViewBundle | null> {
  try {
    const res = await publicGateway().listing.getBundle({ id });
    return res.bundle ? mapBundle(res.bundle) : null;
  } catch {
    return null;
  }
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

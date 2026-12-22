import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";

import { gateway, publicGateway } from "./listings-shared.js";

// ── Storefront (seller shop banner / tagline / featured items) ──────────────

export interface ViewStorefront {
  sellerId: string;
  slug: string;
  bannerUrl: string;
  tagline: string;
  featuredListingIds: string[];
  theme: string;
  /** Seller-chosen shop name; empty = unset (UI falls back via shopLabel). */
  displayName: string;
}

/**
 * The seller's storefront, or null when there is none. Any failure also yields
 * null unless `throwOnError` is set (then only NotFound yields null), for
 * callers that must not mistake an outage for "no storefront".
 */
export async function getStorefront(
  sellerId: string,
  opts: { throwOnError?: boolean } = {},
): Promise<ViewStorefront | null> {
  try {
    const res = await publicGateway().listing.getStorefront({ sellerId });
    const s = res.storefront;
    if (!s) return null;
    return {
      sellerId: s.sellerId || sellerId,
      slug: s.slug,
      bannerUrl: s.bannerUrl,
      tagline: s.tagline,
      featuredListingIds: s.featuredListingIds ?? [],
      theme: s.theme,
      displayName: s.displayName,
    };
  } catch (err) {
    if (
      opts.throwOnError &&
      !(err instanceof ConnectError && err.code === Code.NotFound)
    ) {
      throw err;
    }
    return null;
  }
}

export async function upsertStorefront(
  input: Partial<ViewStorefront> & { sellerId: string },
): Promise<ViewStorefront> {
  const res = await gateway().listing.upsertStorefront({
    storefront: {
      sellerId: input.sellerId,
      slug: input.slug ?? "",
      bannerUrl: input.bannerUrl ?? "",
      tagline: input.tagline ?? "",
      featuredListingIds: input.featuredListingIds ?? [],
      theme: input.theme ?? "",
      displayName: input.displayName ?? "",
    },
  });
  const s = res.storefront;
  if (!s) throw new Error("upsert storefront failed");
  return {
    sellerId: s.sellerId,
    slug: s.slug,
    bannerUrl: s.bannerUrl,
    tagline: s.tagline,
    featuredListingIds: s.featuredListingIds ?? [],
    theme: s.theme,
    displayName: s.displayName,
  };
}

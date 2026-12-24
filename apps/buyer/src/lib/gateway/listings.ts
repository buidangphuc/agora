/**
 * Server-side data functions the UI calls. They wrap the gateway RPCs and map
 * proto messages to plain view models (bigint → number, enum → label) so React
 * Server Components and route handlers stay free of proto types.
 */
import "server-only";

import {
  type ListingPage,
  type ViewBundle,
  type ViewCategory,
  type ViewListing,
  type ViewStorefront,
  mapBundle,
  mapListing,
} from "@fe-platform/contract/views/listings";
export type {
  ListingPage,
  ViewBundle,
  ViewCategory,
  ViewListing,
  ViewModeration,
  ViewStorefront,
  ViewVariant,
} from "@fe-platform/contract/views/listings";

import { Code, ConnectError } from "@connectrpc/connect";

import { type Listing } from "@fe-platform/contract/platform/listing/v1/listing_pb";

import { getImageUrl } from "../media.js";
import { makeClients } from "./client.js";
import { getToken } from "./session.js";

export { getImageUrl };

// Public reads: retry once without the bearer if the gateway rejects a stale
// session (it answers Unauthenticated to any invalid token, even on public RPCs).
function publicGateway() {
  return makeClients(getToken(), { anonymousFallback: true });
}

function toListing(l: Listing): ViewListing {
  return mapListing(l, getImageUrl);
}

/** Consumer browse: full listings, filtered by status, keyset-paginated. */
export async function listListings(
  opts: { status?: string; cursor?: string; pageSize?: number } = {},
): Promise<ListingPage> {
  const res = await publicGateway().listing.listListings({
    status: opts.status ?? "",
    page: { cursor: opts.cursor ?? "", pageSize: opts.pageSize ?? 12 },
  });
  return {
    items: res.listings.map(toListing),
    nextCursor: res.page?.nextCursor ?? "",
    total: Number(res.page?.total ?? 0n),
  };
}

/** Fetch one listing, or null if it no longer exists. */
export async function getListing(id: string): Promise<ViewListing | null> {
  try {
    const res = await publicGateway().listing.getListing({ id });
    return res.listing ? toListing(res.listing) : null;
  } catch (err) {
    if (err instanceof ConnectError && err.code === Code.NotFound) return null;
    throw err;
  }
}

const BATCH_LIMIT = 100;

/**
 * Fetch many listings by id, keyed by id. Listings that no longer exist or are
 * hidden from the caller are missing from the map; `description` is empty.
 */
export async function getListings(
  ids: Iterable<string>,
): Promise<Map<string, ViewListing>> {
  const unique = [...new Set(ids)].filter((id) => id !== "");
  const found = new Map<string, ViewListing>();
  if (unique.length === 0) return found;

  const client = publicGateway().listing;
  const chunks: string[][] = [];
  for (let i = 0; i < unique.length; i += BATCH_LIMIT) {
    chunks.push(unique.slice(i, i + BATCH_LIMIT));
  }
  const answers = await Promise.all(
    chunks.map((chunk) => client.batchGetListings({ ids: chunk })),
  );
  for (const l of answers.flatMap((a) => a.listings)) {
    found.set(l.id, toListing(l));
  }
  return found;
}

/** Type-ahead suggestions (listing titles). */
export async function suggest(query: string, limit = 8): Promise<string[]> {
  if (!query.trim()) return [];
  const res = await publicGateway().search.suggest({ query, limit });
  return res.suggestions;
}

/** Fetch categories tree or list. */
export async function listCategories(parentId = ""): Promise<ViewCategory[]> {
  try {
    const res = await publicGateway().listing.listCategories({ parentId });
    return res.categories.map((c) => ({
      id: c.id,
      name: c.name,
      slug: c.slug,
      parentId: c.parentId,
      displayOrder: c.displayOrder,
      iconUrl: c.iconUrl,
    }));
  } catch {
    return [];
  }
}

/** Fetch single category by id. */
export async function getCategory(id: string): Promise<ViewCategory | null> {
  try {
    const res = await publicGateway().listing.getCategory({ id });
    if (!res.category) return null;
    return {
      id: res.category.id,
      name: res.category.name,
      slug: res.category.slug,
      parentId: res.category.parentId,
      displayOrder: res.category.displayOrder,
      iconUrl: res.category.iconUrl,
    };
  } catch (err) {
    if (err instanceof ConnectError && err.code === Code.NotFound) return null;
    return null;
  }
}

// ── Storefront (seller shop banner / tagline / featured items) ──────────────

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

// ── Listing bundles ─────────────────────────────────────────────────────────
// A bundle groups several of a seller's listings for one bundle price.
// listing owns validation/pricing; this module forwards + maps.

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

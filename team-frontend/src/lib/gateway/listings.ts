/**
 * Server-side data functions the UI calls. They wrap the gateway RPCs and map
 * proto messages to plain view models (bigint → number, enum → label) so React
 * Server Components and route handlers stay free of proto types.
 */
import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";

import { formatDate } from "@/domain/dateTime";
import {
  type Bundle,
  type Listing,
  ListingStatus,
} from "@/generated/platform/listing/v1/listing_pb.js";

import { getImageUrl } from "../media.js";
import { makeClients } from "./client.js";
import { getToken } from "./session.js";

export { getImageUrl };

// Public reads: retry once without the bearer if the gateway rejects a stale
// session (it answers Unauthenticated to any invalid token, even on public RPCs).
function publicGateway() {
  return makeClients(getToken(), { anonymousFallback: true });
}

export interface ViewCategory {
  id: string;
  name: string;
  slug: string;
  parentId: string;
  displayOrder: number;
  iconUrl: string;
}

export interface ViewVariant {
  id: string;
  listingId: string;
  name: string;
  sku: string;
  price: number;
  stock: number;
  imageUrl: string;
}

/** Seller-safe moderation outcome; screen flags are deliberately absent. */
export interface ViewModeration {
  reasonCode: string;
  note: string;
  decidedAt: string;
}

export interface ViewListing {
  id: string;
  title: string;
  description: string;
  price: number;
  currency: string;
  status: string;
  sellerId: string;
  imageKeys: string[];
  imageUrl?: string;
  categoryId: string;
  stock: number;
  variants: ViewVariant[];
  moderation?: ViewModeration;
}

export interface ListingPage {
  items: ViewListing[];
  nextCursor: string;
  total: number;
}

function statusLabel(s: ListingStatus): string {
  switch (s) {
    case ListingStatus.DRAFT:
      return "draft";
    case ListingStatus.PUBLISHED:
      return "published";
    case ListingStatus.REJECTED:
      return "rejected";
    case ListingStatus.PENDING_REVIEW:
      return "pending_review";
    case ListingStatus.BANNED:
      return "banned";
    case ListingStatus.HELD:
      return "held";
    default:
      return "unspecified";
  }
}

function mapListing(l: Listing): ViewListing {
  const imageKeys = l.imageKeys ?? [];
  const variants: ViewVariant[] = (l.variants ?? []).map((v) => ({
    id: v.id,
    listingId: v.listingId,
    name: v.name,
    sku: v.sku,
    price: Number(v.price),
    stock: v.stock,
    imageUrl: v.imageUrl,
  }));
  return {
    id: l.id,
    title: l.title,
    description: l.description,
    price: Number(l.price),
    currency: l.currency,
    status: statusLabel(l.status),
    sellerId: l.sellerId,
    imageKeys,
    imageUrl: imageKeys.length > 0 ? getImageUrl(imageKeys[0]) : undefined,
    categoryId: l.categoryId,
    stock: l.stock,
    variants,
    moderation: l.moderation
      ? {
          reasonCode: l.moderation.reasonCode,
          note: l.moderation.note,
          decidedAt: l.moderation.decidedAt
            ? new Date(
                Number(l.moderation.decidedAt.seconds) * 1000,
              ).toISOString()
            : "",
        }
      : undefined,
  };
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
    items: res.listings.map(mapListing),
    nextCursor: res.page?.nextCursor ?? "",
    total: Number(res.page?.total ?? 0n),
  };
}

/** Fetch one listing, or null if it no longer exists. */
export async function getListing(id: string): Promise<ViewListing | null> {
  try {
    const res = await publicGateway().listing.getListing({ id });
    return res.listing ? mapListing(res.listing) : null;
  } catch (err) {
    if (err instanceof ConnectError && err.code === Code.NotFound) return null;
    throw err;
  }
}

import { SortBy } from "@/generated/platform/search/v1/search_pb.js";

export interface SearchResult {
  items: ViewListing[];
  total: number;
}

/**
 * Free-text + filter search. SearchService returns listing ids; we resolve each
 * to a full listing via the listing service so the UI can render cards.
 */
export async function searchListings(
  query: string,
  opts: {
    status?: string;
    categoryId?: string;
    minPrice?: number;
    maxPrice?: number;
    sortBy?: SortBy;
  } = {},
): Promise<SearchResult> {
  const filters: Record<string, string> = {};
  filters.status = opts.status ?? "published";
  if (opts.categoryId) filters.category_id = opts.categoryId;

  const res = await publicGateway().search.searchListings({
    query,
    filters,
    categoryId: opts.categoryId ?? "",
    minPrice: opts.minPrice ? BigInt(opts.minPrice) : 0n,
    maxPrice: opts.maxPrice ? BigInt(opts.maxPrice) : 0n,
    sortBy: opts.sortBy ?? SortBy.UNSPECIFIED,
  });
  const resolved = await Promise.all(
    res.hits.map((h) => getListing(h.listingId)),
  );
  return {
    items: resolved.filter(
      (l): l is ViewListing =>
        l !== null && (l.status === "published" || !l.status),
    ),
    total: Number(res.page?.total ?? 0n),
  };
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

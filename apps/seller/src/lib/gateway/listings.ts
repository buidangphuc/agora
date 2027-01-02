/**
 * Server-side data functions the UI calls. They wrap the gateway RPCs and map
 * proto messages to plain view models (bigint → number, enum → label) so React
 * Server Components and route handlers stay free of proto types.
 */
import "server-only";

import {
  type ListingPage,
  type ViewCategory,
  type ViewListing,
  type ViewVariantOption,
  mapListing,
} from "@fe-platform/contract/views/listings";
export type {
  ListingPage,
  ViewCategory,
  ViewListing,
  ViewModeration,
  ViewVariant,
  ViewVariantOption,
} from "@fe-platform/contract/views/listings";

import { Code, ConnectError } from "@connectrpc/connect";

import {
  type Listing,
  ListingStatus,
  VariantOptionGroup,
} from "@fe-platform/contract/platform/listing/v1/listing_pb";

import { getImageUrl } from "@/domain/media";
import { gateway, publicGateway } from "./listings-shared.js";

export { getImageUrl };

export {
  type ViewBundle,
  createBundle,
  listBundlesBySeller,
} from "./listings-bundles.js";
export {
  listFeaturedListings,
  setFeaturedListings,
} from "./listings-featured.js";

export interface CreateListingInput {
  title: string;
  description: string;
  price: number;
  currency: string;
  status: string; // "draft" | "published" | "rejected"
  imageKeys?: string[];
  categoryId?: string;
  brandCode?: string;
  brandOther?: string;
  originCountry?: string;
  weightGrams?: number;
  stock?: number;
  variants?: VariantInput[];
}

export interface VariantInput {
  id?: string;
  options: ViewVariantOption[];
  sku?: string;
  price?: number;
  stock?: number;
  imageUrl?: string;
}

export interface VariantStockDeltaInput {
  variantId: string;
  delta: number;
}

export interface UpdateListingInput extends CreateListingInput {
  stockDelta?: number;
  variantStockDeltas?: VariantStockDeltaInput[];
}

function toListing(l: Listing): ViewListing {
  return mapListing(l, getImageUrl);
}

function statusFromLabel(label: string): ListingStatus {
  switch (label) {
    case "published":
      return ListingStatus.PUBLISHED;
    case "rejected":
      return ListingStatus.REJECTED;
    default:
      return ListingStatus.DRAFT;
  }
}

const OPTION_GROUPS = {
  color: VariantOptionGroup.COLOR,
  size: VariantOptionGroup.SIZE,
};

function variantFields(v: VariantInput) {
  return {
    id: v.id ?? "",
    options: v.options.map((o) => ({
      group: OPTION_GROUPS[o.group],
      choice: o.value
        ? { case: "value" as const, value: o.value }
        : { case: "customText" as const, value: o.customText.trim() },
    })),
    sku: v.sku ?? "",
    price: BigInt(Math.trunc(v.price ?? 0)),
    imageUrl: v.imageUrl ?? "",
  };
}

function attributeFields(input: CreateListingInput) {
  return {
    brandCode: input.brandCode ?? "",
    brandOther: input.brandOther ?? "",
    originCountry: input.originCountry ?? "",
    weightGrams: input.weightGrams ?? 0,
  };
}

/** Seller center: the caller's OWN listings. */
export async function listMyListings(
  opts: {
    cursor?: string;
    pageSize?: number;
    statuses?: ListingStatus[];
    query?: string;
  } = {},
): Promise<ListingPage> {
  const res = await gateway().listing.listMyListings({
    page: { cursor: opts.cursor ?? "", pageSize: opts.pageSize ?? 20 },
    statuses: opts.statuses ?? [],
    query: opts.query ?? "",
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

export async function listBrands(): Promise<{ code: string; name: string }[]> {
  try {
    const res = await publicGateway().listing.listBrands({});
    return res.brands.map((b) => ({ code: b.code, name: b.name }));
  } catch {
    return [];
  }
}

/** Seller posts a listing; the service persists it and emits an event. */
export async function createListing(
  input: CreateListingInput,
): Promise<ViewListing> {
  const res = await gateway().listing.createListing({
    listing: {
      title: input.title,
      description: input.description,
      price: BigInt(Math.trunc(input.price)),
      currency: input.currency,
      status: statusFromLabel(input.status),
      imageKeys: input.imageKeys ?? [],
      categoryId: input.categoryId ?? "",
      ...attributeFields(input),
      stock: input.stock ?? 0,
      variants: (input.variants ?? []).map((v) => ({
        ...variantFields(v),
        stock: v.stock ?? 0,
      })),
    },
  });
  if (!res.listing) throw new Error("create returned no listing");
  return toListing(res.listing);
}

/** Seller updates one of their own listings (server enforces ownership). */
export async function updateListing(
  id: string,
  input: UpdateListingInput,
): Promise<ViewListing> {
  const res = await gateway().listing.updateListing({
    stockDelta: input.stockDelta ?? 0,
    variantStockDeltas: (input.variantStockDeltas ?? [])
      .filter((d) => d.delta !== 0)
      .map((d) => ({ variantId: d.variantId, delta: d.delta })),
    listing: {
      id,
      title: input.title,
      description: input.description,
      price: BigInt(Math.trunc(input.price)),
      currency: input.currency,
      status: statusFromLabel(input.status),
      imageKeys: input.imageKeys ?? [],
      categoryId: input.categoryId ?? "",
      ...attributeFields(input),
      stock: 0,
      variants: (input.variants ?? []).map((v) => ({
        ...variantFields(v),
        listingId: id,
        stock: v.id ? 0 : (v.stock ?? 0),
      })),
    },
  });
  if (!res.listing) throw new Error("update returned no listing");
  return toListing(res.listing);
}

/** Seller removes one of their own listings (server enforces ownership). */
export async function deleteListing(id: string): Promise<void> {
  await gateway().listing.deleteListing({ id });
}

/** Request a presigned URL to upload a product image. */
export async function getImageUploadUrl(
  contentType: string,
  sizeBytes: number,
  filename?: string,
): Promise<{ uploadUrl: string; imageKey: string; publicUrl: string }> {
  const res = await gateway().listing.getImageUploadUrl({
    contentType,
    sizeBytes: BigInt(sizeBytes),
    filename: filename ?? "",
  });
  return {
    uploadUrl: res.uploadUrl,
    imageKey: res.imageKey,
    publicUrl: res.publicUrl,
  };
}

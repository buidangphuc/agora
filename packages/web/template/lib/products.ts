import "server-only";

import { toApiError } from "@fe-platform/contract";
import {
  type Listing,
  ListingStatus,
} from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { imageUrl } from "@fe-platform/contract/views/image-url";
import { mapListing } from "@fe-platform/contract/views/listings";
import { notFound } from "next/navigation";
import { createGatewayClients } from "./clients";

import { formatPrice } from "../domain/money";
import { getToken } from "./session";

const MEDIA_BASE_URL =
  process.env.NEXT_PUBLIC_MEDIA_BASE_URL ||
  "http://localhost:9000/listing-images";

const imageUrlOf = (key: string) => imageUrl(MEDIA_BASE_URL, key);

export type Clients = ReturnType<typeof createGatewayClients>;

export type VariantView = {
  id: string;
  name: string;
  price: string;
  stock: number;
};

export type ProductView = {
  id: string;
  title: string;
  description: string;
  price: string;
  published: boolean;
  stock: number;
  imageUrl?: string;
  variants: VariantView[];
};

export function toProductView(l: Listing): ProductView {
  return {
    id: l.id,
    title: l.title,
    description: l.description,
    price: formatPrice(l.price, l.currency),
    published: l.status === ListingStatus.PUBLISHED,
    stock: l.stock ?? 0,
    imageUrl: mapListing(l, imageUrlOf).imageUrl,
    variants: (l.variants ?? []).map((v) => ({
      id: v.id,
      name: v.name,
      price: formatPrice(v.price || l.price, l.currency),
      stock: v.stock,
    })),
  };
}

export async function gatewayClients(): Promise<Clients> {
  return createGatewayClients({
    token: await getToken(),
    anonymousFallback: true,
  });
}

const SEARCH_HITS = 20;

export type ProductPage = { items: ProductView[]; nextCursor: string };

export async function loadProductPage(
  clients: Clients,
  opts: { query?: string; cursor?: string } = {},
): Promise<ProductPage> {
  const q = opts.query?.trim();
  const page = opts.cursor ? { cursor: opts.cursor, pageSize: 0 } : undefined;
  try {
    if (!q) {
      const res = await clients.listing.listListings({
        status: "published",
        page,
      });
      return {
        items: res.listings.map(toProductView),
        nextCursor: res.page?.nextCursor ?? "",
      };
    }
    const found = await clients.search.searchListings({ query: q, page });
    const ids = found.hits.slice(0, SEARCH_HITS).map((h) => h.listingId);
    const listings =
      ids.length > 0
        ? (await clients.listing.batchGetListings({ ids })).listings
        : [];
    return {
      items: listings.map(toProductView),
      nextCursor: found.page?.nextCursor ?? "",
    };
  } catch (err) {
    throw toApiError(err);
  }
}

export async function loadProducts(
  clients: Clients,
  query?: string,
): Promise<ProductView[]> {
  return (await loadProductPage(clients, { query })).items;
}

export async function loadProduct(
  clients: Clients,
  id: string,
): Promise<ProductView> {
  let listing: Listing | undefined;
  try {
    listing = (await clients.listing.getListing({ id })).listing;
  } catch (err) {
    const e = toApiError(err);
    if (e.kind === "not_found") notFound();
    throw e;
  }
  if (!listing) notFound();
  return toProductView(listing);
}

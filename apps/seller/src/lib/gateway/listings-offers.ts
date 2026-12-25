import "server-only";

import {
  type OfferResult,
  OfferUpdateStatus,
} from "@fe-platform/contract/platform/listing/v1/listing_pb";

import { gateway } from "./listings-shared.js";

export interface OfferChange {
  listingId: string;
  /** Empty for the product itself. */
  variantId: string;
  price?: { price: number; expected: number };
  stock?: { delta: number; expected: number };
}

export type OfferStatusName =
  | "ok"
  | "conflict"
  | "stock_below_zero"
  | "locked"
  | "not_found"
  | "invalid"
  | "not_applied";

export interface OfferResultView {
  listingId: string;
  variantId: string;
  status: OfferStatusName;
  price: number;
  stock: number;
}

const STATUS_NAMES: Record<OfferUpdateStatus, OfferStatusName> = {
  [OfferUpdateStatus.UNSPECIFIED]: "invalid",
  [OfferUpdateStatus.OK]: "ok",
  [OfferUpdateStatus.CONFLICT]: "conflict",
  [OfferUpdateStatus.STOCK_BELOW_ZERO]: "stock_below_zero",
  [OfferUpdateStatus.LOCKED]: "locked",
  [OfferUpdateStatus.NOT_FOUND]: "not_found",
  [OfferUpdateStatus.INVALID]: "invalid",
  [OfferUpdateStatus.NOT_APPLIED]: "not_applied",
};

function toView(r: OfferResult): OfferResultView {
  return {
    listingId: r.listingId,
    variantId: r.variantId,
    status: STATUS_NAMES[r.status] ?? "invalid",
    price: Number(r.price),
    stock: r.stock,
  };
}

/** One save of the quick edit; the same key and changes can be sent again. */
export async function batchUpdateOffers(
  idempotencyKey: string,
  changes: OfferChange[],
): Promise<OfferResultView[]> {
  const res = await gateway().listing.batchUpdateOffers({
    idempotencyKey,
    updates: changes.map((c) => ({
      listingId: c.listingId,
      variantId: c.variantId,
      price: c.price && {
        price: BigInt(c.price.price),
        expectedPrice: BigInt(c.price.expected),
      },
      stock: c.stock && {
        delta: c.stock.delta,
        expectedStock: c.stock.expected,
      },
    })),
  });
  return res.results.map(toView);
}

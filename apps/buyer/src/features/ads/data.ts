import "server-only";

import { type ViewListing, getListings } from "@/lib/gateway/listings";
import { listSponsoredSlotSet } from "@/lib/gateway/promotion";

import { MAX_SPONSORED_SLOTS, SPONSORED_TIMEOUT_MS } from "./domain/constants";

export interface SponsoredItem {
  listing: ViewListing;
  impressionToken: string;
}

async function load(
  placement: string,
  categoryId: string,
): Promise<SponsoredItem[]> {
  const slots = await listSponsoredSlotSet({
    placement,
    categoryId,
    limit: MAX_SPONSORED_SLOTS,
  });
  const listings = await getListings(slots.map((s) => s.listingId));
  return slots
    .flatMap((s) => {
      const listing = listings.get(s.listingId);
      return listing?.status === "published"
        ? [{ listing, impressionToken: s.impressionToken }]
        : [];
    })
    .slice(0, MAX_SPONSORED_SLOTS);
}

export async function loadSponsored(
  placement: string,
  categoryId: string,
): Promise<SponsoredItem[]> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const timeout = new Promise<SponsoredItem[]>((resolve) => {
    timer = setTimeout(() => resolve([]), SPONSORED_TIMEOUT_MS);
  });
  try {
    return await Promise.race([load(placement, categoryId), timeout]);
  } catch {
    return [];
  } finally {
    clearTimeout(timer);
  }
}

import { ListingGrid } from "@/features/listing/ListingGrid";
import { getRecentlyViewed } from "@/lib/gateway/engagement";
import { getListings } from "@/lib/gateway/listings";
import { SectionHeading } from "./SectionHeading";

/**
 * "Vừa xem" — recently-viewed listings for the signed-in user, sourced from
 * engagement (GetRecentlyViewed) via the gateway (Rule 1). The RPC returns
 * listing ids only (engagement never owns listing content, Rule 3), so the ids
 * are hydrated into cards with one call of the listing client — the same path
 * search/recommendations use.
 *
 * Renders nothing when there is no history (anonymous user or service
 * unavailable) or the listings cannot be read: the block degrades locally and
 * the rest of the home page still renders.
 */
export async function RecentlyViewedRow({ limit = 12 }: { limit?: number }) {
  const ids = await getRecentlyViewed(limit).catch(() => []);
  if (ids.length === 0) return null;

  const found = await getListings(ids).catch(() => null);
  if (!found) return null;
  const items = ids.flatMap((id) => found.get(id) ?? []);
  if (items.length === 0) return null;

  return (
    <section aria-labelledby="recently-viewed-title" className="space-y-5">
      <SectionHeading
        id="recently-viewed-title"
        title="Vừa xem"
        description="Sản phẩm bạn đã xem gần đây"
      />
      <ListingGrid listings={items} placementId="recently_viewed" />
    </section>
  );
}

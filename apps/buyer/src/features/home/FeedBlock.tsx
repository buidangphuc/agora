import { SponsoredSlots } from "@/features/ads/SponsoredSlots";
import { loadSponsored } from "@/features/ads/data";
import { dedupe } from "@/features/ads/domain/dedupe";
import { ListingGrid } from "@/features/listing/ListingGrid";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Link } from "@fe-platform/ui/adapters/Link";
import { SectionHeading } from "./SectionHeading";
import { loadFeed } from "./data";

/** "Sản phẩm mới": the published-listings feed with its own failure state. */
export async function FeedBlock() {
  const [{ items, failed }, sponsored] = await Promise.all([
    loadFeed(),
    loadSponsored("home", ""),
  ]);

  return (
    <section aria-labelledby="home-feed-title" className="space-y-5">
      <SectionHeading
        id="home-feed-title"
        title="Sản phẩm mới"
        description="Sản phẩm mới đăng bán từ các shop."
      />

      {failed ? (
        <Alert
          type="error"
          title="Không tải được danh sách sản phẩm"
          description="Vui lòng thử lại sau ít phút."
          action={
            <Link href="/" variant="secondary" size="sm">
              Thử lại
            </Link>
          }
        />
      ) : (
        <>
          <SponsoredSlots items={sponsored} />
          <ListingGrid
            listings={dedupe(items, sponsored)}
            placementId="home_latest"
            empty="Hiện chưa có sản phẩm nào được đăng bán."
          />
          {items.length > 0 && (
            <div className="flex justify-center pt-2">
              <Link
                href="/search"
                variant="secondary"
                size="md"
                fullWidth="mobile"
              >
                Xem thêm sản phẩm
              </Link>
            </div>
          )}
        </>
      )}
    </section>
  );
}

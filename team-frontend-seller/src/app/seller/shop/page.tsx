import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Link } from "@fe-platform/ui/adapters/Link";

import { SellerPageHeader } from "@/features/seller/SellerPageHeader";
import { ShopProfileForm } from "@/features/seller/ShopProfileForm";
import { buyerAppUrl } from "@/lib/apps";
import { getListing, getStorefront } from "@/lib/gateway/listings";
import { getPrincipal, hasScope } from "@/lib/gateway/session";

export const dynamic = "force-dynamic";

export const metadata = { title: "Hồ sơ gian hàng" };

/** Form > Basic Form: the shop name, banner, tagline, featured listings and theme (UpsertStorefront). */
export default async function SellerShopPage() {
  const me = getPrincipal();
  if (!me) redirectGuestToLogin("/seller/shop");
  if (!hasScope("listing.write")) return null;

  const storefront = await getStorefront(me.id);

  const featuredIds = storefront?.featuredListingIds ?? [];
  const listings = await Promise.all(
    featuredIds.map((id) => getListing(id).catch(() => null)),
  );
  const titles: Record<string, string> = {};
  featuredIds.forEach((id, i) => {
    const l = listings[i];
    if (l) titles[id] = l.title;
  });

  return (
    <>
      <SellerPageHeader
        title="Hồ sơ gian hàng"
        description="Tên gian hàng người mua nhìn thấy trên trang shop và trang sản phẩm."
        action={
          <span className="text-sm font-medium">
            <Link href={buyerAppUrl(`/shop/${me.id}`)}>
              Xem gian hàng công khai
            </Link>
          </span>
        }
      />
      <ShopProfileForm
        initial={{
          displayName: storefront?.displayName ?? "",
          bannerUrl: storefront?.bannerUrl ?? "",
          tagline: storefront?.tagline ?? "",
          featuredListingIds: featuredIds,
          theme: storefront?.theme || "default",
        }}
        titles={titles}
      />
    </>
  );
}

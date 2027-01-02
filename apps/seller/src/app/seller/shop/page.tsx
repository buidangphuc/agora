import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Link } from "@fe-platform/ui/adapters/Link";

import { LinkButton } from "@/features/seller/LinkButton";
import { OpenShopForm } from "@/features/seller/OpenShopForm";
import { ShopProfileForm } from "@/features/seller/ShopProfileForm";
import { ShopStatusCard } from "@/features/seller/ShopStatusCard";
import { buyerAppUrl } from "@/lib/apps";
import { getListings, listFeaturedListings } from "@/lib/gateway/listings";
import { getEntitlements } from "@/lib/gateway/promotion-subscription";
import { getPrincipal, hasScope } from "@/lib/gateway/session";
import { getOwnShop } from "@/lib/gateway/shop-owner";
import { shopHref } from "@/lib/gateway/shops";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

export const dynamic = "force-dynamic";

export const metadata = { title: "Hồ sơ gian hàng" };

export default async function SellerShopPage(props: {
  searchParams?: Promise<{ open?: string }>;
}) {
  const me = getPrincipal();
  if (!me) redirectGuestToLogin("/seller/shop");
  if (!hasScope("listing.write")) return null;

  const openFailed = (await props.searchParams)?.open === "failed";
  const lookup = await getOwnShop(me.id);
  const shop = lookup.kind === "found" ? lookup.shop : null;
  const featured = shop
    ? await listFeaturedListings(shop.shopId).catch(() => null)
    : null;
  const listings = featured
    ? await getListings(featured).catch(() => null)
    : null;
  const plan = shop
    ? (await getEntitlements(me.id)).featuredListings
    : undefined;
  const featuredLimit = plan && !plan.unlimited ? plan.count : null;
  const titles: Record<string, string> = {};
  for (const [id, l] of listings ?? []) titles[id] = l.title;

  return (
    <>
      <PageHeader
        app="work"
        title="Hồ sơ gian hàng"
        description="Tên gian hàng người mua nhìn thấy trên trang shop và trang sản phẩm."
        actions={
          shop && (
            <span className="text-sm font-medium">
              <Link href={buyerAppUrl(shopHref(me.id, shop.shopId))}>
                Xem gian hàng công khai
              </Link>
            </span>
          )
        }
      />
      {lookup.kind === "none" && (
        <>
          {openFailed && (
            <Alert
              type="error"
              description="Bạn đã là Người Bán nhưng chưa mở được gian hàng. Vui lòng thử lại."
            />
          )}
          <OpenShopForm />
        </>
      )}
      {(lookup.kind === "unavailable" || (shop && !featured)) && (
        <Alert
          type="error"
          description="Không tải được hồ sơ gian hàng hiện tại. Vui lòng thử lại."
          action={
            <LinkButton href="/seller/shop" size="sm">
              Thử lại
            </LinkButton>
          }
        />
      )}
      {shop && (
        <ShopStatusCard
          key={shop.status}
          shopId={shop.shopId}
          status={shop.status}
          suspendReason={shop.suspendReason}
        />
      )}
      {shop && featured && (
        <ShopProfileForm
          key={shop.status}
          initial={{
            shopId: shop.shopId,
            version: shop.version,
            name: shop.name,
            province: shop.province,
            wardCode: shop.wardCode,
            tagline: shop.tagline,
            bannerUrl: shop.bannerUrl,
            theme: shop.theme,
            featured,
          }}
          titles={titles}
          featuredLimit={featuredLimit}
        />
      )}
    </>
  );
}

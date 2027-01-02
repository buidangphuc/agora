import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { ListingForm } from "@/features/listing/ListingForm";
import { originOptions } from "@/features/listing/domain/countries";
import { LinkButton } from "@/features/seller/LinkButton";
import { OpenShopForm } from "@/features/seller/OpenShopForm";
import { PRODUCTS_HREF } from "@/features/seller/nav";
import { listBrands, listCategories } from "@/lib/gateway/listings";
import { getPrincipal, hasScope } from "@/lib/gateway/session";
import { getOwnShop } from "@/lib/gateway/shop-owner";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

export const dynamic = "force-dynamic";

export const metadata = { title: "Đăng sản phẩm mới" };

export default async function SellerNewPage() {
  const me = getPrincipal();
  if (!me) redirectGuestToLogin("/seller/new");
  if (!hasScope("listing.write")) return null;
  const [categories, brands, shop] = await Promise.all([
    listCategories(),
    listBrands(),
    getOwnShop(me.id),
  ]);

  return (
    <>
      <PageHeader
        app="work"
        title="Đăng sản phẩm mới"
        description="Điền đầy đủ thông tin để sản phẩm tiếp cận người mua."
        back={{ href: PRODUCTS_HREF, label: "Tất cả sản phẩm" }}
      />
      {shop.kind === "none" ? (
        <>
          <Alert
            type="info"
            description="Bạn cần mở gian hàng trước khi đăng sản phẩm."
          />
          <OpenShopForm />
        </>
      ) : (
        <ListingForm
          categories={categories}
          brands={brands}
          countries={originOptions()}
          submitLabel="Đăng bán ngay"
        />
      )}
    </>
  );
}

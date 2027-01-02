import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { BundleManager } from "@/features/seller/BundleManager";
import { OpenShopForm } from "@/features/seller/OpenShopForm";
import { listBundlesBySeller } from "@/lib/gateway/listings";
import { getPrincipal, hasScope } from "@/lib/gateway/session";
import { getOwnShop } from "@/lib/gateway/shop-owner";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

export const dynamic = "force-dynamic";

export const metadata = { title: "Combo sản phẩm" };

export default async function SellerBundlesPage() {
  const principal = getPrincipal();
  if (!principal) redirectGuestToLogin("/seller/bundles");
  if (!hasScope("listing.write")) return null;

  const [bundles, shop] = await Promise.all([
    listBundlesBySeller(principal.id),
    getOwnShop(principal.id),
  ]);

  return (
    <>
      <PageHeader
        app="work"
        title="Combo sản phẩm"
        description="Gộp nhiều sản phẩm thành một combo với giá ưu đãi."
      />
      {shop.kind === "none" ? (
        <>
          <Alert
            type="info"
            description="Bạn cần mở gian hàng trước khi tạo combo."
          />
          <OpenShopForm />
        </>
      ) : (
        <BundleManager bundles={bundles} />
      )}
    </>
  );
}

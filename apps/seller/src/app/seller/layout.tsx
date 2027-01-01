import type { ReactNode } from "react";

import { BuyerStorefrontLink } from "@/features/handoff/BuyerStorefrontLink";
import { SellerAccessDenied } from "@/features/seller/SellerAccessDenied";
import { SellerNavDrawer } from "@/features/seller/SellerNavDrawer";
import { SellerOnboarding } from "@/features/seller/SellerOnboarding";
import { SellerSidebar } from "@/features/seller/SellerSidebar";
import { getAccountName } from "@/lib/gateway/account";
import { getUnreadCount } from "@/lib/gateway/notification";
import { getPrincipal, hasSellerAccess } from "@/lib/gateway/session";
import { batchGetShops, shopLabel } from "@/lib/gateway/shops";
import { redirectGuestToLoginFromHeader } from "@fe-platform/session/guest-guard";

export default async function SellerLayout({
  children,
}: { children: ReactNode }) {
  const principal = getPrincipal();
  if (!principal) {
    return redirectGuestToLoginFromHeader();
  }

  if (!hasSellerAccess(principal)) {
    if (principal.status === "restricted") {
      return <SellerAccessDenied restricted />;
    }
    const name = await getAccountName();
    return <SellerOnboarding suggestedName={name ? `Shop ${name}` : ""} />;
  }

  const [shops, unread] = await Promise.all([
    batchGetShops([principal.id]),
    getUnreadCount(),
  ]);
  const shop = {
    sellerId: principal.id,
    shopId: shops.get(principal.id)?.shopId,
    name: shopLabel(principal.id, shops.get(principal.id)?.name),
  };

  return (
    <div className="min-h-screen bg-surface-page md:flex">
      <SellerSidebar shop={shop} unread={unread} />
      <div className="min-w-0 flex-1">
        <SellerNavDrawer shop={shop} unread={unread} />
        <main className="mx-auto w-full max-w-6xl space-y-8 px-4 py-6 md:px-6 md:py-8 lg:px-10 lg:py-10">
          <BuyerStorefrontLink className="text-sm font-medium text-text-secondary transition hover:text-text-primary">
            Về trang mua sắm
          </BuyerStorefrontLink>
          {children}
        </main>
      </div>
    </div>
  );
}

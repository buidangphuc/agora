"use client";

import { usePathname } from "next/navigation";

import { WorkNav } from "@fe-platform/ui/adapters/WorkNav";
import { SellerLogoutButton } from "./SellerLogoutButton";
import { type SellerShopInfo, ShopCard } from "./ShopCard";
import { NOTIFICATIONS_HREF, PRODUCTS_HREF, SELLER_NAV } from "./nav";

const PRODUCT_PAGE = /^\/seller\/[^/]+\/(edit|reviews)$/;

export function SellerNav({
  shop,
  unread,
  defaultFolded,
}: {
  shop: SellerShopInfo;
  unread?: number | null;
  defaultFolded?: boolean;
}) {
  const pathname = usePathname() ?? "";
  const groups = SELLER_NAV.map((group) => ({
    ...group,
    items: group.items.map((item) =>
      item.href === NOTIFICATIONS_HREF
        ? { ...item, count: unread ?? 0, countLabel: "chưa đọc" }
        : item,
    ),
  }));
  return (
    <WorkNav
      label="Kênh người bán"
      title="Kênh người bán"
      groups={groups}
      defaultFolded={defaultFolded}
      pathname={PRODUCT_PAGE.test(pathname) ? PRODUCTS_HREF : pathname}
      footer={
        <div className="space-y-2">
          <ShopCard shop={shop} />
          <SellerLogoutButton />
        </div>
      }
      foldedFooter={
        <div className="space-y-2">
          <ShopCard shop={shop} compact />
          <SellerLogoutButton compact />
        </div>
      }
    />
  );
}

import { trailOf } from "@/domain/cursorTrail";
import type { Metadata } from "next";

import { loadAdminUnits } from "@fe-platform/contract/admin-units";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import {
  OrderForbidden,
  OrderUnavailable,
} from "@/features/orders/OrderRefusal";
import { ShopsView } from "@/features/shops/ShopsView";
import {
  SHOPS_PATH,
  parseShopFilters,
} from "@/features/shops/domain/shopParams";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { listShops } from "@/lib/gateway/shops";

export const metadata: Metadata = {
  title: "Cửa hàng",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function ShopsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("shop.view");
  if (!principal || !getToken()) {
    redirectGuestToLogin(SHOPS_PATH, sp);
    return null;
  }
  if (!allowed) return <OrderForbidden />;

  const filters = parseShopFilters(sp);
  const [result, units] = await Promise.all([
    listShops(filters),
    loadAdminUnits().catch(() => []),
  ]);
  if (result.status === "unauthenticated") {
    redirectGuestToLogin(SHOPS_PATH, sp);
    return null;
  }
  if (result.status === "forbidden") return <OrderForbidden />;
  if (result.status !== "ok") {
    return (
      <OrderUnavailable
        title="Cửa hàng"
        description="Không tải được danh sách cửa hàng. Vui lòng thử lại sau."
      />
    );
  }
  return (
    <ShopsView
      rows={result.rows}
      provinces={Object.fromEntries(units.map((p) => [Number(p.code), p.name]))}
      nextCursor={result.nextCursor}
      filters={filters}
      trail={trailOf(sp)}
      canSuspend={principal.scopes.includes("shop.suspend")}
    />
  );
}

import type { Metadata } from "next";

import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { trailOf } from "@/domain/cursorTrail";
import { OrderListView } from "@/features/orders/OrderListView";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { parseOrderFilters } from "@/features/orders/domain/orderFilters";
import { listStaffOrders } from "@/lib/gateway/orders";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";

export const metadata: Metadata = {
  title: "Đơn hàng",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function OrdersPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("order.view");
  if (!principal || !getToken()) {
    redirectGuestToLogin("/admin/orders", sp);
    return null;
  }
  if (!allowed) return <OrderForbidden />;

  const { filters, params, cursor, error } = parseOrderFilters(sp);
  const result = error ? null : await listStaffOrders(filters, cursor);
  if (result?.status === "unauthenticated") {
    redirectGuestToLogin("/admin/orders", sp);
    return null;
  }
  if (result?.status === "forbidden") return <OrderForbidden />;
  const ok = result && "rows" in result ? result : null;
  return (
    <OrderListView
      rows={ok?.rows ?? []}
      nextCursor={ok?.nextCursor ?? ""}
      cursor={cursor}
      trail={trailOf(sp)}
      params={params}
      error={error ?? (ok ? undefined : "unavailable")}
    />
  );
}

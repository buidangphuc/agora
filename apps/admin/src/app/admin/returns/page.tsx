import type { Metadata } from "next";

import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { trailOf } from "@/domain/cursorTrail";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { ReturnQueueView } from "@/features/orders/ReturnQueueView";
import { parseReturnFilters } from "@/features/orders/domain/orderFilters";
import { listStaffReturns } from "@/lib/gateway/orders";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";

export const metadata: Metadata = {
  title: "Yêu cầu trả hàng",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function ReturnsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("return.view");
  if (!principal || !getToken()) {
    redirectGuestToLogin("/admin/returns", sp);
    return null;
  }
  if (!allowed) return <OrderForbidden />;

  const filters = parseReturnFilters(sp);
  const result = await listStaffReturns(filters.filters, filters.cursor);
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/returns", sp);
    return null;
  }
  if (result.status === "forbidden") return <OrderForbidden />;
  const ok = "rows" in result ? result : null;
  return (
    <ReturnQueueView
      rows={ok?.rows ?? []}
      nextCursor={ok?.nextCursor ?? ""}
      filters={filters}
      trail={trailOf(sp)}
      canDecide={principal.scopes.includes("return.decide")}
      canRetry={principal.scopes.includes("refund.decide")}
      canCloseHold={principal.scopes.includes("dispute.decide")}
      linkOrder={principal.scopes.includes("order.view")}
      error={ok ? undefined : "unavailable"}
    />
  );
}

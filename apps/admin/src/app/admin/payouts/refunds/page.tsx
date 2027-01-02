import type { Metadata } from "next";

import { trailOf } from "@/domain/cursorTrail";
import { RefundsView } from "@/features/admin/RefundsView";
import { parseRefundParams } from "@/features/admin/domain/refundParams";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { requirePermission } from "@/lib/gateway/permission";
import { listProviderRefunds } from "@/lib/gateway/providerRefunds";
import { getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export const metadata: Metadata = {
  title: "Hoàn tiền",
  description: "Tiền trả lại người mua qua đơn vị thanh toán.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function RefundsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("refund.view");
  if (!principal || !getToken()) {
    redirectGuestToLogin("/admin/payouts/refunds", sp);
    return null;
  }
  if (!allowed) return <OrderForbidden />;

  const can = {
    canDecide: principal.scopes.includes("refund.decide"),
    canPayouts: principal.scopes.includes("payout.view"),
  };
  const { filter, cursor, order } = parseRefundParams(sp);
  const result = order
    ? await listProviderRefunds("all", cursor, order)
    : await listProviderRefunds(filter, cursor);
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/payouts/refunds", sp);
    return null;
  }
  if (result.status === "forbidden") return <OrderForbidden />;
  if (result.status !== "ok") {
    return (
      <RefundsView
        rows={[]}
        nextCursor=""
        filter={filter}
        order={order}
        {...can}
        error="Không tải được danh sách hoàn tiền. Vui lòng thử lại sau."
      />
    );
  }
  return (
    <RefundsView
      rows={result.rows}
      nextCursor={result.nextCursor}
      cursor={cursor}
      trail={trailOf(sp)}
      filter={filter}
      order={order}
      {...can}
    />
  );
}

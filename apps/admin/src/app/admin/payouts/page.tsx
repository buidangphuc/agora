import { trailOf } from "@/domain/cursorTrail";
import type { Metadata } from "next";

import { PayoutsView } from "@/features/admin/PayoutsView";
import {
  parsePayoutParams,
  payoutView,
} from "@/features/admin/domain/payoutParams";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { listPayouts } from "@/lib/gateway/payouts";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export const metadata: Metadata = {
  title: "Yêu cầu rút tiền",
  description:
    "Duyệt, ghi nhận chuyển tiền hoặc từ chối yêu cầu rút tiền của người bán.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function PayoutsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("payout.view");
  if (!principal || !getToken()) {
    redirectGuestToLogin("/admin/payouts", sp);
    return null;
  }
  if (!allowed) return <OrderForbidden />;

  const can = {
    linkUsers: principal.scopes.includes("user.view"),
    linkWallets: principal.scopes.includes("wallet.view"),
    canDecide: principal.scopes.includes("payout.decide"),
    canRefunds: principal.scopes.includes("refund.view"),
  };
  const { status, cursor } = parsePayoutParams(sp);
  const result = await listPayouts(payoutView(status), cursor);
  const now = Date.now();
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/payouts", sp);
    return null;
  }
  if (result.status === "forbidden") return <OrderForbidden />;
  if (result.status !== "ok") {
    return (
      <PayoutsView
        rows={[]}
        nextCursor=""
        status={status}
        now={now}
        {...can}
        error="Không tải được danh sách yêu cầu rút tiền. Vui lòng thử lại sau."
      />
    );
  }
  return (
    <PayoutsView
      cursor={cursor}
      trail={trailOf(sp)}
      rows={result.rows}
      nextCursor={result.nextCursor}
      status={status}
      now={now}
      {...can}
    />
  );
}

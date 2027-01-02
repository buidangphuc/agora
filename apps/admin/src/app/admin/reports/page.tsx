import { trailOf } from "@/domain/cursorTrail";
import type { Metadata } from "next";

import { ReportsView } from "@/features/admin/ReportsView";
import { parseReportParams } from "@/features/admin/domain/reportParams";
import {
  OrderForbidden,
  OrderUnavailable,
} from "@/features/orders/OrderRefusal";
import { requirePermission } from "@/lib/gateway/permission";
import { listReports } from "@/lib/gateway/reports";
import { getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export const metadata: Metadata = {
  title: "Báo cáo vi phạm",
  description: "Xử lý báo cáo vi phạm về tin đăng.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function ReportsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("report.view");
  if (!principal || !getToken()) {
    redirectGuestToLogin("/admin/reports", sp);
    return null;
  }
  if (!allowed) return <OrderForbidden />;

  const { status, cursor } = parseReportParams(sp);
  const result = await listReports(
    status.toLowerCase() as "open" | "actioned" | "dismissed",
    cursor,
  );
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/reports", sp);
    return null;
  }
  if (result.status === "forbidden") return <OrderForbidden />;
  if (result.status !== "ok") {
    return (
      <OrderUnavailable
        title="Báo cáo vi phạm"
        description="Không tải được danh sách báo cáo. Vui lòng thử lại sau."
      />
    );
  }
  return (
    <ReportsView
      cursor={cursor}
      trail={trailOf(sp)}
      reports={result.items}
      nextCursor={result.nextCursor}
      status={status}
      canDecideListing={principal.scopes.includes("moderation.decide")}
      canClose={principal.scopes.includes("report.decide")}
      canViewReviews={principal.scopes.includes("review.view")}
    />
  );
}

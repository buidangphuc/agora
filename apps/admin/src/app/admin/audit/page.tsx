import { trailOf } from "@/domain/cursorTrail";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import type { Metadata } from "next";

import { AuditLogView } from "@/features/admin/AuditLogView";
import {
  type SearchParams,
  parseAuditFilters,
} from "@/features/admin/domain/auditFilters";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { queryAuditLog } from "@/lib/gateway/audit";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";

export const metadata: Metadata = {
  title: "Nhật ký kiểm toán",
  description:
    "Tra cứu các thao tác quản trị: ai đã làm gì, lên đối tượng nào, vào lúc nào.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

// Same gate order as the cockpit page. The scope decode only gates rendering;
// the gateway enforces `audit.view` on the data itself.
export default async function AuditPage({
  searchParams,
}: {
  searchParams: Promise<SearchParams>;
}) {
  const { principal, allowed } = requirePermission("audit.view");
  const token = getToken();
  if (!principal || !token) {
    redirectGuestToLogin("/admin/audit");
    return null;
  }

  if (!allowed) return <OrderForbidden />;

  const sp = await searchParams;
  const { filters, cursor, params, error } = parseAuditFilters(sp);
  if (error) {
    return (
      <AuditLogView events={[]} nextCursor="" params={params} error={error} />
    );
  }

  const result = await queryAuditLog(filters, cursor);
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/audit");
    return null;
  }
  if (result.status === "forbidden") return <OrderForbidden />;
  if (result.status === "ok") {
    return (
      <AuditLogView
        events={result.events}
        nextCursor={result.nextCursor}
        params={params}
        cursor={cursor}
        trail={trailOf(sp)}
      />
    );
  }
  // InvalidArgument without a date range is a rejected cursor, not a bad range.
  const rangeGiven = Boolean(filters.createdAfter || filters.createdBefore);
  const viewError =
    result.status === "invalid_range" && rangeGiven
      ? "invalid_range"
      : "unavailable";
  return (
    <AuditLogView events={[]} nextCursor="" params={params} error={viewError} />
  );
}

import type { Metadata } from "next";

import { trailOf } from "@/domain/cursorTrail";
import { Users } from "@/features/admin/Users";
import { parseUserFilters } from "@/features/admin/domain/userFilters";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { listUsers } from "@/lib/gateway/users";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export const metadata: Metadata = {
  title: "Quản lý người dùng",
  description: "Tìm người dùng và hạn chế, tạm khóa hoặc cấm tài khoản.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

type SearchParams = Record<string, string | string[] | undefined>;

export default async function UsersPage({
  searchParams,
}: {
  searchParams: Promise<SearchParams>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("user.view");
  const token = getToken();
  if (!principal || !token) {
    redirectGuestToLogin("/admin/users", sp);
    return null;
  }

  if (!allowed) return <OrderForbidden />;

  const filters = parseUserFilters(sp);
  const result = await listUsers(filters, filters.cursor);
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/users", sp);
    return null;
  }
  if (result.status === "forbidden") return <OrderForbidden />;
  const canSetStatus = principal.scopes.includes("user.set_status");
  const canLinkStaff = principal.scopes.includes("staff.manage");
  if (result.status === "ok") {
    return (
      <Users
        users={result.users}
        nextCursor={result.nextCursor}
        filters={filters}
        trail={trailOf(sp)}
        selfId={principal.id}
        canSetStatus={canSetStatus}
        canLinkStaff={canLinkStaff}
      />
    );
  }
  return (
    <Users
      users={[]}
      nextCursor=""
      filters={filters}
      selfId={principal.id}
      canSetStatus={canSetStatus}
      canLinkStaff={canLinkStaff}
      error="unavailable"
    />
  );
}

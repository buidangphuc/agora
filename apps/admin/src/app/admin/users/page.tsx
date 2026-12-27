import type { Metadata } from "next";

import { Users } from "@/features/admin/Users";
import { parseUserFilters } from "@/features/admin/domain/userFilters";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { listUsers } from "@/lib/gateway/users";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { Result } from "@fe-platform/ui/adapters/Result";

export const metadata: Metadata = {
  title: "Quản lý người dùng",
  description: "Tìm người dùng và hạn chế, tạm khóa hoặc cấm tài khoản.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

type SearchParams = Record<string, string | string[] | undefined>;

function Forbidden({ subTitle }: { subTitle: string }) {
  return (
    <Result
      status="403"
      title="Cần tài khoản Quản trị"
      subTitle={subTitle}
      extra={<LinkButton href="/">Quay lại trang chủ</LinkButton>}
    />
  );
}

// Same gate order as the audit page. The scope decode only gates rendering;
// the gateway enforces `admin` on the data itself.
export default async function UsersPage({
  searchParams,
}: {
  searchParams: Promise<SearchParams>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("admin");
  const token = getToken();
  if (!principal || !token) {
    redirectGuestToLogin("/admin/users", sp);
    return null;
  }

  if (!allowed) {
    return (
      <Forbidden subTitle="Tài khoản của bạn không có quyền admin để quản lý người dùng." />
    );
  }

  const filters = parseUserFilters(sp);
  const result = await listUsers(filters, filters.cursor);
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/users", sp);
    return null;
  }
  if (result.status === "forbidden") {
    return (
      <Forbidden subTitle="Gateway từ chối quyền admin cho phiên đăng nhập này." />
    );
  }
  if (result.status === "ok") {
    return (
      <Users
        users={result.users}
        nextCursor={result.nextCursor}
        filters={filters}
        selfId={principal.id}
      />
    );
  }
  return (
    <Users
      users={[]}
      nextCursor=""
      filters={filters}
      selfId={principal.id}
      error="unavailable"
    />
  );
}

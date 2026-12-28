import type { Metadata } from "next";

import { PayoutsView } from "@/features/admin/PayoutsView";
import { parsePayoutParams } from "@/features/admin/domain/payoutParams";
import { listPayouts } from "@/lib/gateway/payouts";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { Result } from "@fe-platform/ui/adapters/Result";

export const metadata: Metadata = {
  title: "Yêu cầu rút tiền",
  description: "Hoàn tất hoặc từ chối yêu cầu rút tiền của người bán.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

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

export default async function PayoutsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("admin");
  if (!principal || !getToken()) {
    redirectGuestToLogin("/admin/payouts", sp);
    return null;
  }
  if (!allowed) {
    return (
      <Forbidden subTitle="Tài khoản của bạn không có quyền admin để xử lý yêu cầu rút tiền." />
    );
  }

  const linkUsers = principal.scopes.includes("user.view");
  const { status, cursor } = parsePayoutParams(sp);
  const result = await listPayouts(status, cursor);
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/payouts", sp);
    return null;
  }
  if (result.status === "forbidden") {
    return (
      <Forbidden subTitle="Gateway từ chối quyền admin cho phiên đăng nhập này." />
    );
  }
  if (result.status !== "ok") {
    return (
      <PayoutsView
        rows={[]}
        nextCursor=""
        status={status}
        linkUsers={linkUsers}
        error="Không tải được danh sách yêu cầu rút tiền. Vui lòng thử lại sau."
      />
    );
  }
  return (
    <PayoutsView
      rows={result.rows}
      nextCursor={result.nextCursor}
      status={status}
      linkUsers={linkUsers}
    />
  );
}

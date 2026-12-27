import type { Metadata } from "next";

import { RefundsView } from "@/features/admin/RefundsView";
import { parseRefundParams } from "@/features/admin/domain/refundParams";
import { requirePermission } from "@/lib/gateway/permission";
import { listProviderRefunds } from "@/lib/gateway/providerRefunds";
import { getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { Result } from "@fe-platform/ui/adapters/Result";

export const metadata: Metadata = {
  title: "Hoàn tiền",
  description: "Tiền trả lại người mua qua đơn vị thanh toán.",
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

export default async function RefundsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("admin");
  if (!principal || !getToken()) {
    redirectGuestToLogin("/admin/payouts/refunds", sp);
    return null;
  }
  if (!allowed) {
    return (
      <Forbidden subTitle="Tài khoản của bạn không có quyền admin để xử lý hoàn tiền." />
    );
  }

  const { filter, cursor } = parseRefundParams(sp);
  const result = await listProviderRefunds(filter, cursor);
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/payouts/refunds", sp);
    return null;
  }
  if (result.status === "forbidden") {
    return (
      <Forbidden subTitle="Gateway từ chối quyền admin cho phiên đăng nhập này." />
    );
  }
  if (result.status !== "ok") {
    return (
      <RefundsView
        rows={[]}
        nextCursor=""
        filter={filter}
        error="Không tải được danh sách hoàn tiền. Vui lòng thử lại sau."
      />
    );
  }
  return (
    <RefundsView
      rows={result.rows}
      nextCursor={result.nextCursor}
      filter={filter}
    />
  );
}

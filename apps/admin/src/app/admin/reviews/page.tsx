import type { Metadata } from "next";

import { ReviewsView } from "@/features/admin/ReviewsView";
import { parseReviewParams } from "@/features/admin/domain/reviewParams";
import { requirePermission } from "@/lib/gateway/permission";
import { listHiddenReviews, listReviews } from "@/lib/gateway/reviews";
import { getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { Result } from "@fe-platform/ui/adapters/Result";

export const metadata: Metadata = {
  title: "Đánh giá sản phẩm",
  description: "Xem, ẩn và hiện lại đánh giá của một tin đăng.",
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

export default async function ReviewsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("admin");
  if (!principal || !getToken()) {
    redirectGuestToLogin("/admin/reviews", sp);
    return null;
  }
  if (!allowed) {
    return (
      <Forbidden subTitle="Tài khoản của bạn không có quyền admin để kiểm duyệt đánh giá." />
    );
  }

  const params = parseReviewParams(sp);
  if (!params.listing) return <ReviewsView {...params} total={0} rows={[]} />;

  const result = params.hidden
    ? await listHiddenReviews(params.listing, params.page)
    : await listReviews(params.listing, params.rating, params.page);
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/reviews", sp);
    return null;
  }
  if (result.status === "forbidden") {
    return (
      <Forbidden subTitle="Gateway từ chối quyền admin cho phiên đăng nhập này." />
    );
  }
  if (result.status !== "ok") {
    return (
      <ReviewsView
        {...params}
        total={0}
        rows={[]}
        error="Không tải được danh sách đánh giá. Vui lòng thử lại sau."
      />
    );
  }
  return (
    <ReviewsView
      {...params}
      page={result.page}
      total={result.total}
      rows={result.items}
    />
  );
}

import type { Metadata } from "next";

import { ReviewsView } from "@/features/admin/ReviewsView";
import { parseReviewParams } from "@/features/admin/domain/reviewParams";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { requirePermission } from "@/lib/gateway/permission";
import { listHiddenReviews, listReviews } from "@/lib/gateway/reviews";
import { getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export const metadata: Metadata = {
  title: "Đánh giá sản phẩm",
  description: "Xem, ẩn và hiện lại đánh giá của một tin đăng.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function ReviewsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("review.view");
  if (!principal || !getToken()) {
    redirectGuestToLogin("/admin/reviews", sp);
    return null;
  }
  if (!allowed) return <OrderForbidden />;
  const canHide = principal.scopes.includes("review.hide");

  const params = parseReviewParams(sp);
  if (!params.listing) {
    return <ReviewsView {...params} canHide={canHide} total={0} rows={[]} />;
  }

  const result = params.hidden
    ? await listHiddenReviews(params.listing, params.page)
    : await listReviews(params.listing, params.rating, params.page);
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/reviews", sp);
    return null;
  }
  if (result.status === "forbidden") return <OrderForbidden />;
  if (result.status !== "ok") {
    return (
      <ReviewsView
        {...params}
        canHide={canHide}
        total={0}
        rows={[]}
        error="Không tải được danh sách đánh giá. Vui lòng thử lại sau."
      />
    );
  }
  return (
    <ReviewsView
      {...params}
      canHide={canHide}
      page={result.page}
      total={result.total}
      rows={result.items}
    />
  );
}

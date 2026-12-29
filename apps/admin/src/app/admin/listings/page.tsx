import type { Metadata } from "next";

import { ModerationQueueView } from "@/features/admin/ModerationQueueView";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { listReviewItems } from "@/lib/gateway/eval";
import { listModerationQueue } from "@/lib/gateway/moderation";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Card } from "@fe-platform/ui/adapters/Card";

export const metadata: Metadata = {
  title: "Hàng chờ kiểm duyệt",
  description: "Duyệt, từ chối hoặc khóa các tin đăng đang chờ kiểm duyệt.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

function ListingsHeader() {
  return (
    <div className="space-y-2">
      <h1 className="text-2xl font-bold tracking-tight text-text-primary md:text-3xl">
        Kiểm duyệt tin đăng
      </h1>
      <p className="text-sm text-text-secondary md:text-base">
        Duyệt, từ chối hoặc khóa các tin đăng đang chờ kiểm duyệt.
      </p>
    </div>
  );
}

// The scope decode only gates rendering; the gateway enforces the permission itself.
export default async function ListingsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("moderation.view");
  const token = getToken();
  if (!principal || !token) {
    redirectGuestToLogin("/admin/listings");
    return null;
  }
  if (!allowed) return <OrderForbidden />;
  const canReview = principal.scopes.includes("eval.admin");

  const raw = Array.isArray(sp.cursor) ? sp.cursor[0] : sp.cursor;
  const cursor = (raw ?? "").trim().slice(0, 256);

  const rawRt = Array.isArray(sp.rt) ? sp.rt[0] : sp.rt;
  const reviewToken = canReview ? (rawRt ?? "").trim().slice(0, 256) : "";
  const firstPage = !cursor && !reviewToken;

  const [result, reviews] = await Promise.all([
    firstPage || cursor
      ? listModerationQueue(cursor)
      : Promise.resolve({
          status: "ok" as const,
          items: [],
          nextCursor: "",
        }),
    canReview && (firstPage || reviewToken)
      ? listReviewItems(reviewToken).catch(
          () => ({ status: "unavailable" }) as const,
        )
      : Promise.resolve(null),
  ]);
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/listings");
    return null;
  }
  if (result.status === "forbidden") return <OrderForbidden />;
  if (result.status !== "ok") {
    return (
      <div className="space-y-6">
        <ListingsHeader />
        <Card padded>
          <p role="alert" className="text-sm text-text-secondary md:text-base">
            Không tải được hàng chờ kiểm duyệt. Vui lòng thử lại sau.
          </p>
        </Card>
      </div>
    );
  }
  return (
    <div>
      <ListingsHeader />
      <ModerationQueueView
        items={result.items}
        nextCursor={result.nextCursor}
        basePath="/admin/listings"
        canDecide={principal.scopes.includes("moderation.decide")}
        reviewItems={reviews?.status === "ok" ? reviews.items : []}
        reviewNextToken={reviews?.status === "ok" ? reviews.nextToken : ""}
      />
    </div>
  );
}

import { trailOf } from "@/domain/cursorTrail";
import {
  UNREAD_FROM_START,
  splitQueueCursor,
} from "@/features/admin/domain/queueCursor";
import { ReadFailure } from "@/features/undos/ReadFailure";
import type { Metadata } from "next";

import { ModerationQueueView } from "@/features/admin/ModerationQueueView";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { listReviewItems } from "@/lib/gateway/eval";
import { listModerationQueue } from "@/lib/gateway/moderation";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Card } from "@fe-platform/ui/adapters/Card";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

export const metadata: Metadata = {
  title: "Hàng chờ kiểm duyệt",
  description: "Duyệt, từ chối hoặc khóa các tin đăng đang chờ kiểm duyệt.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

function ListingsHeader() {
  return (
    <PageHeader
      app="work"
      title="Kiểm duyệt tin đăng"
      description="Duyệt, từ chối hoặc khóa các tin đăng đang chờ kiểm duyệt."
    />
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
  const here = (raw ?? "").trim().slice(0, 513);
  const [listingPart, reviewPart] = splitQueueCursor(here);
  const cursor = listingPart.slice(0, 256);
  const reviewToken = canReview ? reviewPart.slice(0, 256) : "";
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
      ? listReviewItems(
          reviewToken === UNREAD_FROM_START ? "" : reviewToken,
        ).catch(() => ({ status: "unavailable" }) as const)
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
          <ReadFailure text="Không tải được hàng chờ kiểm duyệt. Vui lòng thử lại sau." />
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
        cursor={here}
        trail={trailOf(sp)}
        canDecide={principal.scopes.includes("moderation.decide")}
        reviewItems={reviews?.status === "ok" ? reviews.items : []}
        reviewNextToken={
          reviews?.status === "ok"
            ? reviews.nextToken
            : reviews?.status === "unavailable"
              ? reviewToken || UNREAD_FROM_START
              : ""
        }
        reviewsFailed={reviews?.status === "unavailable"}
      />
    </div>
  );
}

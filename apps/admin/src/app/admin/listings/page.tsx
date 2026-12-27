import type { Metadata } from "next";

import { ModerationQueueView } from "@/features/admin/ModerationQueueView";
import { listReviewItems } from "@/lib/gateway/eval";
import { listModerationQueue } from "@/lib/gateway/moderation";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Card } from "@fe-platform/ui/adapters/Card";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { Result } from "@fe-platform/ui/adapters/Result";

export const metadata: Metadata = {
  title: "Hàng chờ kiểm duyệt",
  description: "Duyệt, từ chối hoặc khóa các tin đăng đang chờ kiểm duyệt.",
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

// The scope decode only gates rendering; the gateway enforces `admin` itself.
export default async function ListingsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("admin");
  const token = getToken();
  if (!principal || !token) {
    redirectGuestToLogin("/admin/listings");
    return null;
  }
  if (!allowed) {
    return (
      <Forbidden subTitle="Tài khoản của bạn không có quyền admin để kiểm duyệt tin đăng." />
    );
  }

  const raw = Array.isArray(sp.cursor) ? sp.cursor[0] : sp.cursor;
  const cursor = (raw ?? "").trim().slice(0, 256);

  const rawRt = Array.isArray(sp.rt) ? sp.rt[0] : sp.rt;
  const reviewToken = (rawRt ?? "").trim().slice(0, 256);
  const firstPage = !cursor && !reviewToken;

  const [result, reviews] = await Promise.all([
    firstPage || cursor
      ? listModerationQueue(cursor)
      : Promise.resolve({
          status: "ok" as const,
          items: [],
          nextCursor: "",
        }),
    firstPage || reviewToken
      ? listReviewItems(reviewToken).catch(
          () => ({ status: "unavailable" }) as const,
        )
      : Promise.resolve(null),
  ]);
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/listings");
    return null;
  }
  if (result.status === "forbidden") {
    return (
      <Forbidden subTitle="Gateway từ chối quyền admin cho phiên đăng nhập này." />
    );
  }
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
        reviewItems={reviews?.status === "ok" ? reviews.items : []}
        reviewNextToken={reviews?.status === "ok" ? reviews.nextToken : ""}
      />
    </div>
  );
}

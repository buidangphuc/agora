import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Suspense } from "react";

import { RetryButton } from "@/features/account/RetryButton";
import { OrderDetailView } from "@/features/order/OrderDetailView";
import {
  OrderTimelineSection,
  OrderTimelineSkeleton,
} from "@/features/order/OrderTimelineSection";
import { ReturnRequestForm } from "@/features/order/ReturnRequestModal";
import { parseDetailTab } from "@/features/order/domain/detailTab";
import { listOrderDisputes } from "@/lib/gateway/disputes";
import { getPrincipal } from "@/lib/gateway/session";
import { listOrderUndos } from "@/lib/gateway/undos";
import { UndoKind } from "@fe-platform/contract/platform/order/v1/order_pb";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Result } from "@fe-platform/ui/adapters/Result";

import { loadOrderResult } from "./data";

export const dynamic = "force-dynamic";

const backLink = (
  <Link href="/account/orders" variant="outline" size="md">
    Về đơn hàng của tôi
  </Link>
);

export default async function BuyerOrderDetailPage(props: {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ tab?: string }>;
}) {
  const searchParams = await props.searchParams;
  const params = await props.params;
  const me = getPrincipal();
  if (!me)
    redirectGuestToLogin(
      `/account/orders/${encodeURIComponent(params.id)}`,
      searchParams,
    );

  // Resolve ownership first: nothing else (parcel, saga, items) is fetched
  // or rendered unless the order is the caller's own.
  const res = await loadOrderResult(params.id);

  if (res.kind === "forbidden") {
    return (
      <Result
        status="403"
        title="Bạn không có quyền xem đơn hàng này"
        subTitle="Đơn hàng này thuộc về một tài khoản khác."
        extra={backLink}
      />
    );
  }
  if (res.kind === "not_found") {
    return (
      <Result
        status="404"
        title="Không tìm thấy đơn hàng"
        subTitle="Đơn hàng không tồn tại hoặc đã bị xóa."
        extra={backLink}
      />
    );
  }
  if (res.kind === "error") {
    return (
      <ReturnRequestForm key={params.id} orderId={params.id}>
        <section className="mx-auto w-full max-w-5xl py-4 md:py-8">
          <Alert
            type="error"
            title="Không tải được đơn hàng"
            description="Đã có lỗi khi tải đơn hàng này. Vui lòng thử lại."
            action={<RetryButton />}
          />
        </section>
      </ReturnRequestForm>
    );
  }

  // Server data, so the returns are still listed after a reload.
  const [undos, disputeRes] = await Promise.all([
    listOrderUndos(res.order.id),
    listOrderDisputes(res.order.id),
  ]);

  return (
    <ReturnRequestForm
      key={params.id}
      orderId={params.id}
      lines={res.order.items}
      returnIds={
        undos.status === "ok"
          ? undos.undos
              .filter((u) => u.kind === UndoKind.RETURN)
              .map((u) => u.returnId)
          : undefined
      }
    >
      <section className="py-4 md:py-8">
        <OrderDetailView
          order={res.order}
          undos={undos}
          tab={parseDetailTab(searchParams.tab)}
          disputes={disputeRes.status === "ok" ? disputeRes.disputes : []}
          disputesFailed={disputeRes.status !== "ok"}
          timeline={
            <Suspense fallback={<OrderTimelineSkeleton />}>
              <OrderTimelineSection order={res.order} />
            </Suspense>
          }
        />
      </section>
    </ReturnRequestForm>
  );
}

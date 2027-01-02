import type { Metadata } from "next";
import type { ReactNode } from "react";

import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Result } from "@fe-platform/ui/adapters/Result";

import { GoodwillRefundForm } from "@/features/finance/GoodwillRefundForm";
import {
  type GoodwillOffer,
  goodwillOf,
} from "@/features/finance/domain/goodwillOffer";
import { OrderDetailView } from "@/features/orders/OrderDetailView";
import {
  OrderForbidden,
  OrderUnavailable,
} from "@/features/orders/OrderRefusal";
import { orderHref } from "@/features/orders/domain/orderFilters";
import { getOrderSaga, getStaffOrder } from "@/lib/gateway/orders";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { listOrderUndos, quoteUndo } from "@/lib/gateway/undos";

export const metadata: Metadata = {
  title: "Chi tiết đơn hàng",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

const MAX_ID = 128;

const notFound = <Result status="404" title="Không tìm thấy đơn hàng" />;

function decode(raw: string): string {
  try {
    return decodeURIComponent(raw);
  } catch {
    return "";
  }
}

export default async function OrderPage({
  params,
}: {
  params: Promise<{ orderId: string }>;
}) {
  const id = decode((await params).orderId);
  const { principal, allowed } = requirePermission("order.view");
  if (!principal || !getToken()) {
    redirectGuestToLogin(orderHref(id), {});
    return null;
  }
  if (!allowed) return <OrderForbidden />;
  if (!id || id.length > MAX_ID) return notFound;

  const found = await getStaffOrder(id);
  if (found.status === "unauthenticated") {
    redirectGuestToLogin(orderHref(id), {});
    return null;
  }
  if (found.status === "forbidden") return <OrderForbidden />;
  if (found.status === "not_found") return notFound;
  const withRefundForm = (offer: GoodwillOffer, content: ReactNode) => (
    <GoodwillRefundForm key={id} orderId={id} offer={offer}>
      {content}
    </GoodwillRefundForm>
  );
  if (found.status !== "ok") {
    return withRefundForm(
      "none",
      <OrderUnavailable
        title="Chi tiết đơn hàng"
        description="Không tải được đơn hàng này. Đơn chỉ mở được khi nhật ký kiểm toán hoạt động; vui lòng thử lại sau."
      />,
    );
  }

  const has = (scope: string) => principal.scopes.includes(scope);
  const [saga, undos, quoted] = await Promise.all([
    getOrderSaga(id),
    has("return.view") || has("refund.view") ? listOrderUndos(id) : null,
    has("payment.refund")
      ? quoteUndo({ orderId: id, goods: 0, shipping: 0 })
      : null,
  ]);

  return withRefundForm(
    goodwillOf(quoted),
    <OrderDetailView
      order={found.order}
      steps={saga.status === "ok" ? saga.steps : "unavailable"}
      undos={undos}
      canDecide={has("return.decide")}
      canRetry={has("refund.decide")}
      canCloseHold={has("dispute.decide")}
      canEdit={principal.scopes.includes("order.edit")}
      canForceCancel={principal.scopes.includes("order.force_cancel")}
      linkPayment={principal.scopes.includes("payment.view")}
    />,
  );
}

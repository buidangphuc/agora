import type { Metadata } from "next";

import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Result } from "@fe-platform/ui/adapters/Result";

import { OrderDetailView } from "@/features/orders/OrderDetailView";
import {
  OrderForbidden,
  OrderUnavailable,
} from "@/features/orders/OrderRefusal";
import { orderHref } from "@/features/orders/domain/orderFilters";
import {
  getOrderSaga,
  getOrderShipment,
  getStaffOrder,
  listReturnsOfOrder,
} from "@/lib/gateway/orders";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";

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
  if (found.status !== "ok") {
    return (
      <OrderUnavailable description="Không tải được đơn hàng này. Đơn chỉ mở được khi nhật ký kiểm toán hoạt động; vui lòng thử lại sau." />
    );
  }

  const [shipment, saga, returns] = await Promise.all([
    getOrderShipment(id),
    getOrderSaga(id),
    principal.scopes.includes("return.view") ? listReturnsOfOrder(id) : null,
  ]);

  return (
    <OrderDetailView
      order={found.order}
      shipment={
        shipment.status === "ok"
          ? shipment.shipment
          : shipment.status === "not_found"
            ? null
            : "unavailable"
      }
      steps={saga.status === "ok" ? saga.steps : "unavailable"}
      returns={
        returns === null
          ? null
          : returns.status === "ok"
            ? returns.returns
            : "unavailable"
      }
      canEdit={principal.scopes.includes("order.edit")}
      canForceCancel={principal.scopes.includes("order.force_cancel")}
      canRefund={principal.scopes.includes("payment.refund")}
      linkPayment={principal.scopes.includes("payment.view")}
    />
  );
}

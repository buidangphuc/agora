import { notFound } from "next/navigation";

import { OrderDetailView } from "@/features/seller/OrderDetailView";
import { OrderStatementCard } from "@/features/seller/OrderStatementCard";
import { PrintButton } from "@/features/seller/PrintButton";
import { PrintStyles } from "@/features/seller/PrintStyles";
import { SellerDisputes } from "@/features/seller/SellerDisputes";
import { SellerReturns } from "@/features/seller/SellerReturns";
import { ShipOrderButton } from "@/features/seller/ShipOrderButton";
import { isToShip } from "@/features/seller/domain/orderStatus";
import {
  type SellerDisputeRead,
  listOrderDisputes,
} from "@/lib/gateway/disputes";
import { getTracking } from "@/lib/gateway/orders";
import { getOrderStatement } from "@/lib/gateway/payment";
import { getPrincipal } from "@/lib/gateway/session";
import { type UndoList, listOrderUndos } from "@/lib/gateway/undos";
import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

import { isOwnedBy, loadSellerOrder } from "./data";

export const dynamic = "force-dynamic";

const UNREAD: UndoList = { status: "unavailable" };
const NOT_ASKED: SellerDisputeRead = { status: "ok", disputes: [] };

/** Profile > Advanced Profile on real order data. */
export default async function SellerOrderDetailPage(props: {
  params: Promise<{ id: string }>;
  searchParams?: Promise<{ tab?: string }>;
}) {
  const searchParams = (await props.searchParams) ?? {};
  const params = await props.params;
  const me = getPrincipal();
  const order = await loadSellerOrder(params.id);
  if (!order || !isOwnedBy(order, me)) {
    notFound();
    return null;
  }

  const tab =
    searchParams.tab === "shipment" || searchParams.tab === "returns"
      ? searchParams.tab
      : "items";
  const [tracking, undos, disputes, statement] = await Promise.all([
    tab === "shipment" && order.trackingNumber !== ""
      ? getTracking(order.id)
      : null,
    tab === "returns" ? listOrderUndos(order.id) : UNREAD,
    tab === "returns" ? listOrderDisputes(order.id) : NOT_ASKED,
    getOrderStatement(order.id),
  ]);
  const base = `/seller/orders/${order.id}`;

  return (
    <>
      <PrintStyles />
      <PageHeader
        app="work"
        title={`Đơn hàng #${order.id.slice(0, 8)}`}
        description="Xử lý đơn hàng và in phiếu đóng gói."
        back={{ href: "/seller/orders", label: "Quản lý đơn hàng" }}
        actions={
          <div className="flex flex-wrap items-center gap-3">
            <PrintButton />
            {isToShip(order) && (
              <ShipOrderButton orderId={order.id} variant="primary" size="md" />
            )}
          </div>
        }
      />
      <div className="mb-6">
        <OrderStatementCard read={statement} retryHref={base} />
      </div>
      <OrderDetailView
        order={order}
        tracking={tracking}
        tab={tab}
        tabHref={(id) => (id === "items" ? base : `${base}?tab=${id}`)}
        returnsPanel={
          <div className="space-y-4">
            <SellerDisputes read={disputes} retryHref={`${base}?tab=returns`} />
            <SellerReturns
              orderId={order.id}
              method={order.paymentMethod}
              list={undos}
            />
          </div>
        }
      />
    </>
  );
}

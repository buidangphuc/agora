import { notFound } from "next/navigation";

import { OrderDetailView } from "@/features/seller/OrderDetailView";
import { OrderSettlementCard } from "@/features/seller/OrderSettlementCard";
import { PrintButton } from "@/features/seller/PrintButton";
import { PrintStyles } from "@/features/seller/PrintStyles";
import { SellerPageHeader } from "@/features/seller/SellerPageHeader";
import { SellerReturns } from "@/features/seller/SellerReturns";
import { ShipOrderButton } from "@/features/seller/ShipOrderButton";
import { isShippable } from "@/features/seller/domain/orderStatus";
import { getTracking, listOrderReturns } from "@/lib/gateway/orders";
import { getOrderSettlement, getPayment } from "@/lib/gateway/payment";
import { getPrincipal } from "@/lib/gateway/session";
import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";

import { isOwnedBy, loadSellerOrder } from "./data";

export const dynamic = "force-dynamic";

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

  const settlementRead = (async () => {
    try {
      return { settlement: await getOrderSettlement(order.id), failed: false };
    } catch {
      return { settlement: null, failed: true };
    }
  })();
  const tab =
    searchParams.tab === "shipment" || searchParams.tab === "returns"
      ? searchParams.tab
      : "items";
  // Returns come from the order service, the refund each one got from the
  // payment; both through the gateway. An unreadable payment is passed as null.
  const [tracking, [returns, payment]] = await Promise.all([
    tab === "shipment" && order.trackingNumber !== ""
      ? getTracking(order.id)
      : null,
    tab === "returns"
      ? Promise.all([
          listOrderReturns(order.id),
          getPayment(undefined, order.id),
        ])
      : ([[], null] as [[], null]),
  ]);
  const { settlement, failed } = await settlementRead;
  const base = `/seller/orders/${order.id}`;

  return (
    <>
      <PrintStyles />
      <SellerPageHeader
        title={`Đơn hàng #${order.id.slice(0, 8)}`}
        description="Xử lý đơn hàng và in phiếu đóng gói."
        trail={[{ label: "Quản lý đơn hàng", href: "/seller/orders" }]}
        action={
          <div className="flex flex-wrap items-center gap-3">
            <PrintButton />
            {isShippable(order.status) && (
              <ShipOrderButton
                orderId={order.id}
                variant="primary"
                size="md"
                withConfirm
              />
            )}
          </div>
        }
      />
      <div className="mb-6">
        <OrderSettlementCard
          settlement={settlement}
          failed={failed}
          retryHref={`/seller/orders/${order.id}`}
        />
      </div>
      <OrderDetailView
        order={order}
        tracking={tracking}
        tab={tab}
        tabHref={(id) => (id === "items" ? base : `${base}?tab=${id}`)}
        returnsPanel={
          <SellerReturns
            orderId={order.id}
            paidOnline={order.paidAt !== ""}
            returns={returns}
            payment={payment}
          />
        }
      />
    </>
  );
}

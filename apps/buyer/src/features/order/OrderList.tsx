import { formatXu } from "@/components/ui/format";
import { formatDateTime } from "@/domain/dateTime";
import type { ViewOrder } from "@/lib/gateway/orders";
import { shopLabel } from "@/lib/gateway/shops";
import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { orderStateText } from "@fe-platform/contract/views/orders";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PriceTag } from "@fe-platform/ui/adapters/PriceTag";
import { Tag } from "@fe-platform/ui/adapters/Tag";
import React from "react";
import { ConfirmReceiptButton } from "./ConfirmReceiptButton";
import { OrderActions, ReviewButton } from "./OrderActionButtons";
import { OrderItemThumb } from "./OrderItemThumb";
import { OrderStatusBadge } from "./OrderStatusBadge";
import { ordersHref } from "./OrderStatusTabs";
import {
  awaitsPayment,
  canConfirmReceipt,
  canPayAgain,
} from "./domain/lifecycle";
import type { OrderStatusKey } from "./domain/paginateOrders";

/** Cancel is offered on the list only while the order is still pending. */
export function canCancelFromList(status: OrderStatus): boolean {
  return status === OrderStatus.PENDING;
}

function OrderRow({
  order,
  shopName,
  first,
  sharedCheckout,
}: {
  order: ViewOrder;
  shopName?: string;
  first: boolean;
  sharedCheckout: boolean;
}) {
  const isOnlinePending = awaitsPayment(order);

  const now = new Date();
  const payable = isOnlinePending && canPayAgain(order, now);
  const hasDue = isOnlinePending && order.paymentDueAt !== "";

  return (
    <Card data-testid="order-card">
      <div className="flex flex-col gap-3 border-b border-border-subtle px-4 py-4 sm:flex-row sm:items-center sm:justify-between sm:px-6">
        <div className="min-w-0">
          <p className="truncate text-base font-semibold text-text-primary">
            {shopLabel(order.sellerId, shopName)}
          </p>
          <p className="text-sm text-text-secondary">
            Mã đơn: #{order.id.slice(0, 8)}
            {order.createdAt && <> · {order.createdAt}</>}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {sharedCheckout && <Tag>Đặt cùng lúc với đơn khác</Tag>}
          <OrderStatusBadge
            status={order.status}
            label={orderStateText(order)}
            data-testid="order-status"
          />
          <span className="text-sm text-text-secondary">
            {order.paymentMethodText}
          </span>
        </div>
      </div>

      <ul className="divide-y divide-border-subtle px-4 sm:px-6">
        {order.items.map((it) => (
          <li key={it.id} className="flex items-start gap-4 py-4">
            <OrderItemThumb
              imageUrl={it.imageUrl}
              title={it.title}
              eager={first}
            />
            <div className="flex min-w-0 flex-1 flex-col gap-1">
              <span className="line-clamp-2 text-base font-medium text-text-primary">
                <Link href={`/listing/${it.listingId}`} variant="subtle">
                  {it.title}
                </Link>
              </span>
              {it.variantName && (
                <p className="text-sm text-text-secondary">
                  Phân loại: {it.variantName}
                </p>
              )}
              <p className="text-sm text-text-secondary">x{it.quantity}</p>
            </div>
            <div className="flex shrink-0 flex-col items-end gap-2">
              <PriceTag price={it.unitPrice * it.quantity} size="md" />
              {order.status === OrderStatus.COMPLETED && (
                <ReviewButton
                  listingId={it.listingId}
                  orderId={order.id}
                  productTitle={it.title}
                />
              )}
            </div>
          </li>
        ))}
      </ul>

      <div className="flex flex-col gap-4 border-t border-border-subtle bg-surface-muted px-4 py-4 sm:px-6">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
          <div className="flex min-w-0 flex-col gap-1 text-sm text-text-secondary">
            {order.recipientName && (
              <p className="break-words">
                <span className="font-medium text-text-primary">
                  Giao đến:{" "}
                </span>
                {[order.recipientName, order.phone && `(${order.phone})`]
                  .filter(Boolean)
                  .join(" ")}
                {order.addressFull && ` - ${order.addressFull}`}
              </p>
            )}
            {hasDue && payable && (
              <p>Hạn thanh toán: {formatDateTime(order.paymentDueAt)}</p>
            )}
            {hasDue && !payable && <p>Đã hết hạn thanh toán</p>}
            {order.trackingNumber && (
              <p className="break-all">Mã vận đơn: {order.trackingNumber}</p>
            )}
          </div>
          <div className="flex shrink-0 flex-col gap-1 sm:items-end">
            <div className="flex items-baseline justify-between gap-2 sm:justify-end">
              <span className="text-sm text-text-secondary">
                Tổng thanh toán:
              </span>
              <PriceTag price={order.totalAmount} size="lg" />
            </div>
            {order.xuAmount > 0 && (
              <p className="text-sm text-text-secondary">
                Đã dùng {formatXu(order.xuAmount)}
              </p>
            )}
          </div>
        </div>

        <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:justify-end">
          <Link
            href={`/account/orders/${order.id}`}
            variant="outline"
            size="sm"
            fullWidth="mobile"
          >
            Xem chi tiết
          </Link>
          {payable && (
            <Link
              href={`/checkout/pay/${order.id}`}
              variant="primary"
              size="sm"
              fullWidth="mobile"
            >
              Thanh toán lại
            </Link>
          )}
          {canConfirmReceipt(order) && (
            <ConfirmReceiptButton orderId={order.id} />
          )}
          <OrderActions
            orderId={order.id}
            orderTotal={order.orderValue}
            directRefunded={order.directRefundedAmount}
            money={order.totalAmount}
            xu={order.xuAmount}
            paid={order.paidAt !== ""}
            canCancel={canCancelFromList(order.status)}
            canReturn={false}
          />
        </div>
      </div>
    </Card>
  );
}

/** Empty state of the selected tab, with the way back. */
export function OrdersEmpty({ status }: { status: OrderStatusKey }) {
  if (status === "all") {
    return (
      <Empty
        description="Bạn chưa có đơn hàng nào"
        action={
          <Link href="/" variant="primary" size="sm">
            Mua sắm ngay
          </Link>
        }
      />
    );
  }
  return (
    <Empty
      description="Chưa có đơn hàng nào ở trạng thái này"
      action={
        <Link href={ordersHref("all")} variant="outline" size="sm">
          Xem tất cả đơn hàng
        </Link>
      }
    />
  );
}

/**
 * The buyer order list: one `Card` per order. Server component; only the
 * action buttons are client islands.
 */
export function OrderList({
  orders,
  status,
  shopNames,
}: {
  orders: ViewOrder[];
  status: OrderStatusKey;
  shopNames: Map<string, string>;
}) {
  if (orders.length === 0) return <OrdersEmpty status={status} />;
  return (
    <div className="flex flex-col gap-4 md:gap-6">
      {orders.map((o, i) => (
        <OrderRow
          key={o.id}
          order={o}
          shopName={shopNames.get(o.sellerId)}
          first={i === 0}
          sharedCheckout={
            o.checkoutId !== "" &&
            orders.some((x) => x.id !== o.id && x.checkoutId === o.checkoutId)
          }
        />
      ))}
    </div>
  );
}

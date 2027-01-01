import type {
  ViewOrder,
  ViewOrderReturn,
} from "@fe-platform/contract/views/orders";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Link } from "@fe-platform/ui/adapters/Link";

import { formatPrice } from "@/components/ui/format";
import { customerHref } from "@/domain/customer";
import { formatNumericDate, formatVnMinutes } from "@/domain/dateTime";
import { GoodwillRefundForm } from "@/features/finance/GoodwillRefundForm";
import { paymentsHref } from "@/features/finance/domain/financeParams";
import type { OrderSagaStep } from "@/lib/gateway/orders";

import { OrderControls } from "./OrderControls";
import { SAGA_STEP_STATES, SAGA_STEP_TITLES } from "./domain/orderLabels";
import {
  getReturnReasonText,
  isCancelled,
  isShipped,
  orderMoves,
  orderStateText,
  staffCashText,
  takesGoodwillRefund,
} from "./domain/orderRules";

export type Section<T> = T | "unavailable";

function Heading({ children }: { children: string }) {
  return (
    <h2 className="text-lg font-semibold text-text-primary">{children}</h2>
  );
}

const Failed = () => (
  <p role="alert" className="text-sm text-text-secondary">
    Không tải được phần này. Vui lòng thử lại sau.
  </p>
);

export function OrderDetailView({
  order,
  steps,
  returns,
  canEdit,
  canForceCancel,
  canRefund,
  linkPayment,
}: {
  order: ViewOrder;
  steps: Section<OrderSagaStep[]>;
  returns: Section<ViewOrderReturn[]> | null;
  canEdit: boolean;
  canForceCancel: boolean;
  canRefund: boolean;
  linkPayment: boolean;
}) {
  const { status } = order;
  const moves = orderMoves(order);

  return (
    <div className="mx-auto max-w-6xl space-y-6 p-6">
      <Link href="/admin/orders" variant="subtle">
        Về danh sách đơn
      </Link>
      <h1 className="text-2xl font-bold text-text-primary">Đơn {order.id}</h1>
      {canEdit || canForceCancel ? (
        <OrderControls
          orderId={order.id}
          canShip={canEdit && moves.ship}
          canCancel={canForceCancel && moves.cancel}
          shipped={isShipped(status)}
        />
      ) : null}
      {canRefund && takesGoodwillRefund(order) ? (
        <GoodwillRefundForm key={order.id} orderId={order.id} />
      ) : null}
      {linkPayment ? (
        <Link
          href={paymentsHref("order", order.id)}
          variant="secondary"
          size="sm"
        >
          Xem thanh toán
        </Link>
      ) : null}
      <Card>
        <Descriptions
          items={[
            {
              key: "status",
              label: "Trạng thái",
              children: orderStateText(order),
            },
            {
              key: "buyer",
              label: "Người mua",
              children: (
                <Link href={customerHref(order.buyerId)}>{order.buyerId}</Link>
              ),
            },
            { key: "seller", label: "Người bán", children: order.sellerId },
            { key: "created", label: "Đặt lúc", children: order.createdAt },
            {
              key: "subtotal",
              label: "Tiền hàng",
              children: formatPrice(order.itemsSubtotal),
            },
            {
              key: "shipping",
              label: "Phí vận chuyển",
              children: formatPrice(order.shippingFee),
            },
            {
              key: "discount",
              label: "Giảm giá của shop",
              children: formatPrice(order.discountAmount),
            },
            {
              key: "platform",
              label: "Giảm giá của sàn",
              children: formatPrice(order.platformDiscountAmount),
            },
            { key: "xu", label: "Xu", children: formatPrice(order.xuAmount) },
            {
              key: "total",
              label: "Người mua trả",
              children: formatPrice(order.totalAmount),
            },
            {
              key: "method",
              label: "Phương thức thanh toán",
              children: order.paymentMethodText,
            },
            {
              key: "paid",
              label: "Thanh toán lúc",
              children: order.paidAt || "Chưa thanh toán trực tuyến",
            },
            {
              key: "refunded",
              label: "Đã hoàn thiện chí",
              children: formatPrice(order.directRefundedAmount ?? 0),
            },
            {
              key: "address",
              label: "Địa chỉ nhận",
              children: [order.recipientName, order.phone, order.addressFull]
                .filter(Boolean)
                .join(" · "),
            },
            ...(order.shipFromName
              ? [
                  {
                    key: "shipFrom",
                    label: "Gửi từ",
                    children: order.shipFromName,
                  },
                ]
              : []),
            ...(order.estimatedDeliveryAt && !isCancelled(status)
              ? [
                  {
                    key: "eta",
                    label: "Dự kiến giao",
                    children: formatNumericDate(order.estimatedDeliveryAt),
                  },
                ]
              : []),
            ...(order.trackingNumber
              ? [
                  {
                    key: "tracking",
                    label: "Mã vận đơn",
                    children: order.trackingNumber,
                  },
                ]
              : []),
            ...(order.deliveredAt
              ? [
                  {
                    key: "delivered",
                    label: "Đã giao lúc",
                    children: formatVnMinutes(order.deliveredAt),
                  },
                ]
              : []),
          ]}
        />
      </Card>
      <Heading>Sản phẩm</Heading>
      <ul className="space-y-1 text-sm">
        {order.items.map((i) => (
          <li key={i.id}>
            {i.title} × {i.quantity} · {formatPrice(i.unitPrice)}
          </li>
        ))}
      </ul>
      <Heading>Các bước xử lý</Heading>
      {steps === "unavailable" ? (
        <Failed />
      ) : (
        <ol className="space-y-1 text-sm">
          {steps.map((s) => (
            <li key={`${s.kind}-${s.at}`}>
              {SAGA_STEP_TITLES[s.kind]} · {SAGA_STEP_STATES[s.status]}
              {s.at ? ` · ${s.at}` : ""}
              {s.detail ? ` · ${s.detail}` : ""}
            </li>
          ))}
        </ol>
      )}
      {returns === null ? null : (
        <>
          <Heading>Trả hàng</Heading>
          {returns === "unavailable" ? (
            <Failed />
          ) : returns.length === 0 ? (
            <p className="text-sm text-text-secondary">
              Không có yêu cầu trả hàng.
            </p>
          ) : (
            <ul className="space-y-1 text-sm">
              {returns.map((r) => {
                const cash = staffCashText(r.moneyState, r.cashPart);
                return (
                  <li key={r.id}>
                    {r.id} · {r.statusText} · {formatPrice(r.refundAmount)} ·{" "}
                    {getReturnReasonText(r)}
                    {cash ? ` · ${cash}` : ""}
                  </li>
                );
              })}
            </ul>
          )}
        </>
      )}
    </div>
  );
}

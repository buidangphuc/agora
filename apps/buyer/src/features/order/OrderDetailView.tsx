import React from "react";

import { formatPrice, formatXu } from "@/components/ui/format";
import { formatDateTime, formatNumericDate } from "@/domain/dateTime";
import type { ViewDispute } from "@/lib/gateway/disputes";
import type { ViewOrder, ViewOrderItem } from "@/lib/gateway/orders";
import type { UndoList } from "@/lib/gateway/undos";
import { claimedWithoutGoods } from "@fe-platform/contract/views/undos";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Breadcrumb } from "@fe-platform/ui/adapters/Breadcrumb";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PriceTag } from "@fe-platform/ui/adapters/PriceTag";
import { Stepper } from "@fe-platform/ui/adapters/Stepper";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";
import { CancelledNote } from "./CancelledNote";
import { ConfirmReceiptButton } from "./ConfirmReceiptButton";
import { OrderActions, ReviewButton } from "./OrderActionButtons";
import { OrderDetailTabs } from "./OrderDetailTabs";
import { OrderItemThumb } from "./OrderItemThumb";
import { OrderStatusBadge } from "./OrderStatusBadge";
import { UndoSection } from "./UndoSection";
import type { OrderDetailTab } from "./domain/detailTab";
import { getPaymentMethodText, orderDetailState } from "./domain/orderDetail";

function itemColumns(
  order: ViewOrder,
  completed: boolean,
): TableColumn<ViewOrderItem>[] {
  return [
    {
      key: "product",
      title: "Sản phẩm",
      render: (it, index) => (
        <div className="flex items-start gap-4">
          <OrderItemThumb
            imageUrl={it.imageUrl}
            title={it.title}
            eager={index === 0}
          />
          <div className="flex min-w-0 flex-col gap-1">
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
            <div className="flex items-center gap-1 text-sm text-text-secondary md:hidden">
              {it.quantity} × <PriceTag price={it.unitPrice} size="sm" />
            </div>
            {completed && (
              <div className="pt-1">
                <ReviewButton
                  listingId={it.listingId}
                  orderId={order.id}
                  productTitle={it.title}
                />
              </div>
            )}
          </div>
        </div>
      ),
    },
    {
      key: "price",
      title: "Đơn giá",
      align: "right",
      hideBelow: "md",
      render: (it) => <PriceTag price={it.unitPrice} size="sm" />,
    },
    {
      key: "qty",
      title: "Số lượng",
      align: "center",
      hideBelow: "md",
      render: (it) => it.quantity,
    },
    {
      key: "subtotal",
      title: "Thành tiền",
      align: "right",
      render: (it) => <PriceTag price={it.unitPrice * it.quantity} size="md" />,
    },
  ];
}

/**
 * The order detail (Ant Design Pro "Advanced Profile"): header, progress band,
 * description blocks, items table and the Hành trình / Trả hàng tabs.
 * A server component; actions and tabs are client islands.
 */
export function OrderDetailView({
  order,
  timeline,
  undos,
  tab = "timeline",
  disputes = [],
  disputesFailed = false,
}: {
  order: ViewOrder;
  /** The (Suspense-wrapped) order timeline. */
  timeline: React.ReactNode;
  undos: UndoList;
  tab?: OrderDetailTab;
  disputes?: ViewDispute[];
  disputesFailed?: boolean;
}) {
  const {
    cancelled,
    shipped,
    completed,
    receivable,
    returnClosed,
    stateText,
    isOnlinePending,
    payable,
    confirming,
    cancelNote,
    steps,
  } = orderDetailState(order, new Date());
  const listed = undos.status === "ok" ? undos.undos : [];
  const returnable = undos.status === "ok" && undos.canRequestReturn;
  const cancellable = undos.status === "ok" && undos.canCancel;

  const recipient = [
    { key: "recipient", label: "Người nhận", children: order.recipientName },
    { key: "phone", label: "Số điện thoại", children: order.phone },
    { key: "address", label: "Địa chỉ nhận hàng", children: order.addressFull },
    { key: "shipFrom", label: "Gửi từ", children: order.shipFromName },
    ...(order.estimatedDeliveryAt && !cancelled
      ? [
          {
            key: "eta",
            label: "Dự kiến giao",
            children: formatNumericDate(order.estimatedDeliveryAt),
          },
        ]
      : []),
    {
      key: "payment",
      label: "Hình thức thanh toán",
      children: getPaymentMethodText(order.paymentMethod),
    },
    ...(order.voucherCode
      ? [{ key: "voucher", label: "Mã giảm giá", children: order.voucherCode }]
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
  ].filter((d) => d.children !== "");

  const amounts = [
    {
      key: "subtotal",
      label: "Tổng tiền hàng",
      children: <PriceTag price={order.itemsSubtotal} size="md" />,
    },
    {
      key: "shipping",
      label: "Phí vận chuyển",
      children: <PriceTag price={order.shippingFee} size="md" />,
    },
    ...(order.discountAmount > 0
      ? [
          {
            key: "discount",
            label: "Giảm giá",
            children: (
              <span className="text-accent-success-dark">
                -{formatPrice(order.discountAmount)}
              </span>
            ),
          },
        ]
      : []),
    ...(order.xuAmount > 0
      ? [
          {
            key: "xu",
            label: "Đã dùng xu",
            children: `-${formatXu(order.xuAmount)}`,
          },
        ]
      : []),
    {
      key: "total",
      label: "Tổng thanh toán",
      children: <PriceTag price={order.totalAmount} size="lg" />,
    },
  ];

  return (
    <div className="mx-auto flex w-full max-w-5xl flex-col gap-6 md:gap-8">
      <Card padded>
        <header className="flex flex-col gap-4 md:gap-6">
          <Breadcrumb
            items={[
              { label: "Đơn hàng của tôi", href: "/account/orders" },
              { label: `Chi tiết #${order.id.slice(0, 8)}` },
            ]}
          />
          <div className="flex flex-col gap-6 lg:flex-row lg:items-start lg:justify-between">
            <div className="flex min-w-0 flex-col gap-2">
              <div className="flex flex-wrap items-center gap-3">
                <h1 className="text-2xl font-semibold tracking-tight text-text-primary md:text-3xl">
                  Order #{order.id.slice(0, 8)}
                </h1>
                <OrderStatusBadge
                  status={order.status}
                  label={stateText}
                  data-testid="order-status"
                />
              </div>
              {order.createdAt && (
                <p className="text-sm text-text-secondary">
                  Ngày đặt: {order.createdAt}
                </p>
              )}
              {confirming && (
                <p className="text-sm text-text-secondary">Đang xác nhận đơn</p>
              )}
              {isOnlinePending && order.paymentDueAt !== "" && payable && (
                <p className="text-sm text-text-secondary">
                  Hạn thanh toán: {formatDateTime(order.paymentDueAt)}
                </p>
              )}
              {isOnlinePending && order.paymentDueAt !== "" && !payable && (
                <p className="text-sm text-text-secondary">
                  Đã hết hạn thanh toán
                </p>
              )}
              {shipped && order.autoCompleteAt !== "" && (
                <p className="text-sm text-text-secondary">
                  Tự động hoàn thành vào {formatDateTime(order.autoCompleteAt)}
                </p>
              )}
              {completed && returnable && order.returnWindowEndsAt !== "" && (
                <p className="text-sm text-text-secondary">
                  Có thể gửi yêu cầu trả hàng / hoàn tiền đến{" "}
                  {formatDateTime(order.returnWindowEndsAt)}
                </p>
              )}
              {completed && returnClosed && (
                <p className="text-sm text-text-secondary">
                  Đã hết thời hạn trả hàng
                </p>
              )}
              <div className="pt-2">
                <PriceTag price={order.totalAmount} size="xl" />
              </div>
            </div>
            <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap lg:max-w-sm lg:justify-end">
              {payable && (
                <Link
                  href={`/checkout/pay/${order.id}`}
                  variant="primary"
                  size="md"
                  fullWidth="mobile"
                >
                  Thanh toán lại
                </Link>
              )}
              {receivable && (
                <ConfirmReceiptButton orderId={order.id} size="md" />
              )}
              <OrderActions
                orderId={order.id}
                method={order.paymentMethod}
                primaryReorder
                canCancel={cancellable}
                canReturn={returnable}
                moneyOnly={listed.some(claimedWithoutGoods)}
              />
            </div>
          </div>
        </header>
      </Card>

      <section aria-label="Tiến trình đơn hàng">
        {cancelled ? (
          <CancelledNote order={order} note={cancelNote} undos={listed} />
        ) : (
          <Card padded>
            <div className="hidden sm:block">
              <Stepper steps={steps} />
            </div>
            <div className="sm:hidden">
              <Stepper steps={steps} orientation="vertical" />
            </div>
          </Card>
        )}
      </section>

      <div className="grid grid-cols-1 gap-6 md:gap-8 lg:grid-cols-3">
        <section
          aria-label="Sản phẩm"
          className="flex min-w-0 flex-col gap-4 lg:col-span-2"
        >
          <h2 className="text-lg font-semibold text-text-primary">
            Sản phẩm ({order.items.length})
          </h2>
          <Table
            columns={itemColumns(order, completed)}
            dataSource={order.items}
            rowKey="id"
            caption="Danh sách sản phẩm của đơn hàng"
          />
          <Descriptions items={amounts} column={1} />
        </section>

        <div className="min-w-0">
          <Descriptions
            title="Thông tin đơn hàng"
            items={recipient}
            column={1}
          />
        </div>
      </div>

      <OrderDetailTabs
        initialTab={tab}
        undoCount={undos.status === "ok" ? listed.length : undefined}
        timeline={timeline}
        returns={
          <UndoSection
            orderId={order.id}
            method={order.paymentMethod}
            list={undos}
            disputes={disputes}
            disputesFailed={disputesFailed}
          />
        }
      />
    </div>
  );
}

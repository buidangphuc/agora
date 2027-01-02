import { formatMoney } from "@/features/seller/domain/amounts";
import React from "react";

import { formatPrice } from "@/components/ui/format";
import { formatNumericDate } from "@/domain/dateTime";
import { getImageUrl } from "@/domain/media";
import type {
  TrackingResult,
  ViewOrder,
  ViewOrderItem,
} from "@/lib/gateway/orders";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Card, CardContent } from "@fe-platform/ui/adapters/Card";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Image } from "@fe-platform/ui/adapters/Image";
import { PriceTag } from "@fe-platform/ui/adapters/PriceTag";
import { Statistic } from "@fe-platform/ui/adapters/Statistic";
import { Stepper } from "@fe-platform/ui/adapters/Stepper";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";
import { Tabs } from "@fe-platform/ui/adapters/Tabs";
import { Tag } from "@fe-platform/ui/adapters/Tag";
import { Timeline } from "@fe-platform/ui/adapters/Timeline";
import { ShipByLabel } from "./ShipByLabel";
import { OrderStatusTag } from "./StatusTag";
import {
  fulfilmentSteps,
  getPaymentMethodText,
  orderTexts,
  parcelTexts,
} from "./domain/fulfilment";
import { isCancelled } from "./domain/orderStatus";

const itemColumns: TableColumn<ViewOrderItem>[] = [
  {
    key: "product",
    title: "Sản phẩm",
    render: (it) => (
      <div className="flex min-w-56 items-center gap-3">
        <div className="w-12 shrink-0">
          <Image
            src={it.imageUrl ? getImageUrl(it.imageUrl) : ""}
            alt={it.title}
            aspect="square"
            radius="lg"
          />
        </div>
        <div className="space-y-1">
          <span className="line-clamp-2 font-medium">{it.title}</span>
          {it.bundleId ? <Tag color="success">Combo</Tag> : null}
          {it.bundleDiscount > 0 ? (
            <div className="text-xs text-text-secondary">
              Giảm giá combo: -{formatPrice(it.bundleDiscount)}
            </div>
          ) : null}
        </div>
      </div>
    ),
  },
  { key: "variant", title: "Phân loại", render: (it) => it.variantName || "—" },
  { key: "qty", title: "SL", align: "center", render: (it) => it.quantity },
  {
    key: "unit",
    title: "Đơn giá",
    align: "right",
    render: (it) => <PriceTag price={it.unitPrice} size="sm" />,
  },
  {
    key: "line",
    title: "Thành tiền",
    align: "right",
    render: (it) => (
      <PriceTag
        price={it.unitPrice * it.quantity - it.bundleDiscount}
        size="md"
      />
    ),
  },
];

function ItemsPanel({ order }: { order: ViewOrder }) {
  return (
    <div className="space-y-4">
      <Table
        caption="Hàng hoá trong đơn"
        columns={itemColumns}
        dataSource={order.items}
        rowKey="id"
      />
      <Descriptions
        column={2}
        items={[
          {
            key: "subtotal",
            label: "Tiền hàng",
            children: <PriceTag price={order.itemsSubtotal} size="sm" />,
          },
          {
            key: "ship",
            label: "Phí vận chuyển",
            children: <PriceTag price={order.shippingFee} size="sm" />,
          },
          ...(order.discountAmount > 0
            ? [
                {
                  key: "discount",
                  label: order.voucherCode
                    ? `Giảm giá (${order.voucherCode})`
                    : "Giảm giá",
                  children: <PriceTag price={order.discountAmount} size="sm" />,
                },
              ]
            : []),
          ...(order.xuAmount > 0
            ? [
                {
                  key: "value",
                  label: "Giá trị đơn hàng",
                  children: <PriceTag price={order.orderValue} size="md" />,
                },
                {
                  key: "buyer",
                  label: "Người mua trả",
                  children: <PriceTag price={order.totalAmount} size="sm" />,
                },
                {
                  key: "xu",
                  label: "Agora trả bằng xu",
                  children: <PriceTag price={order.xuAmount} size="sm" />,
                },
              ]
            : [
                {
                  key: "total",
                  label: "Tổng thanh toán",
                  children: <PriceTag price={order.totalAmount} size="md" />,
                },
              ]),
          ...(order.directRefundedAmount
            ? [
                {
                  key: "directRefund",
                  label: "Đã chấp nhận hoàn thiện chí",
                  children: formatMoney(order.directRefundedAmount),
                },
              ]
            : []),
        ]}
      />
    </div>
  );
}

function ShipmentPanel({
  tracking,
  awaitsParcel,
}: {
  tracking: TrackingResult | null;
  awaitsParcel: boolean;
}) {
  if (tracking?.status === "unavailable") {
    return <Alert type="warning" description="Chưa tải được hành trình" />;
  }
  if (tracking?.status !== "ok") {
    return (
      <Empty
        description={
          tracking && awaitsParcel
            ? "Đang chờ tạo kiện"
            : "Chưa có thông tin vận chuyển"
        }
      />
    );
  }
  const parcel = parcelTexts(tracking.parcel);
  return (
    <div className="space-y-4">
      <Descriptions
        column={3}
        items={[
          {
            key: "carrier",
            label: "Đơn vị vận chuyển",
            children: parcel.carrier,
          },
          { key: "code", label: "Mã vận đơn", children: parcel.code },
          {
            key: "status",
            label: "Trạng thái",
            children: parcel.state,
          },
        ]}
      />
      <Timeline
        emptyText="Chưa có điểm theo dõi"
        items={parcel.steps.map((s, i, all) => ({
          ...s,
          key: `${i}-${s.time}`,
          current: i === all.length - 1,
          tone: i === all.length - 1 ? "primary" : "neutral",
        }))}
      />
    </div>
  );
}

/** Advanced Profile body of /seller/orders/[id]: everything inside is the packing slip. */
export function OrderDetailView({
  order,
  tracking,
  tab,
  tabHref,
  returnsPanel,
}: {
  order: ViewOrder;
  tracking?: TrackingResult | null;
  tab: "items" | "shipment" | "returns";
  tabHref: (tab: string) => string;
  /** The returns tab body (server-composed: the undos are read by the page). */
  returnsPanel?: React.ReactNode;
}) {
  const cancelled = isCancelled(order.status);
  const texts = orderTexts(order);
  return (
    <section
      data-testid="packing-slip"
      className="grid gap-6 lg:grid-cols-3 lg:items-start lg:gap-8"
    >
      <div className="min-w-0 space-y-6 lg:col-start-3 lg:row-start-1">
        <Statistic
          title="Trạng thái"
          value={<OrderStatusTag status={order.status} text={texts.state} />}
        />
        <Card>
          <CardContent>
            <Descriptions
              title={`Đơn hàng #${order.id.slice(0, 8)}`}
              column={1}
              items={[
                { key: "id", label: "Mã đơn", children: order.id },
                {
                  key: "created",
                  label: "Ngày tạo",
                  children: order.createdAt || "—",
                },
                {
                  key: "shipBy",
                  label: "Hạn gửi",
                  children: <ShipByLabel order={order} />,
                },
                {
                  key: "payment",
                  label: "Thanh toán",
                  children: getPaymentMethodText(order.paymentMethod),
                },
                {
                  key: "tracking",
                  label: "Mã vận đơn",
                  children: order.trackingNumber || "—",
                },
              ]}
            />
          </CardContent>
        </Card>
        <Card>
          <CardContent>
            <Descriptions
              title="Người nhận"
              column={1}
              items={[
                {
                  key: "name",
                  label: "Họ tên",
                  children: order.recipientName || "—",
                },
                {
                  key: "phone",
                  label: "Số điện thoại",
                  children: order.phone || "—",
                },
                {
                  key: "address",
                  label: "Địa chỉ giao hàng",
                  children: order.addressFull || "—",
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
                ...(order.estimatedDeliveryAt && !cancelled
                  ? [
                      {
                        key: "eta",
                        label: "Dự kiến giao",
                        children: formatNumericDate(order.estimatedDeliveryAt),
                      },
                    ]
                  : []),
              ]}
            />
          </CardContent>
        </Card>
      </div>

      <div className="min-w-0 space-y-6 lg:col-span-2 lg:col-start-1 lg:row-start-1">
        {order.paidAt && order.directRefundedAmount ? (
          <Alert
            type="warning"
            description={`Bạn hoặc Agora đã chấp nhận hoàn ${formatMoney(order.directRefundedAmount)} cho đơn này. Kiểm tra trước khi gửi hàng.`}
          />
        ) : null}
        {cancelled ? (
          <Alert type="info" description={texts.cancelNote} />
        ) : (
          <Card>
            <CardContent>
              <Stepper steps={fulfilmentSteps(order)} />
            </CardContent>
          </Card>
        )}

        <Card>
          <CardContent>
            <div className="space-y-6">
              <div data-print-hidden>
                <Tabs
                  activeId={tab}
                  hrefFor={tabHref}
                  items={[
                    {
                      id: "items",
                      label: "Hàng hoá",
                      badge: order.items.length,
                    },
                    { id: "shipment", label: "Vận chuyển" },
                    { id: "returns", label: "Trả hàng / Hoàn tiền" },
                  ]}
                />
              </div>
              {tab === "shipment" ? (
                <ShipmentPanel
                  tracking={tracking ?? null}
                  awaitsParcel={texts.awaitsParcel}
                />
              ) : tab === "returns" ? (
                <div data-print-hidden>{returnsPanel}</div>
              ) : (
                <ItemsPanel order={order} />
              )}
            </div>
          </CardContent>
        </Card>
      </div>
    </section>
  );
}

import type { ViewOrder } from "@/lib/gateway/orders";
import { orderStateText } from "@fe-platform/contract/views/orders";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PriceTag } from "@fe-platform/ui/adapters/PriceTag";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";
import { OrderSelectCheckbox } from "./BulkShipSelection";
import { ShipByLabel } from "./ShipByLabel";
import { ShipOrderButton } from "./ShipOrderButton";
import { OrderStatusTag } from "./StatusTag";
import { awaitsShipment, isToShip } from "./domain/orderStatus";

function itemsSummary(o: ViewOrder): string {
  const first = o.items[0]?.title ?? "";
  if (o.items.length <= 1) return first;
  return `${first} +${o.items.length - 1} sản phẩm khác`;
}

const columns: TableColumn<ViewOrder>[] = [
  {
    key: "select",
    title: "Chọn",
    render: (o) =>
      isToShip(o) ? <OrderSelectCheckbox orderId={o.id} /> : null,
  },
  {
    key: "id",
    title: "Mã đơn",
    sticky: true,
    render: (o) => (
      <div>
        <span className="font-medium text-text-primary">
          <Link href={`/seller/orders/${o.id}`} variant="subtle">
            #{o.id.slice(0, 8)}
          </Link>
        </span>
        <p className="text-xs text-text-secondary">{o.createdAt}</p>
        {awaitsShipment(o) && (
          <p className="text-xs text-text-secondary">
            Hạn gửi: <ShipByLabel order={o} />
          </p>
        )}
      </div>
    ),
  },
  {
    key: "total",
    title: "Tổng tiền",
    render: (o) => <PriceTag price={o.orderValue} size="md" />,
  },
  {
    key: "status",
    title: "Trạng thái",
    render: (o) => (
      <OrderStatusTag status={o.status} text={orderStateText(o)} />
    ),
  },
  {
    key: "buyer",
    title: "Người nhận",
    render: (o) => (
      <div>
        <p>{o.recipientName}</p>
        <p className="text-xs text-text-secondary">{o.phone}</p>
      </div>
    ),
  },
  {
    key: "items",
    title: "Sản phẩm",
    render: (o) => (
      <span className="line-clamp-2 min-w-24">{itemsSummary(o)}</span>
    ),
  },
  {
    key: "actions",
    title: "Thao tác",
    action: true,
    align: "right",
    render: (o) => (
      <div className="ml-auto flex flex-col items-end gap-2 md:w-36">
        <Link href={`/seller/orders/${o.id}`} variant="ghost" size="xs">
          Chi tiết
        </Link>
        {isToShip(o) && <ShipOrderButton orderId={o.id} />}
      </div>
    ),
  },
];

/** Order Table List: server-rendered; ShipOrderButton and the checkbox cells are client islands. */
export function SellerOrdersTable({ orders }: { orders: ViewOrder[] }) {
  return (
    <Table
      caption="Danh sách đơn hàng"
      columns={columns}
      dataSource={orders}
      rowKey="id"
      stack
    />
  );
}

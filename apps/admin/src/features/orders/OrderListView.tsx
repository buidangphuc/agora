import { getPaymentMethodText, orderStatusText } from "@/domain/labels";
import { formatMoney } from "@fe-platform/ui";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Table } from "@fe-platform/ui/adapters/Table";

import { formatVnMinutes } from "@/domain/dateTime";
import type { StaffOrderRow } from "@/lib/gateway/orders";

import { FilterForm } from "./FilterForm";
import {
  type FilterParams,
  type OrderFilterError,
  listHref,
  orderHref,
} from "./domain/orderFilters";

const PATH = "/admin/orders";

const ERROR_TEXT: Record<OrderFilterError | "unavailable", string> = {
  date: "Ngày không hợp lệ. Vui lòng chọn lại.",
  period: "Ngày kết thúc phải sau hoặc trùng ngày bắt đầu.",
  status: "Trạng thái không hợp lệ.",
  unavailable: "Không tải được danh sách đơn hàng. Vui lòng thử lại sau.",
};

export function OrderListView({
  rows,
  nextCursor,
  cursor,
  params,
  error,
}: {
  rows: StaffOrderRow[];
  nextCursor: string;
  cursor: string;
  params: FilterParams;
  error?: OrderFilterError | "unavailable";
}) {
  return (
    <div className="mx-auto max-w-6xl space-y-4 p-6">
      <PageHeader app="work" title="Đơn hàng" />
      <FilterForm action={PATH} params={params} full />
      {error ? (
        <p role="alert" className="text-sm text-text-primary">
          {ERROR_TEXT[error]}
        </p>
      ) : (
        <Card>
          <Table<StaffOrderRow>
            caption="Danh sách đơn hàng"
            dataSource={rows}
            rowKey="id"
            emptyText="Không có đơn hàng nào"
            columns={[
              {
                key: "id",
                title: "Mã đơn",
                render: (o) => <Link href={orderHref(o.id)}>{o.id}</Link>,
              },
              {
                key: "status",
                title: "Trạng thái",
                render: (o) => orderStatusText(o.status),
              },
              {
                key: "total",
                title: "Tổng tiền",
                align: "right",
                render: (o) => formatMoney(o.totalAmount),
              },
              {
                key: "payment",
                title: "Thanh toán",
                hideBelow: "md",
                render: (o) => getPaymentMethodText(o.paymentMethod),
              },
              {
                key: "items",
                title: "Số món",
                hideBelow: "sm",
                align: "right",
                render: (o) => o.itemCount,
              },
              {
                key: "parties",
                title: "Người mua / người bán",
                hideBelow: "md",
                render: (o) => (
                  <span className="font-mono text-xs">
                    {o.buyerId} / {o.sellerId}
                  </span>
                ),
              },
              {
                key: "created",
                title: "Đặt lúc",
                hideBelow: "sm",
                render: (o) => formatVnMinutes(o.createdAt),
              },
            ]}
          />
        </Card>
      )}
      {cursor || nextCursor ? (
        <div className="flex flex-wrap gap-3">
          {cursor ? (
            <Link href={listHref(PATH, params)} variant="outline" size="sm">
              Trang đầu
            </Link>
          ) : null}
          {nextCursor ? (
            <Link
              href={listHref(PATH, params, nextCursor)}
              variant="outline"
              size="sm"
            >
              Trang sau
            </Link>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}

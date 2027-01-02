import type { Trail } from "@/domain/cursorTrail";
import { formatMoney } from "@fe-platform/ui";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { formatVnMinutes } from "@/domain/dateTime";
import { orderHref } from "@/features/orders/domain/orderFilters";
import { ReadFailure } from "@/features/undos/ReadFailure";
import type {
  AdjustmentRow,
  ListAdjustmentsResult,
} from "@/lib/gateway/adjustments";
import type { ListOpenItemsResult } from "@/lib/gateway/reconciliationItems";

import { OpenItemsTable } from "./OpenItemsTable";
import { correctedText, reasonText } from "./domain/adjustment";
import {
  ADJUSTMENTS_PATH,
  type AdjustmentParams,
  walletHref,
} from "./domain/financeParams";

export function AdjustmentsView({
  params,
  items,
  list,
  linkOrders,
  now,
  trail,
}: {
  params: AdjustmentParams;
  items: ListOpenItemsResult;
  list: ListAdjustmentsResult;
  linkOrders: boolean;
  now: number;
  trail?: Trail;
}) {
  const columns: TableColumn<AdjustmentRow>[] = [
    {
      key: "created",
      title: "Thời gian",
      render: (a) => formatVnMinutes(a.createdAt),
    },
    {
      key: "seller",
      title: "Người bán",
      render: (a) => <Link href={walletHref(a.sellerId)}>{a.sellerId}</Link>,
    },
    {
      key: "amount",
      title: "Số tiền",
      align: "right",
      render: (a) => (
        <span className="whitespace-nowrap tabular-nums">
          {formatMoney(a.amount)}
        </span>
      ),
    },
    { key: "reason", title: "Lý do", render: (a) => reasonText(a.reason) },
    {
      key: "corrected",
      title: "Sửa cho",
      render: (a) => <span className="break-all">{correctedText(a)}</span>,
    },
    {
      key: "order",
      title: "Đơn hàng",
      render: (a) =>
        !a.orderId ? (
          "—"
        ) : linkOrders ? (
          <Link href={orderHref(a.orderId)}>{a.orderId}</Link>
        ) : (
          a.orderId
        ),
    },
  ];
  return (
    <>
      <h2 className="text-lg font-semibold text-text-primary">
        Sai lệch cần điều chỉnh
      </h2>
      {items.status === "ok" ? (
        <>
          <Card>
            <OpenItemsTable
              rows={items.rows}
              balance={null}
              showSeller
              linkOrders={linkOrders}
              canAdjust
              now={now}
            />
          </Card>
          <Pagination
            prefix="items"
            label="Phân trang sai lệch"
            pathname={ADJUSTMENTS_PATH}
            params={{
              seller: params.seller || undefined,
              cursor: params.cursor || undefined,
              items: params.items || undefined,
              ...trail,
            }}
            nextCursor={items.nextCursor}
          />
        </>
      ) : (
        <ReadFailure text="Chưa tải được các sai lệch." />
      )}
      <h2 className="text-lg font-semibold text-text-primary">
        Các điều chỉnh đã ghi
      </h2>
      {list.status === "ok" ? (
        <>
          <Card>
            <Table<AdjustmentRow>
              caption="Các điều chỉnh đã ghi"
              columns={columns}
              dataSource={list.rows}
              rowKey="id"
              emptyText="Chưa có điều chỉnh nào."
            />
          </Card>
          <Pagination
            pathname={ADJUSTMENTS_PATH}
            params={{
              seller: params.seller || undefined,
              cursor: params.cursor || undefined,
              items: params.items || undefined,
              ...trail,
            }}
            nextCursor={list.nextCursor}
          />
        </>
      ) : (
        <ReadFailure text="Chưa tải được danh sách điều chỉnh." />
      )}
    </>
  );
}

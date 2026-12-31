import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Table } from "@fe-platform/ui/adapters/Table";

import { formatPrice } from "@/components/ui/format";
import { formatVnMinutes } from "@/domain/dateTime";
import type { StaffReturnRow } from "@/lib/gateway/orders";

import { CloseCashControl } from "./CloseCashControl";
import { FilterForm } from "./FilterForm";
import { ReturnControls } from "./ReturnControls";
import {
  RETURN_STATUS_TABS,
  listHref,
  orderHref,
  type parseReturnFilters,
} from "./domain/orderFilters";
import {
  canCloseCash,
  getReturnReasonText,
  getReturnStatusText,
  returnDecisions,
  staffCashText,
} from "./domain/orderRules";

const PATH = "/admin/returns";

export function ReturnQueueView({
  rows,
  nextCursor,
  filters,
  canDecide,
  linkOrder,
  error,
}: {
  rows: StaffReturnRow[];
  nextCursor: string;
  filters: ReturnType<typeof parseReturnFilters>;
  canDecide: boolean;
  linkOrder: boolean;
  error?: "unavailable";
}) {
  const { params, status, cursor } = filters;
  return (
    <div className="mx-auto max-w-6xl space-y-4 p-6">
      <h1 className="text-2xl font-bold text-text-primary">Trả hàng</h1>
      <nav
        aria-label="Trạng thái trả hàng"
        className="flex flex-wrap gap-3 text-sm"
      >
        {RETURN_STATUS_TABS.map((t) => (
          <Link
            key={t.value}
            href={listHref(PATH, { ...params, status: t.value })}
            variant="secondary"
            size="sm"
            aria-current={t.value === status ? "true" : undefined}
          >
            {t.label}
          </Link>
        ))}
      </nav>
      <FilterForm action={PATH} params={params} />
      {error ? (
        <p role="alert" className="text-sm text-text-primary">
          Không tải được hàng chờ trả hàng. Vui lòng thử lại sau.
        </p>
      ) : (
        <Card>
          <Table<StaffReturnRow>
            caption="Hàng chờ trả hàng"
            dataSource={rows}
            rowKey="id"
            emptyText="Không có yêu cầu trả hàng nào"
            columns={[
              {
                key: "order",
                title: "Đơn hàng",
                render: (r) =>
                  linkOrder ? (
                    <Link href={orderHref(r.orderId)}>{r.orderId}</Link>
                  ) : (
                    <span className="font-mono">{r.orderId}</span>
                  ),
              },
              {
                key: "status",
                title: "Trạng thái",
                render: (r) => {
                  const cash = staffCashText(r.moneyState, r.cashPart);
                  return (
                    <>
                      {getReturnStatusText(r.status)}
                      {cash ? (
                        <span className="block text-text-secondary">
                          {cash}
                        </span>
                      ) : null}
                    </>
                  );
                },
              },
              {
                key: "reason",
                title: "Lý do",
                render: (r) => getReturnReasonText(r),
              },
              {
                key: "amount",
                title: "Số tiền",
                align: "right",
                render: (r) => formatPrice(r.refundAmount),
              },
              {
                key: "payment",
                title: "Thanh toán",
                hideBelow: "md",
                render: (r) => (r.paidOnline ? "Trực tuyến" : "Khi nhận hàng"),
              },
              {
                key: "created",
                title: "Gửi lúc",
                hideBelow: "sm",
                render: (r) => formatVnMinutes(r.createdAt),
              },
              ...(canDecide
                ? [
                    {
                      key: "actions",
                      title: "Thao tác",
                      render: (r: StaffReturnRow) => (
                        <>
                          <ReturnControls
                            returnId={r.id}
                            decisions={returnDecisions(r.status)}
                          />
                          {canCloseCash(r.moneyState) ? (
                            <CloseCashControl returnId={r.id} />
                          ) : null}
                        </>
                      ),
                    },
                  ]
                : []),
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

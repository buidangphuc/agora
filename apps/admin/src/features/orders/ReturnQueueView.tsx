import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Table } from "@fe-platform/ui/adapters/Table";

import { formatDateTime } from "@/domain/dateTime";
import type { StaffReturnRow } from "@/lib/gateway/orders";

import { AmountCell } from "@/features/undos/AmountCell";
import { ClaimCell } from "@/features/undos/ClaimCell";
import {
  UndoControls,
  type UndoRights,
  offeredActions,
} from "@/features/undos/UndoControls";
import { UndoStatus } from "@/features/undos/UndoStatus";

import { FilterForm } from "./FilterForm";
import { OrderRef } from "./OrderRef";
import {
  RETURN_STATUS_TABS,
  listHref,
  type parseReturnFilters,
} from "./domain/orderFilters";
import { returnPaymentText, returnReasonText } from "./domain/orderRules";

const PATH = "/admin/returns";

export function ReturnQueueView({
  rows,
  nextCursor,
  filters,
  canDecide,
  canRetry,
  linkOrder,
  error,
}: UndoRights & {
  rows: StaffReturnRow[];
  nextCursor: string;
  filters: ReturnType<typeof parseReturnFilters>;
  linkOrder: boolean;
  error?: "unavailable";
}) {
  const { params, status, cursor } = filters;
  return (
    <div className="mx-auto max-w-6xl space-y-4 p-6">
      <h1 className="text-2xl font-bold text-text-primary">Yêu cầu trả hàng</h1>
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
                render: (r) => <OrderRef id={r.orderId} link={linkOrder} />,
              },
              {
                key: "claim",
                title: "Yêu cầu",
                render: (r) => <ClaimCell undo={r.undo} />,
              },
              {
                key: "status",
                title: "Trạng thái",
                render: (r) => <UndoStatus undo={r.undo} />,
              },
              {
                key: "reason",
                title: "Lý do",
                render: (r) => (
                  <div className="flex flex-col items-start gap-1">
                    <span>{returnReasonText(r.undo)}</span>
                    {r.undo.returnNote ? (
                      <span className="break-words text-text-secondary">
                        {r.undo.returnNote}
                      </span>
                    ) : null}
                  </div>
                ),
              },
              {
                key: "amount",
                title: "Số tiền",
                align: "right",
                render: (r) => <AmountCell undo={r.undo} />,
              },
              {
                key: "payment",
                title: "Thanh toán",
                hideBelow: "md",
                render: (r) => returnPaymentText(r.undo),
              },
              {
                key: "created",
                title: "Gửi lúc",
                hideBelow: "sm",
                render: (r) =>
                  r.undo.openedAt ? formatDateTime(r.undo.openedAt) : "",
              },
              ...(canDecide || canRetry
                ? [
                    {
                      key: "actions",
                      title: "Thao tác",
                      render: (r: StaffReturnRow) => (
                        <UndoControls
                          undo={r.undo}
                          actions={offeredActions(r.undo, {
                            canDecide,
                            canRetry,
                          })}
                        />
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

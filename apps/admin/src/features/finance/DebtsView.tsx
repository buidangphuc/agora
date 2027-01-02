import type { Trail } from "@/domain/cursorTrail";
import { formatMoney } from "@fe-platform/ui";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { formatVnMinutes } from "@/domain/dateTime";
import { payoutsHref } from "@/features/admin/domain/payoutParams";
import { orderHref } from "@/features/orders/domain/orderFilters";
import { ReadFailure } from "@/features/undos/ReadFailure";
import { ageText } from "@/features/undos/domain/queues";
import type { DebtRow, ListDebtsResult } from "@/lib/gateway/debts";

import { AdjustmentButton } from "./AdjustmentDesk";
import { debtCauseText } from "./domain/adjustment";
import { DEBTS_PATH, walletHref } from "./domain/financeParams";

const WAIT = "Hãy xử lý yêu cầu rút tiền trước khi xóa nợ.";

export function DebtsView({
  list,
  linkOrders,
  linkPayouts,
  canAdjust,
  now,
  cursor = "",
  trail,
}: {
  list: ListDebtsResult;
  linkOrders: boolean;
  linkPayouts: boolean;
  canAdjust: boolean;
  now: number;
  cursor?: string;
  trail?: Trail;
}) {
  if (list.status !== "ok") {
    return <ReadFailure text="Chưa tải được danh sách nợ." />;
  }
  const columns: TableColumn<DebtRow>[] = [
    {
      key: "seller",
      title: "Người bán",
      render: (d) => <Link href={walletHref(d.sellerId)}>{d.sellerId}</Link>,
    },
    {
      key: "amount",
      title: "Đang nợ",
      render: (d) => (
        <div>
          <span className="tabular-nums">{formatMoney(d.amount)}</span>
          {d.openPayouts > 0 ? (
            <div className="text-xs text-text-secondary">
              <p>
                Có yêu cầu rút tiền chưa xong ({formatMoney(d.openPayouts)})
              </p>
              {linkPayouts ? (
                <p className="flex gap-2">
                  <Link href={payoutsHref("PENDING")}>Chờ duyệt</Link>
                  <Link href={payoutsHref("PROCESSING")}>Cần chuyển tiền</Link>
                </p>
              ) : null}
            </div>
          ) : null}
        </div>
      ),
    },
    {
      key: "peak",
      title: "Cao nhất",
      render: (d) => formatMoney(d.peak),
    },
    {
      key: "cause",
      title: "Nguyên nhân",
      render: (d) => (
        <div>
          <span>{debtCauseText(d.cause)}</span>
          {d.orderId ? (
            <span className="block break-all text-xs">
              {linkOrders ? (
                <Link href={orderHref(d.orderId)}>{d.orderId}</Link>
              ) : (
                d.orderId
              )}
            </span>
          ) : null}
        </div>
      ),
    },
    {
      key: "since",
      title: "Từ",
      render: (d) =>
        `${formatVnMinutes(d.openedAt)} (${ageText(d.openedAt, now)})`,
    },
    ...(canAdjust
      ? [
          {
            key: "act",
            title: "Thao tác",
            action: true,
            render: (d: DebtRow) => {
              const target = {
                sellerId: d.sellerId,
                debt: d.amount,
                balance: -d.amount,
              };
              const waits = d.openPayouts > 0;
              return (
                <div className="flex flex-col items-start gap-1">
                  <AdjustmentButton target={{ kind: "repaid", ...target }}>
                    Ghi nhận trả nợ
                  </AdjustmentButton>
                  <AdjustmentButton
                    target={{ kind: "written_off", ...target }}
                    disabled={waits}
                    describedBy={waits ? `wait-${d.id}` : undefined}
                  >
                    Xóa nợ
                  </AdjustmentButton>
                  {waits ? (
                    <p
                      id={`wait-${d.id}`}
                      className="text-xs text-text-secondary"
                    >
                      {WAIT}
                    </p>
                  ) : null}
                </div>
              );
            },
          },
        ]
      : []),
  ];
  return (
    <>
      <Card>
        <Table<DebtRow>
          caption="Nợ của người bán"
          columns={columns}
          dataSource={list.rows}
          rowKey="id"
          emptyText="Không có người bán nào đang nợ."
        />
      </Card>
      <Pagination
        pathname={DEBTS_PATH}
        params={{ cursor, ...trail }}
        nextCursor={list.nextCursor}
      />
    </>
  );
}

import { formatVnMinutes } from "@/domain/dateTime";
import { formatMoney } from "@/features/finance/domain/amounts";
import type { ProviderRefundRow } from "@/lib/gateway/providerRefunds";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { PayoutTabs } from "./PayoutTabs";
import { RefundRowControls } from "./RefundRowControls";
import {
  REFUND_FILTERS,
  type RefundFilter,
  refundFailureText,
  refundNeedsDecision,
  refundReasonText,
  refundStatusText,
  refundsHref,
} from "./domain/refundParams";

const ACTIONS: TableColumn<ProviderRefundRow> = {
  key: "actions",
  title: "Thao tác",
  render: (r) =>
    refundNeedsDecision(r.status) ? <RefundRowControls refund={r} /> : null,
};

const columns: TableColumn<ProviderRefundRow>[] = [
  {
    key: "amount",
    title: "Số tiền",
    align: "right",
    render: (r) => (
      <span className="whitespace-nowrap font-semibold tabular-nums">
        {formatMoney(r.amount)}
      </span>
    ),
  },
  {
    key: "reason",
    title: "Lý do",
    render: (r) => refundReasonText(r.unmatchedReason),
  },
  {
    key: "order",
    title: "Đơn hàng",
    render: (r) => (
      <span className="font-mono text-sm text-text-secondary">
        {r.orderId || "—"}
      </span>
    ),
  },
  {
    key: "txn",
    title: "Mã giao dịch",
    render: (r) => (
      <span className="break-all font-mono text-sm text-text-secondary">
        {r.providerTxnId}
      </span>
    ),
  },
  {
    key: "status",
    title: "Trạng thái",
    render: (r) => (
      <div>
        <p>{refundStatusText(r.status, r.paidByHand)}</p>
        {r.lastError ? (
          <p className="text-xs text-text-secondary">
            {refundFailureText(r.lastError, r.tries)}
          </p>
        ) : null}
        {r.bankReference ? (
          <p className="break-all text-xs text-text-secondary">
            Mã giao dịch ngân hàng: {r.bankReference}
          </p>
        ) : null}
        {r.note ? (
          <p className="text-xs text-text-secondary">{r.note}</p>
        ) : null}
      </div>
    ),
  },
  {
    key: "created",
    title: "Ngày tạo",
    render: (r) => (
      <span className="whitespace-nowrap text-sm text-text-secondary">
        {formatVnMinutes(r.createdAt)}
      </span>
    ),
  },
];

export function RefundsView({
  rows,
  nextCursor,
  filter,
  order = "",
  error,
  canDecide,
  canPayouts,
}: {
  rows: ProviderRefundRow[];
  nextCursor: string;
  filter: RefundFilter;
  order?: string;
  error?: string;
  canDecide: boolean;
  canPayouts: boolean;
}) {
  return (
    <div className="mx-auto max-w-6xl space-y-4 p-6">
      <PageHeader app="work" title="Hoàn tiền" />
      <PayoutTabs
        current="refunds"
        open={{ payouts: canPayouts, refunds: true }}
      />
      <nav aria-label="Lọc khoản hoàn tiền" className="flex gap-3 text-sm">
        {REFUND_FILTERS.map((f) => (
          <Link
            key={f.name}
            href={refundsHref(f.name)}
            variant="secondary"
            size="sm"
            aria-current={!order && f.name === filter ? "true" : undefined}
          >
            {f.label}
          </Link>
        ))}
      </nav>
      {order ? (
        <p className="flex items-center gap-3 text-sm text-text-secondary">
          <span className="break-all">{`Đơn hàng: ${order}`}</span>
          <Link href={refundsHref("failed")} variant="secondary" size="sm">
            Bỏ lọc đơn hàng
          </Link>
        </p>
      ) : null}
      {error ? (
        <p role="alert" className="text-sm text-text-secondary">
          {error}
        </p>
      ) : (
        <Card>
          <Table<ProviderRefundRow>
            caption="Khoản hoàn tiền"
            columns={canDecide ? [...columns, ACTIONS] : columns}
            dataSource={rows}
            rowKey="id"
            emptyText="Không có khoản hoàn tiền nào."
          />
        </Card>
      )}
      {nextCursor ? (
        <div className="flex justify-end">
          <Link
            href={refundsHref(filter, nextCursor, order)}
            variant="secondary"
            size="sm"
            fullWidth="mobile"
          >
            Trang sau
          </Link>
        </div>
      ) : null}
    </div>
  );
}

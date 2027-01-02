import type { Trail } from "@/domain/cursorTrail";
import { formatVnMinutes } from "@/domain/dateTime";
import { refundMeaning } from "@/domain/statusMeaning";
import { formatMoney } from "@/features/finance/domain/amounts";
import { ReadFailure } from "@/features/undos/ReadFailure";
import type { ProviderRefundRow } from "@/lib/gateway/providerRefunds";
import { Card } from "@fe-platform/ui/adapters/Card";
import { FilterBar } from "@fe-platform/ui/adapters/FilterBar";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { StatusTag } from "@fe-platform/ui/adapters/StatusTag";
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
        <StatusTag meaning={refundMeaning(r.status)}>
          {refundStatusText(r.status, r.paidByHand)}
        </StatusTag>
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
  cursor = "",
  trail,
  filter,
  order = "",
  error,
  canDecide,
  canPayouts,
}: {
  rows: ProviderRefundRow[];
  nextCursor: string;
  cursor?: string;
  trail?: Trail;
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
      <FilterBar
        label="Lọc khoản hoàn tiền"
        filters={REFUND_FILTERS.map((f) => ({ id: f.name, label: f.label }))}
        current={order ? "" : filter}
        hrefFor={(id) => refundsHref(id as RefundFilter)}
      />
      {order ? (
        <p className="flex items-center gap-3 text-sm text-text-secondary">
          <span className="break-all">{`Đơn hàng: ${order}`}</span>
          <Link href={refundsHref("failed")} variant="secondary" size="sm">
            Bỏ lọc đơn hàng
          </Link>
        </p>
      ) : null}
      {error ? (
        <ReadFailure text={error} />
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
      <Pagination
        pathname="/admin/payouts/refunds"
        params={{
          ...(order ? { order } : { filter }),
          cursor,
          ...trail,
        }}
        nextCursor={nextCursor}
      />
    </div>
  );
}

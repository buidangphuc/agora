import { formatPrice } from "@/components/ui/format";
import { formatVnMinutes } from "@/domain/dateTime";
import type { PayoutRow } from "@/lib/gateway/payouts";
import { Badge } from "@fe-platform/ui/adapters/Badge";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { PayoutRowControls } from "./PayoutRowControls";
import { PayoutTabs } from "./PayoutTabs";
import {
  PAYOUT_FILTERS,
  type PayoutFilter,
  maskAccountNumber,
  payoutBankName,
  payoutsHref,
} from "./domain/payoutParams";

const percent = new Intl.NumberFormat("vi-VN", { maximumFractionDigits: 1 });

function formatBalance(balance: number): string {
  return balance < 0 ? `-${formatPrice(-balance)}` : formatPrice(balance);
}

const ACTIONS: TableColumn<PayoutRow> = {
  key: "actions",
  title: "Thao tác",
  render: (p) => <PayoutRowControls payout={p} />,
};

const columnsFor = (
  status: PayoutFilter,
  linkUsers: boolean,
  linkWallets: boolean,
  canDecide: boolean,
): TableColumn<PayoutRow>[] => [
  {
    key: "seller",
    title: "Người bán",
    render: (p) => (
      <span className="flex flex-col items-start gap-1">
        <span className="whitespace-nowrap font-mono text-sm text-text-secondary">
          {linkWallets ? (
            <Link
              href={`/admin/wallets?seller=${encodeURIComponent(p.sellerId)}`}
              variant="secondary"
              size="xs"
            >
              {p.sellerId}
            </Link>
          ) : (
            p.sellerId
          )}
        </span>
        {p.sellerBanned ? (
          <Badge variant="danger">Người bán bị khoá</Badge>
        ) : null}
      </span>
    ),
  },
  {
    key: "amount",
    title: "Số tiền",
    align: "right",
    render: (p) => (
      <span className="whitespace-nowrap font-semibold tabular-nums">
        {formatPrice(p.amount)}
      </span>
    ),
  },
  {
    key: "bank",
    title: "Ngân hàng",
    render: (p) => payoutBankName(p.bankCode),
  },
  { key: "name", title: "Chủ tài khoản", dataIndex: "accountName" },
  {
    key: "number",
    title: "Số tài khoản",
    render: (p) =>
      status === "PENDING"
        ? maskAccountNumber(p.accountNumber)
        : p.accountNumber,
  },
  {
    key: "created",
    title: "Ngày yêu cầu",
    render: (p) => (
      <span className="whitespace-nowrap text-sm text-text-secondary">
        {formatVnMinutes(p.createdAt)}
      </span>
    ),
  },
  {
    key: "balance",
    title: "Số dư người bán",
    align: "right",
    render: (p) => (
      <span className="whitespace-nowrap tabular-nums">
        {formatBalance(p.sellerBalance)}
      </span>
    ),
  },
  {
    key: "xu",
    title: "Thu từ xu (30 ngày)",
    align: "right",
    render: (p) => (
      <span className="flex flex-col items-end gap-1 whitespace-nowrap tabular-nums">
        <span>
          {formatPrice(p.xuIncome)} ({percent.format(p.xuSharePercent)}%)
        </span>
        {p.needsReview && !linkUsers ? <span>Cần kiểm tra</span> : null}
        {p.needsReview && linkUsers ? (
          <Link
            href={`/admin/users?query=${encodeURIComponent(p.sellerId)}`}
            variant="secondary"
            size="xs"
          >
            Cần kiểm tra
          </Link>
        ) : null}
      </span>
    ),
  },
  ...(status === "PENDING" && canDecide ? [ACTIONS] : []),
];

export function PayoutsView({
  rows,
  nextCursor,
  status,
  error,
  linkUsers,
  linkWallets,
  canDecide,
  canRefunds,
}: {
  rows: PayoutRow[];
  nextCursor: string;
  status: PayoutFilter;
  error?: string;
  linkUsers: boolean;
  linkWallets: boolean;
  canDecide: boolean;
  canRefunds: boolean;
}) {
  return (
    <div className="mx-auto max-w-6xl space-y-4 p-6">
      <h1 className="text-2xl font-bold text-text-primary">Yêu cầu rút tiền</h1>
      <PayoutTabs
        current="payouts"
        open={{ payouts: true, refunds: canRefunds }}
      />
      <nav aria-label="Lọc yêu cầu rút tiền" className="flex gap-3 text-sm">
        {PAYOUT_FILTERS.map((f) => (
          <Link
            key={f.status}
            href={payoutsHref(f.status)}
            variant="secondary"
            size="sm"
            aria-current={f.status === status ? "true" : undefined}
          >
            {f.label}
          </Link>
        ))}
      </nav>
      {error ? (
        <p role="alert" className="text-sm text-text-secondary">
          {error}
        </p>
      ) : (
        <Card>
          <Table<PayoutRow>
            caption="Yêu cầu rút tiền"
            columns={columnsFor(status, linkUsers, linkWallets, canDecide)}
            dataSource={rows}
            rowKey="id"
            emptyText="Không có yêu cầu rút tiền nào."
          />
        </Card>
      )}
      {nextCursor ? (
        <div className="flex justify-end">
          <Link
            href={payoutsHref(status, nextCursor)}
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

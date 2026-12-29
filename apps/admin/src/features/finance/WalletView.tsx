import {
  ledgerStatusLabel,
  ledgerTypeLabel,
} from "@fe-platform/contract/views/ledger-labels";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Statistic } from "@fe-platform/ui/adapters/Statistic";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { formatPrice } from "@/components/ui/format";
import { formatVnMinutes } from "@/domain/dateTime";
import type {
  LedgerRow,
  SellerBalanceResult,
  SellerLedgerResult,
} from "@/lib/gateway/wallets";

import { walletHref } from "./domain/financeParams";

const money = (amount: number) =>
  amount < 0 ? `-${formatPrice(-amount)}` : formatPrice(amount);

const columns: TableColumn<LedgerRow>[] = [
  { key: "type", title: "Loại", render: (e) => ledgerTypeLabel(e.type) },
  {
    key: "amount",
    title: "Số tiền",
    align: "right",
    render: (e) => (
      <span className="whitespace-nowrap tabular-nums">{money(e.amount)}</span>
    ),
  },
  {
    key: "status",
    title: "Trạng thái",
    render: (e) => ledgerStatusLabel(e.status),
  },
  {
    key: "reference",
    title: "Tham chiếu",
    render: (e) => (
      <span className="break-all font-mono text-sm text-text-secondary">
        {e.referenceId || "—"}
      </span>
    ),
  },
  {
    key: "created",
    title: "Thời gian",
    render: (e) => (
      <span className="whitespace-nowrap text-sm text-text-secondary">
        {formatVnMinutes(e.createdAt)}
      </span>
    ),
  },
];

const Failed = ({ children }: { children: string }) => (
  <p role="alert" className="text-sm text-text-secondary">
    {children}
  </p>
);

export function WalletView({
  seller,
  balance,
  ledger,
}: {
  seller: string;
  balance: SellerBalanceResult;
  ledger: SellerLedgerResult;
}) {
  return (
    <div className="space-y-4">
      {balance.status === "ok" ? (
        <Card>
          <div className="grid grid-cols-1 gap-4 p-4 sm:grid-cols-3">
            <Statistic title="Số dư" value={money(balance.balance)} />
            <Statistic title="Có thể rút" value={money(balance.withdrawable)} />
            <Statistic title="Đang giữ" value={money(balance.held)} />
          </div>
        </Card>
      ) : (
        <Failed>Không tải được số dư. Vui lòng thử lại sau.</Failed>
      )}
      {ledger.status === "ok" ? (
        <>
          <Card>
            <Table<LedgerRow>
              caption="Lịch sử giao dịch"
              columns={columns}
              dataSource={ledger.rows}
              rowKey="id"
              emptyText="Chưa có giao dịch nào."
            />
          </Card>
          {ledger.nextCursor ? (
            <div className="flex justify-end">
              <Link
                href={walletHref(seller, ledger.nextCursor)}
                variant="secondary"
                size="sm"
                fullWidth="mobile"
              >
                Trang sau
              </Link>
            </div>
          ) : null}
        </>
      ) : (
        <Failed>Không tải được lịch sử giao dịch. Vui lòng thử lại sau.</Failed>
      )}
    </div>
  );
}

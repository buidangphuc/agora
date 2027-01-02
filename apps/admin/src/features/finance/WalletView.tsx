import { formatMoney } from "@fe-platform/ui";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Statistic } from "@fe-platform/ui/adapters/Statistic";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { ledgerStatusLabel, ledgerTypeLabel } from "./domain/ledgerLabels";

import { formatVnMinutes } from "@/domain/dateTime";
import { orderHref } from "@/features/orders/domain/orderFilters";
import { ReadFailure } from "@/features/undos/ReadFailure";
import type { ListOpenItemsResult } from "@/lib/gateway/reconciliationItems";
import type {
  LedgerRow,
  SellerBalanceResult,
  SellerLedgerResult,
  WalletDebtView,
} from "@/lib/gateway/wallets";

import { AdjustmentButton } from "./AdjustmentDesk";
import { OpenItemsTable } from "./OpenItemsTable";
import { debtCauseText } from "./domain/adjustment";
import { adjustmentsHref, walletHref } from "./domain/financeParams";

const orderColumn = (linkOrders: boolean): TableColumn<LedgerRow> => ({
  key: "order",
  title: "Đơn hàng",
  render: (e) =>
    !e.orderId ? (
      "—"
    ) : linkOrders ? (
      <Link href={orderHref(e.orderId)}>{e.orderId}</Link>
    ) : (
      e.orderId
    ),
});

const correctColumn = (
  seller: string,
  balance: number | null,
): TableColumn<LedgerRow> => ({
  key: "correct",
  title: "Thao tác",
  render: (e) =>
    e.batchId ? (
      <AdjustmentButton
        target={{
          kind: "line",
          sellerId: seller,
          batchId: e.batchId,
          orderId: e.orderId,
          type: e.type,
          amount: e.amount,
          batchAmount: e.batchAmount,
          balance,
        }}
      >
        Sửa dòng này
      </AdjustmentButton>
    ) : null,
});

function Debt({
  amount,
  debt,
  linkOrders,
}: {
  amount: number;
  debt: WalletDebtView | null;
  linkOrders: boolean;
}) {
  if (!debt) {
    return (
      <p className="text-sm">
        Đang nợ {formatMoney(amount)}. Chưa tải được lý do.
      </p>
    );
  }
  return (
    <p className="text-sm">
      Đang nợ {formatMoney(amount)} từ{" "}
      {formatVnMinutes(debt.openedAt).slice(0, 10)}: {debtCauseText(debt.cause)}
      .{" "}
      {debt.orderId ? (
        linkOrders ? (
          <Link href={orderHref(debt.orderId)}>{debt.orderId}</Link>
        ) : (
          debt.orderId
        )
      ) : null}
    </p>
  );
}

export const ledgerColumns: TableColumn<LedgerRow>[] = [
  { key: "type", title: "Loại", render: (e) => ledgerTypeLabel(e.type) },
  {
    key: "amount",
    title: "Số tiền",
    align: "right",
    render: (e) => (
      <span className="whitespace-nowrap tabular-nums">
        {formatMoney(e.amount)}
      </span>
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
  items = null,
  linkOrders = false,
  canAdjust = false,
  now = 0,
}: {
  seller: string;
  balance: SellerBalanceResult;
  ledger: SellerLedgerResult;
  items?: ListOpenItemsResult | null;
  linkOrders?: boolean;
  canAdjust?: boolean;
  now?: number;
}) {
  const known = balance.status === "ok" ? balance.balance : null;
  const owed = known !== null && known < 0 ? -known : 0;
  const debtTarget = { sellerId: seller, debt: owed, balance: known };
  return (
    <div className="space-y-4">
      {balance.status === "ok" ? (
        <Card>
          <div className="grid grid-cols-1 gap-4 p-4 sm:grid-cols-3">
            <Statistic title="Số dư" value={formatMoney(balance.balance)} />
            <Statistic
              title="Có thể rút"
              value={formatMoney(balance.withdrawable)}
            />
            <div>
              <Statistic title="Đang giữ" value={formatMoney(balance.held)} />
              {balance.heldForRulings > 0 ? (
                <p className="text-sm text-text-secondary">
                  {`Trong đó ${formatMoney(balance.heldForRulings)} chờ trả tiền mặt theo phán quyết.`}
                </p>
              ) : null}
            </div>
          </div>
        </Card>
      ) : (
        <Failed>Không tải được số dư. Vui lòng thử lại sau.</Failed>
      )}
      {balance.status === "ok" && owed > 0 ? (
        <Debt amount={owed} debt={balance.debt} linkOrders={linkOrders} />
      ) : null}
      {canAdjust ? (
        <div className="flex flex-wrap items-center gap-3">
          <AdjustmentButton target={{ kind: "repaid", ...debtTarget }}>
            Ghi nhận trả nợ
          </AdjustmentButton>
          {owed > 0 ? (
            <AdjustmentButton target={{ kind: "written_off", ...debtTarget }}>
              Xóa nợ
            </AdjustmentButton>
          ) : null}
          <Link href={adjustmentsHref({ seller, cursor: "", items: "" })}>
            Các điều chỉnh của ví này
          </Link>
        </div>
      ) : null}
      {canAdjust && items ? (
        items.status === "ok" ? (
          <Card>
            <OpenItemsTable
              rows={items.rows}
              balance={known}
              showSeller={false}
              linkOrders={linkOrders}
              canAdjust
              now={now}
            />
            {items.nextCursor ? (
              <Link
                href={adjustmentsHref({
                  seller,
                  cursor: "",
                  items: items.nextCursor,
                })}
              >
                Xem thêm sai lệch
              </Link>
            ) : null}
          </Card>
        ) : (
          <ReadFailure text="Chưa tải được các sai lệch." />
        )
      ) : null}
      {ledger.status === "ok" ? (
        <>
          <Card>
            <Table<LedgerRow>
              caption="Lịch sử giao dịch"
              columns={[
                ...ledgerColumns,
                orderColumn(linkOrders),
                ...(canAdjust ? [correctColumn(seller, known)] : []),
              ]}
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

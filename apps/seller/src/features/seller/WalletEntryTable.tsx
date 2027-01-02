import type { ViewWalletEntry } from "@/lib/gateway/payment";
import { WalletEntryStatus } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { formatMoney } from "@fe-platform/ui";
import { Link } from "@fe-platform/ui/adapters/Link";
import {
  type StatusMeaning,
  StatusTag,
} from "@fe-platform/ui/adapters/StatusTag";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";
import { ledgerStatusLabel, ledgerTypeLabel } from "./domain/ledgerLabels";

export function formatSignedAmount(amount: number): string {
  return formatMoney(amount);
}

export function OrderLink({ orderId }: { orderId: string }) {
  return (
    <Link href={`/seller/orders/${encodeURIComponent(orderId)}`}>
      Đơn #{orderId.slice(0, 8)}
    </Link>
  );
}

const MEANINGS: Partial<Record<WalletEntryStatus, StatusMeaning>> = {
  [WalletEntryStatus.PENDING]: "waiting",
  [WalletEntryStatus.COMPLETED]: "done",
  [WalletEntryStatus.REJECTED]: "refused",
  [WalletEntryStatus.FAILED]: "refused",
};

const columns: TableColumn<ViewWalletEntry>[] = [
  { key: "type", title: "Loại", render: (e) => ledgerTypeLabel(e.type) },
  {
    key: "amount",
    title: "Số tiền",
    align: "right",
    render: (e) => (
      <span className="font-semibold tabular-nums">
        {formatSignedAmount(e.amount)}
      </span>
    ),
  },
  {
    key: "status",
    title: "Trạng thái",
    render: (e) => (
      <StatusTag meaning={MEANINGS[e.status] ?? "stopped"}>
        {ledgerStatusLabel(e.status)}
      </StatusTag>
    ),
  },
  { key: "createdAt", title: "Ngày", dataIndex: "createdAt" },
];

const orderColumn: TableColumn<ViewWalletEntry> = {
  key: "order",
  title: "Đơn hàng",
  render: (e) => (e.orderId ? <OrderLink orderId={e.orderId} /> : "–"),
};

export function WalletEntryTable({
  entries,
  caption,
  emptyText,
  withOrder = false,
}: {
  entries: ViewWalletEntry[];
  caption: string;
  emptyText?: string;
  withOrder?: boolean;
}) {
  return (
    <Table
      caption={caption}
      columns={withOrder ? [...columns, orderColumn] : columns}
      dataSource={entries}
      rowKey="id"
      emptyText={emptyText}
      stack
    />
  );
}

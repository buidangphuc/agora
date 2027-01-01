import { formatPrice } from "@/components/ui/format";
import type { ViewWalletEntry } from "@/lib/gateway/payment";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";
import { ledgerStatusLabel, ledgerTypeLabel } from "./domain/ledgerLabels";

export function formatSignedAmount(amount: number): string {
  return amount < 0 ? `-${formatPrice(-amount)}` : formatPrice(amount);
}

export function OrderLink({ orderId }: { orderId: string }) {
  return (
    <Link href={`/seller/orders/${encodeURIComponent(orderId)}`}>
      Đơn #{orderId.slice(0, 8)}
    </Link>
  );
}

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
    render: (e) => ledgerStatusLabel(e.status),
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
    />
  );
}

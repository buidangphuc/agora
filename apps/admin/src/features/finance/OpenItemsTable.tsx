import { formatMoney } from "@fe-platform/ui";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { formatVnMinutes } from "@/domain/dateTime";
import { orderHref } from "@/features/orders/domain/orderFilters";
import { ageText } from "@/features/undos/domain/queues";
import type { OpenItemRow } from "@/lib/gateway/reconciliationItems";

import { AdjustmentButton } from "./AdjustmentDesk";
import { ruleText } from "./domain/adjustment";
import { walletHref } from "./domain/financeParams";

function instead(row: OpenItemRow): string {
  if (row.bookingMissing) return "Chưa ghi sổ. Hãy gửi lại sự kiện.";
  if (row.compareAgain) {
    return "Số tiền chưa theo lần điều chỉnh hoặc đối soát mới nhất. Hãy chạy đối soát trước.";
  }
  if (row.otherItemFirst) {
    return "Đơn này còn sai lệch khác. Hãy sửa sai lệch đó trước.";
  }
  if (row.proposedAmount === 0) {
    return "Không phải lỗi của ví. Hãy báo đội kỹ thuật.";
  }
  if (row.accountErased && row.proposedAmount > 0) {
    return "Người bán đã xóa tài khoản, không thể cộng tiền.";
  }
  return "";
}

export function OpenItemsTable({
  rows,
  balance,
  showSeller,
  linkOrders,
  canAdjust,
  now,
}: {
  rows: OpenItemRow[];
  balance: number | null;
  showSeller: boolean;
  linkOrders: boolean;
  canAdjust: boolean;
  now: number;
}) {
  const seller: TableColumn<OpenItemRow> = {
    key: "seller",
    title: "Người bán",
    render: (r) =>
      r.sellerId ? (
        <Link href={walletHref(r.sellerId)}>{r.sellerId}</Link>
      ) : (
        "—"
      ),
  };
  const columns: TableColumn<OpenItemRow>[] = [
    {
      key: "rule",
      title: "Sai lệch",
      render: (r) => (
        <>
          <span>{ruleText(r.item.rule)}</span>
          <span className="block break-all font-mono text-xs text-text-secondary">
            {r.item.subjectId}
          </span>
        </>
      ),
    },
    ...(showSeller ? [seller] : []),
    {
      key: "order",
      title: "Đơn hàng",
      render: (r) =>
        !r.orderId ? (
          "—"
        ) : linkOrders ? (
          <Link href={orderHref(r.orderId)}>{r.orderId}</Link>
        ) : (
          r.orderId
        ),
    },
    {
      key: "proposed",
      title: "Ví cần",
      align: "right",
      render: (r) => (
        <span className="whitespace-nowrap tabular-nums">
          {r.proposedAmount !== 0
            ? formatMoney(r.proposedAmount)
            : r.compareAgain
              ? "—"
              : "Ví đã đúng"}
        </span>
      ),
    },
    {
      key: "since",
      title: "Từ",
      render: (r) =>
        `${formatVnMinutes(r.firstSeen)} (${ageText(r.firstSeen, now)})`,
    },
    {
      key: "act",
      title: "Thao tác",
      action: true,
      render: (r) =>
        instead(r) ||
        (canAdjust ? (
          <AdjustmentButton
            target={{
              kind: "item",
              sellerId: r.sellerId,
              item: r.item,
              orderId: r.orderId,
              proposedAmount: r.proposedAmount,
              balance,
            }}
          >
            Sửa sai lệch
          </AdjustmentButton>
        ) : null),
    },
  ];
  return (
    <Table<OpenItemRow>
      caption="Sai lệch cần điều chỉnh"
      columns={columns}
      dataSource={rows}
      rowKey={(r) => `${r.item.rule}:${r.item.subjectId}`}
      emptyText="Không có sai lệch nào cần điều chỉnh."
    />
  );
}

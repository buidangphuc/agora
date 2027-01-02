import { formatVnMinutes } from "@/domain/dateTime";
import { payoutMeaning } from "@/domain/statusMeaning";
import { ageText } from "@/features/undos/domain/queues";
import type { PayoutRow } from "@/lib/gateway/payouts";
import {
  PayoutFailure,
  PayoutRejectReason,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { formatMoney } from "@fe-platform/ui";
import { Badge } from "@fe-platform/ui/adapters/Badge";
import { Link } from "@fe-platform/ui/adapters/Link";
import { StatusTag } from "@fe-platform/ui/adapters/StatusTag";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { PayoutRowControls } from "./PayoutRowControls";
import {
  type PayoutFilter,
  maskAccountNumber,
  payoutBankName,
} from "./domain/payoutParams";

export type PayoutTableView = PayoutFilter | "SEARCH";

interface Props {
  rows: PayoutRow[];
  view: PayoutTableView;
  linkUsers: boolean;
  linkWallets: boolean;
  canDecide: boolean;
  now: number;
  onDone?: () => void;
}

const percent = new Intl.NumberFormat("vi-VN", { maximumFractionDigits: 1 });
const DASH = "—";

function formatBalance(balance: number): string {
  return formatMoney(balance);
}

const erasedOr = (p: PayoutRow, text: string) =>
  p.accountErased ? labelOf("erasedText", "ACCOUNT") : text;

const time = (at: string) => (
  <span className="whitespace-nowrap text-sm text-text-secondary">
    {formatVnMinutes(at) || DASH}
  </span>
);

function reasonOf(p: PayoutRow): string {
  if (p.status === "FAILED") {
    return labelOf("payoutFailure", PayoutFailure[p.failure]);
  }
  return p.status === "REJECTED"
    ? labelOf("payoutRejectReason", PayoutRejectReason[p.rejectReason])
    : DASH;
}

function balanceOf(p: PayoutRow) {
  if (p.status !== "PENDING" && p.status !== "PROCESSING") return DASH;
  const warning =
    p.status !== "PROCESSING"
      ? null
      : p.sellerBalance < 0
        ? "Ví đang âm"
        : p.moneyShort
          ? "Tiền đang bị giữ"
          : null;
  return (
    <span className="flex flex-col items-end gap-1 whitespace-nowrap tabular-nums">
      <span>{formatBalance(p.sellerBalance)}</span>
      {warning ? <Badge variant="danger">{warning}</Badge> : null}
    </span>
  );
}

function columnsFor({
  view,
  linkUsers,
  linkWallets,
  canDecide,
  now,
  onDone,
}: Omit<Props, "rows">): TableColumn<PayoutRow>[] {
  const only = (
    views: PayoutTableView[],
    column: TableColumn<PayoutRow>,
  ): TableColumn<PayoutRow>[] => (views.includes(view) ? [column] : []);
  return [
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
          {p.sellerBanned &&
          (p.status === "PENDING" || p.status === "PROCESSING") ? (
            <Badge variant="danger">Người bán bị khóa</Badge>
          ) : null}
        </span>
      ),
    },
    ...only(["UNCLAIMED", "SEARCH"], {
      key: "status",
      title: "Trạng thái",
      render: (p) => (
        <StatusTag meaning={payoutMeaning(p.status)}>
          {labelOf("payoutStatusStaff", p.status)}
        </StatusTag>
      ),
    }),
    {
      key: "amount",
      title: "Số tiền",
      align: "right",
      render: (p) => (
        <span className="whitespace-nowrap font-semibold tabular-nums">
          {formatMoney(p.amount)}
        </span>
      ),
    },
    {
      key: "bank",
      title: "Ngân hàng",
      render: (p) => payoutBankName(p.bankCode),
    },
    {
      key: "name",
      title: "Chủ tài khoản",
      render: (p) => erasedOr(p, p.accountName),
    },
    {
      key: "number",
      title: "Số tài khoản",
      render: (p) => erasedOr(p, maskAccountNumber(p.accountNumber)),
    },
    { key: "created", title: "Ngày yêu cầu", render: (p) => time(p.createdAt) },
    ...only(["PENDING", "PROCESSING", "SEARCH"], {
      key: "balance",
      title: "Số dư người bán",
      align: "right",
      render: balanceOf,
    }),
    ...only(["PENDING"], {
      key: "xu",
      title: "Thu từ xu (30 ngày)",
      align: "right",
      render: (p) => (
        <span className="flex flex-col items-end gap-1 whitespace-nowrap tabular-nums">
          <span>
            {formatMoney(p.xuIncome)} ({percent.format(p.xuSharePercent)}%)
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
    }),
    ...only(["PROCESSING"], {
      key: "approved",
      title: "Đã duyệt",
      render: (p) => (
        <span className="whitespace-nowrap text-sm text-text-secondary">
          {p.approvedAt
            ? `${formatVnMinutes(p.approvedAt)} (${ageText(p.approvedAt, now)})`
            : DASH}
        </span>
      ),
    }),
    ...only(["PROCESSING", "COMPLETED", "FAILED", "UNCLAIMED", "SEARCH"], {
      key: "code",
      title: "Mã chuyển khoản",
      render: (p) => (
        <span className="whitespace-nowrap font-mono text-sm">
          {p.transferCode || DASH}
        </span>
      ),
    }),
    ...only(["COMPLETED", "FAILED", "UNCLAIMED", "SEARCH"], {
      key: "paid",
      title: "Ngày chuyển",
      render: (p) => time(p.paidAt),
    }),
    ...only(["FAILED", "REJECTED", "UNCLAIMED", "SEARCH"], {
      key: "reason",
      title: "Lý do",
      render: reasonOf,
    }),
    ...(canDecide
      ? only(["PENDING", "PROCESSING", "COMPLETED", "SEARCH"], {
          key: "actions",
          title: "Thao tác",
          render: (p) => (
            <PayoutRowControls
              payout={p}
              linkWallets={linkWallets}
              onDone={onDone}
            />
          ),
        })
      : []),
  ];
}

export function PayoutsTable({
  rows,
  caption,
  emptyText,
  ...props
}: Props & { caption: string; emptyText: string }) {
  return (
    <Table<PayoutRow>
      caption={caption}
      columns={columnsFor(props)}
      dataSource={rows}
      rowKey="id"
      emptyText={emptyText}
    />
  );
}

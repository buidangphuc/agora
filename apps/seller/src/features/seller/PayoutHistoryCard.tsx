import type { ViewPayout } from "@/lib/gateway/payment";
import { labelOf } from "@fe-platform/contract/views/labels";
import { payoutBankName } from "@fe-platform/contract/views/payout-banks";
import { formatMoney } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@fe-platform/ui/adapters/Card";
import { StatusTag } from "@fe-platform/ui/adapters/StatusTag";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";
import { LinkButton } from "./LinkButton";
import { SellerPagination } from "./SellerPagination";
import { slicePage } from "./domain/listParams";
import { PAYOUT_STATUS_MEANINGS, payoutReason } from "./domain/payout";

const PAGE_SIZE = 10;

const columns: TableColumn<ViewPayout>[] = [
  {
    key: "amount",
    title: "Số tiền",
    align: "right",
    render: (p) => (
      <span className="font-semibold tabular-nums">
        {formatMoney(p.amount)}
      </span>
    ),
  },
  {
    key: "bank",
    title: "Ngân hàng",
    render: (p) => payoutBankName(p.bankCode),
  },
  { key: "createdAt", title: "Ngày yêu cầu", dataIndex: "createdAt" },
  {
    key: "status",
    title: "Trạng thái",
    render: (p) => {
      const reason = payoutReason(p.status, p.failure, p.rejectReason);
      return (
        <div className="space-y-1">
          <StatusTag meaning={PAYOUT_STATUS_MEANINGS[p.status]}>
            {labelOf("payoutStatus", p.status)}
          </StatusTag>
          {reason ? (
            <p className="text-sm text-text-secondary">Lý do: {reason}.</p>
          ) : null}
        </div>
      );
    },
  },
  {
    key: "transfer",
    title: "Chuyển khoản",
    render: (p) =>
      p.paidAt ? (
        <div className="space-y-1">
          <p>{p.paidAt}</p>
          <p className="break-all text-sm text-text-secondary">
            Mã chuyển khoản: {p.transferCode}
          </p>
        </div>
      ) : (
        "–"
      ),
  },
];

export function PayoutHistoryCard({
  payouts,
  page,
  hrefFor,
  retryHref,
}: {
  payouts: ViewPayout[] | null;
  page: number;
  hrefFor: (page: number) => string;
  retryHref: string;
}) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>Lịch sử rút tiền</CardTitle>
      </CardHeader>
      <CardContent>
        {payouts === null ? (
          <Alert
            type="error"
            description="Không tải được lịch sử rút tiền."
            action={
              <LinkButton href={retryHref} size="sm">
                Thử lại
              </LinkButton>
            }
          />
        ) : (
          <div className="space-y-4">
            <Table
              caption="Lịch sử rút tiền"
              columns={columns}
              dataSource={slicePage(payouts, page, PAGE_SIZE)}
              rowKey="id"
              emptyText="Chưa có yêu cầu rút tiền nào"
              stack
            />
            <SellerPagination
              current={page}
              total={payouts.length}
              pageSize={PAGE_SIZE}
              hrefFor={hrefFor}
            />
          </div>
        )}
      </CardContent>
    </Card>
  );
}

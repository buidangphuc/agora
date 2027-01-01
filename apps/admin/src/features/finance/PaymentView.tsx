import { getPaymentMethodText, getPaymentStatusText } from "@/domain/labels";
import { formatMoney } from "@/features/finance/domain/amounts";
import {
  refundProviderText,
  refundSourceText,
} from "@/features/finance/domain/paymentLabels";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { formatPrice } from "@/components/ui/format";
import { formatVnMinutes } from "@/domain/dateTime";
import { formatXu } from "@/features/finance/domain/amounts";
import { orderHref } from "@/features/orders/domain/orderFilters";
import type {
  GetSettlementResult,
  PaymentDetail,
  PaymentRefundRow,
} from "@/lib/gateway/payments";

import { GoodwillRefundButton } from "./GoodwillRefundForm";

const columns: TableColumn<PaymentRefundRow>[] = [
  {
    key: "source",
    title: "Lý do",
    render: (r) => refundSourceText(r.source),
  },
  {
    key: "amount",
    title: "Số tiền",
    align: "right",
    render: (r) => (
      <span className="whitespace-nowrap tabular-nums">
        {formatMoney(r.amount)}
      </span>
    ),
  },
  {
    key: "xu",
    title: "Xu",
    align: "right",
    render: (r) => (
      <span className="whitespace-nowrap tabular-nums">
        {formatXu(r.xuAmount)}
      </span>
    ),
  },
  {
    key: "created",
    title: "Thời gian",
    render: (r) => (
      <span className="whitespace-nowrap text-sm text-text-secondary">
        {formatVnMinutes(r.createdAt)}
      </span>
    ),
  },
  {
    key: "provider",
    title: "Đơn vị thanh toán",
    render: (r) => refundProviderText(r.providerStatus),
  },
];

function Settlement({ result }: { result: GetSettlementResult }) {
  if (result.status !== "ok") {
    return (
      <p className="text-sm text-text-secondary">
        {result.status === "not_settled"
          ? "Đơn chưa được quyết toán."
          : "Không tải được quyết toán. Vui lòng thử lại sau."}
      </p>
    );
  }
  const s = result.settlement;
  const rows: [string, string, number][] = [
    ["credited", "Tiền ghi cho người bán", s.credited],
    ["xu", "Trong đó trả bằng xu", s.xuCredited],
    ["commission", `Phí hoa hồng (${s.commissionRatePercent}%)`, s.commission],
    ["reversed", "Hoàn phí hoa hồng", s.commissionReversed],
    ["refunded", "Trừ do hoàn tiền", s.refundDeducted],
    ["voucher", "Thu hồi hỗ trợ mã giảm giá sàn", s.platformVoucherClawback],
    ["xuBack", "Thu hồi phần trả bằng xu", s.xuClawback],
    ["compensation", "Agora bù khoản hoàn", s.compensation],
    ["net", "Người bán thực nhận", s.net],
  ];
  return (
    <Card>
      <Descriptions
        items={rows.map(([key, label, amount]) => ({
          key,
          label,
          children: formatPrice(amount),
        }))}
      />
    </Card>
  );
}

export function PaymentView({
  payment,
  settlement,
  linkBuyer,
  refund,
}: {
  payment: PaymentDetail;
  settlement: GetSettlementResult | null;
  linkBuyer: boolean;
  refund: "form" | "link" | "none" | "unavailable";
}) {
  return (
    <div className="space-y-4">
      {refund === "link" ? (
        <Link href={orderHref(payment.orderId)} variant="primary" size="sm">
          Hoàn tiền
        </Link>
      ) : (
        <GoodwillRefundButton />
      )}
      <Card>
        <Descriptions
          items={[
            { key: "id", label: "Thanh toán", children: payment.id },
            { key: "order", label: "Đơn hàng", children: payment.orderId },
            {
              key: "buyer",
              label: "Người mua",
              children: linkBuyer ? (
                <Link
                  href={`/admin/users?query=${encodeURIComponent(payment.buyerId)}`}
                  variant="secondary"
                  size="xs"
                >
                  {payment.buyerId}
                </Link>
              ) : (
                payment.buyerId
              ),
            },
            {
              key: "method",
              label: "Phương thức",
              children: getPaymentMethodText(payment.method),
            },
            {
              key: "status",
              label: "Trạng thái",
              children: getPaymentStatusText(payment.status),
            },
            {
              key: "amount",
              label: "Số tiền",
              children: formatPrice(payment.amount),
            },
            {
              key: "xu",
              label: "Xu",
              children: formatXu(payment.xuAmount),
            },
            {
              key: "refunded",
              label: "Đã ghi hoàn",
              children: formatMoney(payment.refundedAmount),
            },
            {
              key: "refundedXu",
              label: "Đã ghi hoàn bằng xu",
              children: formatXu(payment.refundedXu),
            },
          ]}
        />
      </Card>
      <Card>
        <Table<PaymentRefundRow>
          caption="Các lần hoàn tiền"
          columns={columns}
          dataSource={payment.refunds}
          rowKey="id"
          emptyText="Chưa hoàn tiền lần nào."
        />
      </Card>
      {settlement ? (
        <>
          <h2 className="text-lg font-semibold text-text-primary">
            Quyết toán đơn hàng
          </h2>
          <Settlement result={settlement} />
        </>
      ) : null}
    </div>
  );
}

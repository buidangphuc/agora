import { getPaymentMethodText, getPaymentStatusText } from "@/domain/labels";
import { formatMoney } from "@/features/finance/domain/amounts";
import {
  refundProviderText,
  refundSourceText,
} from "@/features/finance/domain/paymentLabels";
import { ProviderRefundStatus } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Link } from "@fe-platform/ui/adapters/Link";
import { StatusTag } from "@fe-platform/ui/adapters/StatusTag";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { formatVnMinutes } from "@/domain/dateTime";
import { paymentMeaning, refundMeaning } from "@/domain/statusMeaning";
import { formatXu } from "@/features/finance/domain/amounts";
import { orderHref } from "@/features/orders/domain/orderFilters";
import type { PaymentDetail, PaymentRefundRow } from "@/lib/gateway/payments";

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
    render: (r) =>
      r.providerStatus === ProviderRefundStatus.UNSPECIFIED ? (
        refundProviderText(r.providerStatus)
      ) : (
        <StatusTag meaning={refundMeaning(r.providerStatus)}>
          {refundProviderText(r.providerStatus)}
        </StatusTag>
      ),
  },
];

export function PaymentView({
  payment,
  linkBuyer,
  refund,
}: {
  payment: PaymentDetail;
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
              children: (
                <StatusTag meaning={paymentMeaning(payment.status)}>
                  {getPaymentStatusText(payment.status)}
                </StatusTag>
              ),
            },
            {
              key: "amount",
              label: "Số tiền",
              children: formatMoney(payment.amount),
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
    </div>
  );
}

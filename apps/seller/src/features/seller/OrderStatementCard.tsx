import { formatPrice } from "@/components/ui/format";
import type { StatementRead, ViewStatement } from "@/lib/gateway/payment";
import { WalletTransactionType } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@fe-platform/ui/adapters/Card";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Skeleton } from "@fe-platform/ui/adapters/Skeleton";
import { WalletEntryTable, formatSignedAmount } from "./WalletEntryTable";
import { ledgerTypeLabel } from "./domain/ledgerLabels";

export function OrderStatementCardSkeleton() {
  return (
    <Card>
      <CardContent>
        <div className="h-44" aria-busy="true" data-testid="statement-skeleton">
          <Skeleton variant="text" lines={5} />
        </div>
      </CardContent>
    </Card>
  );
}

function totalRows(statement: ViewStatement) {
  const { totals, commissionRatePercent } = statement;
  const commission = `${ledgerTypeLabel(WalletTransactionType.COMMISSION)} (${commissionRatePercent.toLocaleString("vi-VN")}%)`;
  const charged = totals.some(
    (t) => t.type === WalletTransactionType.COMMISSION,
  );
  return totals.flatMap((total) => {
    const row = {
      key: String(total.type),
      label:
        total.type === WalletTransactionType.COMMISSION
          ? commission
          : ledgerTypeLabel(total.type),
      children: formatSignedAmount(total.amount),
    };
    return total.type === WalletTransactionType.ORDER_SETTLEMENT && !charged
      ? [
          row,
          { key: "commission", label: commission, children: formatPrice(0) },
        ]
      : [row];
  });
}

function Statement({ statement }: { statement: ViewStatement }) {
  const { entries, net, xuCredited, releasedAt, cash } = statement;
  return (
    <div className="space-y-4 text-sm">
      {cash && (
        <p>
          Bạn đã nhận {formatPrice(cash.received)} tiền mặt của đơn này. Khoản
          này không đi qua ví.
        </p>
      )}
      {cash && cash.givenBack > 0 && (
        <p>Bạn đã trả lại người mua {formatPrice(cash.givenBack)} tiền mặt.</p>
      )}
      {entries.length > 0 && (
        <Descriptions
          column={1}
          items={[
            ...totalRows(statement),
            {
              key: "net",
              label: "Thực nhận qua ví",
              children: formatSignedAmount(net),
            },
          ]}
        />
      )}
      {xuCredited > 0 && (
        <p>
          Khi bán, người mua đã trả {formatPrice(xuCredited)} của đơn này bằng
          xu.
        </p>
      )}
      {net > 0 && (
        <p>
          {releasedAt
            ? `Tiền của đơn này đã hết thời gian giữ từ ${releasedAt}. Xem số tiền còn bị giữ ở trang ví.`
            : "Tiền của đơn này trong ví còn đang bị giữ."}
        </p>
      )}
      {entries.length > 0 ? (
        <WalletEntryTable caption="Bút toán của đơn" entries={entries} />
      ) : (
        <p>Đơn này không có bút toán nào qua ví.</p>
      )}
    </div>
  );
}

export function OrderStatementCard({
  read,
  retryHref,
}: {
  read: StatementRead;
  retryHref: string;
}) {
  return (
    <Card data-testid="order-statement-card">
      <CardHeader>
        <CardTitle>Đối soát thanh toán</CardTitle>
      </CardHeader>
      <CardContent>
        {read.status === "ok" ? (
          <Statement statement={read.statement} />
        ) : read.status === "none" ? (
          <p className="text-sm">Đơn chưa được đối soát vào ví</p>
        ) : (
          <Alert
            type="error"
            title="Chưa tải được đối soát thanh toán"
            action={<a href={retryHref}>Thử lại</a>}
          />
        )}
      </CardContent>
    </Card>
  );
}

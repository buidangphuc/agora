import { Card } from "@fe-platform/ui/adapters/Card";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Table } from "@fe-platform/ui/adapters/Table";

import { formatPrice } from "@/components/ui/format";
import { walletMoney } from "@/components/walletMoney";
import { formatVnMinutes } from "@/domain/dateTime";
import type {
  GetStatementResult,
  StatementDetail,
} from "@/lib/gateway/payments";
import type { LedgerRow } from "@/lib/gateway/wallets";

import { ledgerColumns } from "./WalletView";
import { walletHref } from "./domain/financeParams";
import { ledgerTypeLabel } from "./domain/ledgerLabels";

function Seller({ id, link }: { id: string; link: boolean }) {
  return link ? (
    <Link href={walletHref(id, "")} variant="secondary" size="xs">
      {id}
    </Link>
  ) : (
    <span>{id}</span>
  );
}

const itemsOf = (s: StatementDetail, linkSellers: boolean) => [
  {
    key: "seller",
    label: "Người bán",
    children: <Seller id={s.sellerId} link={linkSellers} />,
  },
  ...s.totals.map((t) => ({
    key: `total-${t.type}`,
    label: ledgerTypeLabel(t.type),
    children: walletMoney(t.amount),
  })),
  ...(s.commissionRatePercent > 0
    ? [
        {
          key: "rate",
          label: "Tỷ lệ hoa hồng",
          children: `${s.commissionRatePercent}%`,
        },
      ]
    : []),
  ...(s.xuCredited > 0
    ? [
        {
          key: "xu",
          label: "Trong đó trả bằng xu",
          children: walletMoney(s.xuCredited),
        },
      ]
    : []),
  { key: "net", label: "Người bán thực nhận", children: walletMoney(s.net) },
  ...(s.entries.length > 0
    ? [
        {
          key: "hold",
          label: "Tiền của đơn",
          children: s.releasedAt
            ? `Hết giữ từ ${formatVnMinutes(s.releasedAt)}`
            : "Tiền của đơn này còn đang bị giữ",
        },
      ]
    : []),
];

export function StatementView({
  result,
  linkSellers,
}: {
  result: Exclude<GetStatementResult, { status: "unauthenticated" }>;
  linkSellers: boolean;
}) {
  if (result.status !== "ok") {
    return result.status === "not_found" ? (
      <p className="text-sm text-text-secondary">Đơn chưa được quyết toán.</p>
    ) : (
      <p role="alert" className="text-sm text-text-secondary">
        Chưa tải được quyết toán. Vui lòng thử lại sau.
      </p>
    );
  }
  const s = result.statement;
  return (
    <div className="space-y-4">
      <Card>
        <Descriptions items={itemsOf(s, linkSellers)} />
      </Card>
      {s.cash ? (
        <div className="space-y-1 text-sm">
          <p>
            Người bán đã nhận {formatPrice(s.cash.received)} tiền mặt của đơn
            này. Khoản này không đi qua ví.
          </p>
          {s.cash.givenBack > 0 ? (
            <p>
              Đã trả lại người mua {formatPrice(s.cash.givenBack)} tiền mặt.
            </p>
          ) : null}
        </div>
      ) : null}
      {s.otherSellerIds.length > 0 ? (
        <div className="space-y-1 text-sm">
          <p>Đơn này còn có bút toán của người bán khác:</p>
          <ul className="space-y-1">
            {s.otherSellerIds.map((id) => (
              <li key={id}>
                <Seller id={id} link={linkSellers} />
              </li>
            ))}
          </ul>
        </div>
      ) : null}
      {s.entries.length > 0 ? (
        <Card>
          <Table<LedgerRow>
            caption="Bút toán của đơn"
            columns={ledgerColumns}
            dataSource={s.entries}
            rowKey="id"
          />
        </Card>
      ) : (
        <p className="text-sm text-text-secondary">
          Đơn này không có bút toán nào qua ví.
        </p>
      )}
    </div>
  );
}

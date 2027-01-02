import type { PayoutRow } from "@/lib/gateway/payouts";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

import { PayoutSearch } from "./PayoutSearch";
import { PayoutTabs } from "./PayoutTabs";
import { PayoutsTable } from "./PayoutsTable";
import {
  PAYOUT_FILTERS,
  type PayoutFilter,
  payoutsHref,
} from "./domain/payoutParams";

export function PayoutsView({
  rows,
  nextCursor,
  status,
  error,
  linkUsers,
  linkWallets,
  canDecide,
  canRefunds,
  now,
}: {
  rows: PayoutRow[];
  nextCursor: string;
  status: PayoutFilter;
  error?: string;
  linkUsers: boolean;
  linkWallets: boolean;
  canDecide: boolean;
  canRefunds: boolean;
  now: number;
}) {
  return (
    <div className="mx-auto max-w-6xl space-y-4 p-6">
      <PageHeader app="work" title="Yêu cầu rút tiền" />
      <PayoutTabs
        current="payouts"
        open={{ payouts: true, refunds: canRefunds }}
      />
      <PayoutSearch
        linkUsers={linkUsers}
        linkWallets={linkWallets}
        canDecide={canDecide}
      />
      <nav
        aria-label="Lọc yêu cầu rút tiền"
        className="flex flex-wrap gap-3 text-sm"
      >
        {PAYOUT_FILTERS.map((f) => (
          <Link
            key={f.status}
            href={payoutsHref(f.status)}
            variant="secondary"
            size="sm"
            aria-current={f.status === status ? "true" : undefined}
          >
            {f.label}
          </Link>
        ))}
      </nav>
      {status === "UNCLAIMED" ? (
        <p className="text-sm text-text-secondary">
          Ngân hàng hoặc Agora đã trả lại các khoản này sau khi người bán xóa
          tài khoản. Tiền nằm ở Agora và chưa chi được.
        </p>
      ) : null}
      {error ? (
        <p role="alert" className="text-sm text-text-secondary">
          {error}
        </p>
      ) : (
        <Card>
          <PayoutsTable
            caption="Yêu cầu rút tiền"
            emptyText={
              status === "UNCLAIMED"
                ? "Không có khoản tiền nào không có chủ."
                : "Không có yêu cầu rút tiền nào."
            }
            rows={rows}
            view={status}
            linkUsers={linkUsers}
            linkWallets={linkWallets}
            canDecide={canDecide}
            now={now}
          />
        </Card>
      )}
      {nextCursor ? (
        <div className="flex justify-end">
          <Link
            href={payoutsHref(status, nextCursor)}
            variant="secondary"
            size="sm"
            fullWidth="mobile"
          >
            Trang sau
          </Link>
        </div>
      ) : null}
    </div>
  );
}

import type { Trail } from "@/domain/cursorTrail";
import { ReadFailure } from "@/features/undos/ReadFailure";
import type { PayoutRow } from "@/lib/gateway/payouts";
import { Card } from "@fe-platform/ui/adapters/Card";
import { FilterBar } from "@fe-platform/ui/adapters/FilterBar";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";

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
  cursor = "",
  trail,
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
  cursor?: string;
  trail?: Trail;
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
      <FilterBar
        label="Lọc yêu cầu rút tiền"
        filters={PAYOUT_FILTERS.map((f) => ({
          id: f.status,
          label: f.label,
        }))}
        current={status}
        hrefFor={(id) => payoutsHref(id as PayoutFilter)}
      />
      {status === "UNCLAIMED" ? (
        <p className="text-sm text-text-secondary">
          Ngân hàng hoặc Agora đã trả lại các khoản này sau khi người bán xóa
          tài khoản. Tiền nằm ở Agora và chưa chi được.
        </p>
      ) : null}
      {error ? (
        <ReadFailure text={error} />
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
      <Pagination
        pathname={"/admin/payouts"}
        params={{ status: status.toLowerCase(), cursor, ...trail }}
        nextCursor={nextCursor}
      />
    </div>
  );
}

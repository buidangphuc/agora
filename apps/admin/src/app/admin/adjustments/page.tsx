import { trailOf } from "@/domain/cursorTrail";
import type { Metadata } from "next";

import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

import { AdjustmentDesk } from "@/features/finance/AdjustmentDesk";
import { AdjustmentsView } from "@/features/finance/AdjustmentsView";
import {
  ADJUSTMENTS_PATH,
  parseAdjustmentParams,
} from "@/features/finance/domain/financeParams";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { listAdjustments } from "@/lib/gateway/adjustments";
import { requirePermission } from "@/lib/gateway/permission";
import { listOpenItems } from "@/lib/gateway/reconciliationItems";
import { getToken } from "@/lib/gateway/session";

export const metadata: Metadata = {
  title: "Điều chỉnh ví",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function AdjustmentsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("wallet.adjust");
  if (!principal || !getToken()) {
    redirectGuestToLogin(ADJUSTMENTS_PATH, sp);
    return null;
  }
  if (!allowed) return <OrderForbidden />;

  const params = parseAdjustmentParams(sp);
  const [items, list] = await Promise.all([
    listOpenItems({ sellerId: params.seller }, params.items),
    listAdjustments(params.seller, params.cursor),
  ]);
  const statuses = [items.status, list.status];
  if (statuses.includes("unauthenticated")) {
    redirectGuestToLogin(ADJUSTMENTS_PATH, sp);
    return null;
  }
  if (statuses.includes("forbidden")) return <OrderForbidden />;

  return (
    <AdjustmentDesk>
      <div className="mx-auto max-w-6xl space-y-4 p-6">
        <PageHeader
          app="work"
          title="Điều chỉnh ví"
          description="Sai lệch được đối soát mỗi đêm. Để sửa một dòng khác, hãy mở ví của người bán."
        />
        <form
          key={params.seller}
          method="get"
          action={ADJUSTMENTS_PATH}
          className="flex flex-col items-start gap-3"
        >
          <Input
            label="Mã người bán"
            name="seller"
            defaultValue={params.seller}
          />
          <Button type="submit">Lọc</Button>
        </form>
        <AdjustmentsView
          params={params}
          trail={trailOf(sp)}
          items={items}
          list={list}
          linkOrders={principal.scopes.includes("order.view")}
          now={Date.now()}
        />
      </div>
    </AdjustmentDesk>
  );
}

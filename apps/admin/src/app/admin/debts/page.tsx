import { trailOf } from "@/domain/cursorTrail";
import type { Metadata } from "next";

import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { AdjustmentDesk } from "@/features/finance/AdjustmentDesk";
import { DebtsView } from "@/features/finance/DebtsView";
import {
  DEBTS_PATH,
  parseDebtParams,
} from "@/features/finance/domain/financeParams";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { listSellerDebts } from "@/lib/gateway/debts";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

export const metadata: Metadata = {
  title: "Nợ của người bán",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function DebtsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("wallet.view");
  if (!principal || !getToken()) {
    redirectGuestToLogin(DEBTS_PATH, sp);
    return null;
  }
  if (!allowed) return <OrderForbidden />;

  const list = await listSellerDebts(parseDebtParams(sp).cursor);
  if (list.status === "unauthenticated") {
    redirectGuestToLogin(DEBTS_PATH, sp);
    return null;
  }
  if (list.status === "forbidden") return <OrderForbidden />;

  return (
    <AdjustmentDesk>
      <div className="mx-auto max-w-6xl space-y-4 p-6">
        <PageHeader app="work" title="Nợ của người bán" />
        <DebtsView
          list={list}
          cursor={parseDebtParams(sp).cursor}
          trail={trailOf(sp)}
          linkOrders={principal.scopes.includes("order.view")}
          linkPayouts={principal.scopes.includes("payout.view")}
          canAdjust={principal.scopes.includes("wallet.adjust")}
          now={Date.now()}
        />
      </div>
    </AdjustmentDesk>
  );
}

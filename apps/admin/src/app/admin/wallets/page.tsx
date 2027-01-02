import { trailOf } from "@/domain/cursorTrail";
import type { Metadata } from "next";

import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

import { AdjustmentDesk } from "@/features/finance/AdjustmentDesk";
import { WalletView } from "@/features/finance/WalletView";
import {
  WALLETS_PATH,
  parseWalletParams,
} from "@/features/finance/domain/financeParams";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { requirePermission } from "@/lib/gateway/permission";
import { listOpenItems } from "@/lib/gateway/reconciliationItems";
import { getToken } from "@/lib/gateway/session";
import { getSellerBalance, listSellerLedger } from "@/lib/gateway/wallets";

export const metadata: Metadata = {
  title: "Ví người bán",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function WalletsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("wallet.view");
  if (!principal || !getToken()) {
    redirectGuestToLogin(WALLETS_PATH, sp);
    return null;
  }
  if (!allowed) return <OrderForbidden />;

  const { seller, cursor } = parseWalletParams(sp);
  const canAdjust = principal.scopes.includes("wallet.adjust");
  const found = seller
    ? await Promise.all([
        getSellerBalance(seller),
        listSellerLedger(seller, cursor),
        canAdjust ? listOpenItems({ sellerId: seller }, "") : null,
      ])
    : null;
  if (found?.some((r) => r?.status === "unauthenticated")) {
    redirectGuestToLogin(WALLETS_PATH, sp);
    return null;
  }
  if (found?.some((r) => r?.status === "forbidden")) return <OrderForbidden />;

  return (
    <AdjustmentDesk key={seller}>
      <div className="mx-auto max-w-6xl space-y-4 p-6">
        <PageHeader app="work" title="Ví người bán" />
        <form
          key={seller}
          method="get"
          action={WALLETS_PATH}
          className="flex flex-col items-start gap-3"
        >
          <Input label="Mã người bán" name="seller" defaultValue={seller} />
          <Button type="submit">Xem ví</Button>
        </form>
        {found ? (
          <WalletView
            seller={seller}
            cursor={cursor}
            trail={trailOf(sp)}
            balance={found[0]}
            ledger={found[1]}
            items={found[2]}
            linkOrders={principal.scopes.includes("order.view")}
            canAdjust={canAdjust}
            now={Date.now()}
          />
        ) : null}
      </div>
    </AdjustmentDesk>
  );
}

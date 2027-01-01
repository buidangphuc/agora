import { formatPrice } from "@/components/ui/format";
import { LinkButton } from "@/features/seller/LinkButton";
import { PayoutButton } from "@/features/seller/PayoutButton";
import { PayoutHistoryCard } from "@/features/seller/PayoutHistoryCard";
import { SellerPageHeader } from "@/features/seller/SellerPageHeader";
import { WalletDebtCard } from "@/features/seller/WalletDebtCard";
import { WalletLedgerCard } from "@/features/seller/WalletLedgerCard";
import { WalletVerificationNotice } from "@/features/seller/WalletVerificationNotice";
import {
  type SearchParams,
  buildListHref,
  parseListParams,
} from "@/features/seller/domain/listParams";
import {
  getWalletBalance,
  listLedgerEntries,
  listPayoutHistory,
} from "@/lib/gateway/payment";
import { getPrincipal, hasScope } from "@/lib/gateway/session";
import { getVerificationStatus } from "@/lib/gateway/verification";
import { VerificationStatus } from "@fe-platform/contract/platform/verification/v1/verification_pb";
import { formatMoney } from "@fe-platform/contract/views/money";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Card, CardContent } from "@fe-platform/ui/adapters/Card";
import { Statistic } from "@fe-platform/ui/adapters/Statistic";

export const dynamic = "force-dynamic";

export const metadata = { title: "Ví người bán" };

/** Wallet: balance Statistic, payout confirm Modal, payout history, ledger Table + ?cursor= pages. */
export default async function SellerWalletPage(props: {
  searchParams?: Promise<SearchParams>;
}) {
  const searchParams = await props.searchParams;
  const me = getPrincipal();
  if (!me) redirectGuestToLogin("/seller/wallet", searchParams);
  if (!hasScope("listing.write")) return null;

  const params = parseListParams(searchParams);
  const { cursor } = params;
  const page = cursor ? params.page : 1;
  const payoutsPage = parseListParams({ page: searchParams?.payouts }).page;
  const [balance, entries, verification, payouts] = await Promise.allSettled([
    getWalletBalance(me.id),
    listLedgerEntries(me.id, cursor),
    getVerificationStatus(me.id),
    listPayoutHistory(me.id),
  ]);
  const unverified =
    verification.status === "fulfilled" &&
    verification.value != null &&
    verification.value.status !== VerificationStatus.VERIFIED;
  const balanceValue = balance.status === "fulfilled" ? balance.value : null;
  const ledger = entries.status === "fulfilled" ? entries.value : null;
  const hrefFor = (
    ledgerCursor: string,
    ledgerPage: number,
    historyPage: number,
  ) =>
    buildListHref("/seller/wallet", {
      cursor: ledgerCursor,
      page: ledgerPage,
      payouts: historyPage > 1 ? historyPage : undefined,
    });
  const here = hrefFor(cursor, page, payoutsPage);

  return (
    <>
      <SellerPageHeader
        title="Ví người bán"
        description="Số tiền có thể rút và lịch sử giao dịch ví."
      />

      {unverified && <WalletVerificationNotice />}

      <Card>
        <CardContent>
          <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
            {balanceValue === null ? (
              <div className="flex-1">
                <Alert
                  type="error"
                  description="Không tải được số dư ví."
                  action={
                    <LinkButton href={here} size="sm">
                      Thử lại
                    </LinkButton>
                  }
                />
              </div>
            ) : (
              <>
                <div className="space-y-2">
                  <div className="flex flex-col gap-4 sm:flex-row sm:gap-10">
                    <Statistic
                      title="Có thể rút"
                      value={formatMoney(balanceValue.withdrawable)}
                    />
                    <Statistic
                      title="Đang giữ"
                      value={formatMoney(balanceValue.held)}
                    />
                    {balanceValue.balance < 0 && (
                      <Statistic
                        title="Đang nợ"
                        value={formatMoney(-balanceValue.balance)}
                      />
                    )}
                  </div>
                  {balanceValue.heldForRulings > 0 && (
                    <p className="text-sm">
                      {`Trong đó ${formatMoney(balanceValue.heldForRulings)} chờ bạn trả tiền mặt theo phán quyết.`}
                    </p>
                  )}
                  <p className="text-xs text-text-secondary">
                    Tiền của đơn hàng được giữ đến khi đơn hoàn tất, hết hạn trả
                    hàng và không còn khiếu nại.
                  </p>
                </div>
                <PayoutButton
                  sellerId={me.id}
                  withdrawable={balanceValue.withdrawable}
                />
              </>
            )}
          </div>
        </CardContent>
      </Card>

      {balanceValue && (
        <WalletDebtCard
          balance={balanceValue.balance}
          debt={balanceValue.debt}
        />
      )}

      <PayoutHistoryCard
        payouts={payouts.status === "fulfilled" ? payouts.value : null}
        page={payoutsPage}
        hrefFor={(p) => hrefFor(cursor, page, p)}
        retryHref={here}
      />

      <WalletLedgerCard
        ledger={ledger}
        cursor={cursor}
        page={page}
        hrefFor={(c, p) => hrefFor(c, p, payoutsPage)}
      />
    </>
  );
}

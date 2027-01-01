import { formatPrice } from "@/components/ui/format";
import { LinkButton } from "@/features/seller/LinkButton";
import { PayoutButton } from "@/features/seller/PayoutButton";
import { PayoutHistoryCard } from "@/features/seller/PayoutHistoryCard";
import { SellerPageHeader } from "@/features/seller/SellerPageHeader";
import { SellerPagination } from "@/features/seller/SellerPagination";
import { WalletVerificationNotice } from "@/features/seller/WalletVerificationNotice";
import {
  ledgerStatusLabel,
  ledgerTypeLabel,
} from "@/features/seller/domain/ledgerLabels";
import {
  type SearchParams,
  buildListHref,
  parseListParams,
  slicePage,
} from "@/features/seller/domain/listParams";
import {
  type ViewWalletEntry,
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
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@fe-platform/ui/adapters/Card";
import { Statistic } from "@fe-platform/ui/adapters/Statistic";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

export const dynamic = "force-dynamic";

export const metadata = { title: "Ví người bán" };

const LEDGER_PAGE_SIZE = 20;

function formatSignedAmount(amount: number): string {
  return amount < 0 ? `-${formatPrice(-amount)}` : formatPrice(amount);
}

const columns: TableColumn<ViewWalletEntry>[] = [
  { key: "type", title: "Loại", render: (e) => ledgerTypeLabel(e.type) },
  {
    key: "amount",
    title: "Số tiền",
    align: "right",
    render: (e) => (
      <span className="font-semibold tabular-nums">
        {formatSignedAmount(e.amount)}
      </span>
    ),
  },
  {
    key: "status",
    title: "Trạng thái",
    render: (e) => ledgerStatusLabel(e.status),
  },
  { key: "createdAt", title: "Ngày", dataIndex: "createdAt" },
];

/** Wallet: balance Statistic, payout confirm Modal, payout history, ledger Table + ?page= Pagination. */
export default async function SellerWalletPage(props: {
  searchParams?: Promise<SearchParams>;
}) {
  const searchParams = await props.searchParams;
  const me = getPrincipal();
  if (!me) redirectGuestToLogin("/seller/wallet", searchParams);
  if (!hasScope("listing.write")) return null;

  const { page } = parseListParams(searchParams);
  const payoutsPage = parseListParams({ page: searchParams?.payouts }).page;
  const [balance, entries, verification, payouts] = await Promise.allSettled([
    getWalletBalance(me.id, { throwOnError: true }),
    listLedgerEntries(me.id, { throwOnError: true }),
    getVerificationStatus(me.id),
    listPayoutHistory(me.id),
  ]);
  const unverified =
    verification.status === "fulfilled" &&
    verification.value != null &&
    verification.value.status !== VerificationStatus.VERIFIED;
  const balanceValue = balance.status === "fulfilled" ? balance.value : null;
  const ledger = entries.status === "fulfilled" ? entries.value : null;
  const hrefFor = (ledgerPage: number, historyPage: number) =>
    buildListHref("/seller/wallet", {
      page: ledgerPage,
      payouts: historyPage > 1 ? historyPage : undefined,
    });
  const here = hrefFor(page, payoutsPage);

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

      <PayoutHistoryCard
        payouts={payouts.status === "fulfilled" ? payouts.value : null}
        page={payoutsPage}
        hrefFor={(p) => hrefFor(page, p)}
        retryHref={here}
      />

      <Card>
        <CardHeader>
          <CardTitle>
            Lịch sử giao dịch{ledger ? ` (${ledger.length})` : ""}
          </CardTitle>
        </CardHeader>
        <CardContent>
          <div className="space-y-4">
            {ledger === null ? (
              <Alert
                type="error"
                description="Không tải được lịch sử giao dịch."
                action={
                  <LinkButton href={here} size="sm">
                    Thử lại
                  </LinkButton>
                }
              />
            ) : (
              <>
                <Table
                  caption="Lịch sử giao dịch ví"
                  columns={columns}
                  dataSource={slicePage(ledger, page, LEDGER_PAGE_SIZE)}
                  rowKey="id"
                  emptyText="Chưa có giao dịch nào"
                />
                <SellerPagination
                  current={page}
                  total={ledger.length}
                  pageSize={LEDGER_PAGE_SIZE}
                  hrefFor={(p) => hrefFor(p, payoutsPage)}
                />
              </>
            )}
          </div>
        </CardContent>
      </Card>
    </>
  );
}

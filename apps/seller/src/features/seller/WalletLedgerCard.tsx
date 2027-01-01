import type { LedgerPage } from "@/lib/gateway/payment";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@fe-platform/ui/adapters/Card";
import { LinkButton } from "./LinkButton";
import { SellerPagination } from "./SellerPagination";
import { WalletEntryTable } from "./WalletEntryTable";

export function WalletLedgerCard({
  ledger,
  cursor,
  page,
  hrefFor,
}: {
  ledger: LedgerPage | null;
  cursor: string;
  page: number;
  hrefFor: (cursor: string, page: number) => string;
}) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>Lịch sử giao dịch</CardTitle>
      </CardHeader>
      <CardContent>
        <div className="space-y-4">
          {ledger === null ? (
            <Alert
              type="error"
              description="Không tải được lịch sử giao dịch."
              action={
                <LinkButton href={hrefFor("", 1)} size="sm">
                  Thử lại
                </LinkButton>
              }
            />
          ) : (
            <>
              <WalletEntryTable
                caption="Lịch sử giao dịch ví"
                entries={ledger.entries}
                emptyText={
                  cursor ? "Không còn giao dịch nào" : "Chưa có giao dịch nào"
                }
                withOrder
              />
              <SellerPagination
                mode="cursor"
                current={page}
                firstHref={hrefFor("", 1)}
                nextHref={
                  ledger.nextCursor
                    ? hrefFor(ledger.nextCursor, page + 1)
                    : null
                }
              />
            </>
          )}
        </div>
      </CardContent>
    </Card>
  );
}

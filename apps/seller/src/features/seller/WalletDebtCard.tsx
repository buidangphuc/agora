import { formatPrice } from "@/components/ui/format";
import type { ViewWalletDebt } from "@/lib/gateway/payment";
import { SellerDebtCause } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { OrderLink } from "./WalletEntryTable";

export function WalletDebtCard({
  balance,
  debt,
}: {
  balance: number;
  debt: ViewWalletDebt | null;
}) {
  if (balance >= 0) return null;
  const since = debt?.since ? ` từ ${debt.since}` : "";
  return (
    <Alert
      type="warning"
      data-testid="wallet-debt"
      title={`Đang nợ ${formatPrice(-balance)}${since}`}
      description={
        <div className="space-y-1">
          {debt ? (
            <p>
              Lý do: {labelOf("sellerDebtCause", SellerDebtCause[debt.cause])}.
              {debt.orderId && (
                <>
                  {" "}
                  <OrderLink orderId={debt.orderId} />
                </>
              )}
            </p>
          ) : (
            <p>Chưa tải được lý do.</p>
          )}
          <p>
            Tiền bán hàng tiếp theo sẽ bù vào khoản này. Nếu muốn trả ngay, hãy
            liên hệ Agora.
          </p>
        </div>
      }
    />
  );
}

import type { Metadata } from "next";
import { redirect } from "next/navigation";

import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Radio } from "@fe-platform/ui/adapters/Radio";

import { GoodwillRefundForm } from "@/features/finance/GoodwillRefundForm";
import { PaymentView } from "@/features/finance/PaymentView";
import {
  PAYMENTS_PATH,
  parsePaymentParams,
  paymentsHref,
} from "@/features/finance/domain/financeParams";
import { goodwillOf } from "@/features/finance/domain/goodwillOffer";
import {
  OrderForbidden,
  OrderUnavailable,
} from "@/features/orders/OrderRefusal";
import { getPayment, getSettlement } from "@/lib/gateway/payments";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { quoteUndo } from "@/lib/gateway/undos";

export const metadata: Metadata = {
  title: "Tra cứu thanh toán",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function PaymentsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("payment.view");
  if (!principal || !getToken()) {
    redirectGuestToLogin(PAYMENTS_PATH, sp);
    return null;
  }
  if (!allowed) return <OrderForbidden />;

  const { field, id, submitted } = parsePaymentParams(sp);
  if (submitted) {
    redirect(id ? paymentsHref(field, id) : PAYMENTS_PATH);
    return null;
  }
  const found = id ? await getPayment(field, id) : null;
  if (found?.status === "unauthenticated") {
    redirectGuestToLogin(PAYMENTS_PATH, sp);
    return null;
  }
  if (found?.status === "forbidden") return <OrderForbidden />;
  const settlement =
    found?.status === "ok" && principal.scopes.includes("wallet.view")
      ? await getSettlement(found.payment.orderId)
      : null;
  const offer = goodwillOf(
    found?.status === "ok" && principal.scopes.includes("payment.refund")
      ? await quoteUndo({
          orderId: found.payment.orderId,
          goods: 0,
          shipping: 0,
        })
      : null,
  );

  return (
    <GoodwillRefundForm
      key={`${field}:${id}`}
      orderId={found?.status === "ok" ? found.payment.orderId : ""}
      offer={offer}
    >
      <div className="mx-auto max-w-6xl space-y-4 p-6">
        <h1 className="text-2xl font-bold text-text-primary">
          Tra cứu thanh toán
        </h1>
        <form
          key={`${field}:${id}`}
          method="get"
          action={PAYMENTS_PATH}
          className="flex flex-col items-start gap-3"
        >
          <fieldset className="flex flex-wrap gap-3">
            <legend className="sr-only">Tra cứu theo</legend>
            <Radio
              name="by"
              value="order"
              label="Mã đơn hàng"
              defaultChecked={field === "order"}
            />
            <Radio
              name="by"
              value="payment"
              label="Mã thanh toán"
              defaultChecked={field === "payment"}
            />
          </fieldset>
          <Input label="Mã" name="id" defaultValue={id} />
          <Button type="submit">Tra cứu</Button>
        </form>
        {found?.status === "not_found" ? (
          <Alert type="error" description="Không tìm thấy thanh toán." />
        ) : null}
        {found?.status === "unavailable" ? (
          <OrderUnavailable description="Không tải được thanh toán. Vui lòng thử lại sau." />
        ) : null}
        {found?.status === "ok" ? (
          <PaymentView
            payment={found.payment}
            settlement={settlement}
            linkBuyer={principal.scopes.includes("user.view")}
            refund={
              offer === "form" && principal.scopes.includes("order.view")
                ? "link"
                : offer
            }
          />
        ) : null}
      </div>
    </GoodwillRefundForm>
  );
}

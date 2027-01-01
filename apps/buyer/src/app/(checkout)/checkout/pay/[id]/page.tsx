import { formatDateTime } from "@/domain/dateTime";
import { PayButton } from "@/features/payment/PayButton";
import { type ViewOrder, listBuyerOrdersResult } from "@/lib/gateway/orders";
import { getPayment } from "@/lib/gateway/payment";
import { getPrincipal } from "@/lib/gateway/session";
import {
  CancelReason,
  OrderStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  PaymentMethod,
  PaymentStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { buyerCancelNote } from "@fe-platform/contract/views/cancelReasons";
import { getPaymentMethodText } from "@fe-platform/contract/views/payment";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@fe-platform/ui/adapters/Card";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PriceTag } from "@fe-platform/ui/adapters/PriceTag";
import { Result } from "@fe-platform/ui/adapters/Result";
import { notFound } from "next/navigation";
import type { ReactNode } from "react";
import { loadOrder } from "./data";

export const dynamic = "force-dynamic";

async function unpaidOrdersOfCheckout(order: ViewOrder): Promise<ViewOrder[]> {
  if (!order.checkoutId) return [order];
  const siblings = await listBuyerOrdersResult();
  if (!siblings.ok) return [order];
  const now = Date.now();
  const others = siblings.orders.filter(
    (o) =>
      o.id !== order.id &&
      o.checkoutId === order.checkoutId &&
      o.status === OrderStatus.PENDING &&
      o.paymentMethod === order.paymentMethod &&
      !(o.paymentDueAt && now >= Date.parse(o.paymentDueAt)),
  );
  return [order, ...others];
}

export default async function PayPage(props: {
  params: Promise<{ id: string }>;
}) {
  const params = await props.params;
  const me = getPrincipal();
  if (!me)
    redirectGuestToLogin(`/checkout/pay/${encodeURIComponent(params.id)}`);

  const order = await loadOrder(params.id);
  if (!order) notFound();

  const accountLink = (href: string) => (
    <Link href={href} variant="primary">
      Xem đơn hàng
    </Link>
  );
  const due = order.paymentDueAt ? Date.parse(order.paymentDueAt) : null;
  const expired =
    order.status === OrderStatus.PENDING &&
    due !== null &&
    !Number.isNaN(due) &&
    Date.now() >= due;

  let paying = [order];
  let state: ReactNode = null;
  if (order.status !== OrderStatus.PENDING) {
    if (order.status === OrderStatus.CANCELLED) {
      state =
        order.cancelReason === CancelReason.PAYMENT_EXPIRED ? (
          <Result
            status="warning"
            title="Đơn hàng đã hết hạn thanh toán"
            subTitle={buyerCancelNote(order)}
            extra={accountLink(`/account/orders/${order.id}`)}
          />
        ) : (
          <Result
            status="warning"
            title="Đơn hàng đã bị hủy"
            subTitle={buyerCancelNote(order)}
            extra={accountLink(`/account/orders/${order.id}`)}
          />
        );
    } else {
      state = (
        <Result
          status="success"
          title="Đơn hàng đã được thanh toán"
          extra={accountLink(`/account/orders/${order.id}`)}
        />
      );
    }
  } else if (order.paymentMethod === PaymentMethod.COD) {
    state = (
      <Result
        status="info"
        title="Đơn hàng thanh toán khi nhận hàng"
        extra={accountLink(`/account/orders/${order.id}`)}
      />
    );
  } else if (order.paymentMethod === PaymentMethod.NOT_NEEDED) {
    state = (
      <Result
        status="info"
        title="Đơn hàng không cần thanh toán"
        extra={accountLink(`/account/orders/${order.id}`)}
      />
    );
  } else if (expired) {
    state = (
      <Result
        status="warning"
        title="Đơn hàng đã hết hạn thanh toán"
        extra={accountLink("/account/orders")}
      />
    );
  } else {
    const [unpaid, transaction] = await Promise.all([
      unpaidOrdersOfCheckout(order),
      getPayment(undefined, order.id),
    ]);
    paying = unpaid;
    state = (
      <>
        {transaction?.status === PaymentStatus.FAILED &&
        due !== null &&
        !Number.isNaN(due) ? (
          <Alert
            type="info"
            description={`Đơn hàng vẫn được giữ đến ${formatDateTime(due)}. Bạn có thể thử thanh toán lại.`}
          />
        ) : null}
        <PayButton orderId={order.id} orderIds={paying.map((o) => o.id)} />
      </>
    );
  }

  return (
    <section className="mx-auto w-full min-w-0 max-w-xl space-y-4 md:space-y-6">
      <Card>
        <CardHeader>
          <CardTitle>Thanh toán đơn hàng</CardTitle>
        </CardHeader>
        <CardContent>
          <Descriptions
            column={1}
            items={[
              {
                key: "order",
                label: "Mã đơn hàng",
                children: paying.map((o) => `#${o.id.slice(0, 8)}`).join(", "),
              },
              {
                key: "amount",
                label: "Số tiền",
                children: (
                  <PriceTag
                    price={paying.reduce((sum, o) => sum + o.totalAmount, 0)}
                    size="lg"
                  />
                ),
              },
              {
                key: "method",
                label: "Phương thức",
                children: getPaymentMethodText(order.paymentMethod),
              },
            ]}
          />
        </CardContent>
      </Card>

      {state}
    </section>
  );
}

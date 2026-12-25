import { formatDateTime } from "@/domain/dateTime";
import { buyerPaymentRefusal } from "@/features/order/refusals";
import {
  PaymentSimulator,
  type SimulatorPhase,
} from "@/features/payment/PaymentSimulator";
import { listBuyerOrdersResult } from "@/lib/gateway/orders";
import {
  type ViewPaymentTransaction,
  createPayment,
  getPayment,
} from "@/lib/gateway/payment";
import { getPrincipal } from "@/lib/gateway/session";
import {
  CancelReason,
  OrderStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  PaymentMethod,
  PaymentStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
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

const inflightTransactions = new Map<string, Promise<ViewPaymentTransaction>>();

function ensureTransaction(
  orderId: string,
  method: PaymentMethod,
): Promise<ViewPaymentTransaction> {
  const pending = inflightTransactions.get(orderId);
  if (pending) return pending;
  const created = (async () =>
    (await getPayment(undefined, orderId)) ??
    (await createPayment(orderId, method)).transaction)().finally(() => {
    inflightTransactions.delete(orderId);
  });
  inflightTransactions.set(orderId, created);
  return created;
}

async function openTransaction(
  orderId: string,
  method: PaymentMethod,
): Promise<ViewPaymentTransaction | string> {
  try {
    return await ensureTransaction(orderId, method);
  } catch (err: unknown) {
    const refusal = buyerPaymentRefusal(err);
    if (!refusal) throw err;
    return refusal;
  }
}

export default async function MockPaymentPage(props: {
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

  let state: ReactNode = null;
  if (order.status !== OrderStatus.PENDING) {
    if (order.status === OrderStatus.CANCELLED) {
      state =
        order.cancelReason === CancelReason.PAYMENT_EXPIRED ? (
          <Result
            status="warning"
            title="Đơn hàng đã hết hạn thanh toán"
            extra={accountLink("/account/orders")}
          />
        ) : (
          <Result
            status="warning"
            title="Đơn hàng đã bị hủy"
            subTitle="Đơn hàng đã bị hủy và tồn kho đã được giải phóng."
            extra={accountLink("/account/orders")}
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
  } else if (expired) {
    state = (
      <Result
        status="warning"
        title="Đơn hàng đã hết hạn thanh toán"
        extra={accountLink("/account/orders")}
      />
    );
  } else {
    const transaction = await openTransaction(params.id, order.paymentMethod);
    if (typeof transaction === "string") {
      state = (
        <Result
          status="warning"
          title={transaction}
          extra={accountLink(`/account/orders/${order.id}`)}
        />
      );
    } else {
      let nextOrderId: string | undefined;
      if (order.checkoutId) {
        const siblings = await listBuyerOrdersResult();
        if (siblings.ok) {
          nextOrderId = siblings.orders
            .filter(
              (o) =>
                o.checkoutId === order.checkoutId &&
                o.id !== order.id &&
                o.status === OrderStatus.PENDING &&
                o.paymentMethod !== PaymentMethod.COD,
            )
            .sort((a, b) => a.sellerId.localeCompare(b.sellerId))[0]?.id;
        }
      }
      const phase: SimulatorPhase =
        transaction.status === PaymentStatus.PAID
          ? "success"
          : transaction.status === PaymentStatus.FAILED
            ? "failed"
            : "idle";
      state = (
        <>
          {phase === "failed" && due !== null && !Number.isNaN(due) ? (
            <Alert
              type="info"
              description={`Đơn hàng vẫn được giữ đến ${formatDateTime(due)}. Bạn có thể thử thanh toán lại.`}
            />
          ) : null}
          <PaymentSimulator
            orderId={order.id}
            transactionId={transaction.id}
            initialPhase={phase}
            nextOrderId={nextOrderId}
          />
        </>
      );
    }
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
                children: `#${order.id.slice(0, 8)}`,
              },
              {
                key: "amount",
                label: "Số tiền",
                children: <PriceTag price={order.totalAmount} size="lg" />,
              },
              {
                key: "method",
                label: "Phương thức",
                children: order.paymentMethodText,
              },
            ]}
          />
        </CardContent>
      </Card>

      {state}
    </section>
  );
}
